package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows/registry"
)

// Opt-in real WebView2 probe, run in its own test process. The default uses
// only fixture credentials. "production" renders the public sign-in screen
// without submitting credentials or issuing an authorization request.
func TestMain(m *testing.M) {
	if os.Getenv("NIGHTCORD_LINK_BROWSER_PROBE") != "" {
		if err := probeLinkBrowser(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("PASS: embedded links, navigation history, popup, download, session and shutdown")
		os.Exit(0)
	}
	if os.Getenv("NIGHTCORD_AUTH_BROWSER_PROBE") != "" {
		if os.Getenv("NIGHTCORD_AUTH_BROWSER_PROBE") == "protocol" {
			mygo.App.SetName("Nightcord OAuth Protocol Probe")
			if !mygo.App.RequestSingleInstanceLock() {
				os.Exit(0)
			}
		}
		if err := probeOAuthBrowser(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("PASS: actual native OAuth browser probe")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func probeOAuthBrowser() error {
	mode := os.Getenv("NIGHTCORD_AUTH_BROWSER_PROBE")
	temporary, err := os.MkdirTemp("", "nightcord-oauth-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	result := make(chan error, 1)
	var finishOnce sync.Once
	finish := func(err error) { finishOnce.Do(func() { result <- err; mygo.App.Quit() }) }
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/authorize", func(w http.ResponseWriter, r *http.Request) {
		fmt.Println("Probe: fixture authorize page requested")
		q := r.URL.Query()
		callback := q.Get("redirect_uri") + "?" + url.Values{"state": {q.Get("state")}, "code": {"probe-code"}}.Encode()
		encoded, _ := json.Marshal(callback)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><title>Native OAuth fixture</title><body><h1>SEKAI Pass fixture</h1><p>Testing native navigation.</p><script>setTimeout(()=>location.href=%s,1200)</script>`, encoded)
	})
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("code") != "probe-code" || r.Form.Get("redirect_uri") != defaultOAuthRedirect {
			finish(fmt.Errorf("invalid browser grant"))
			w.WriteHeader(400)
			return
		}
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "probe-access", RefreshToken: "probe-refresh", ExpiresIn: 3600})
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	base := server.URL
	if mode == "production" {
		base = passBase
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	go func() { <-ctx.Done(); finish(fmt.Errorf("WebView2 probe timed out")) }()
	if mode != "protocol" {
		mygo.App.SetName("Nightcord OAuth Probe")
	}
	if mode == "protocol" {
		restore, err := preserveProtocolRegistration()
		if err != nil {
			return err
		}
		defer restore()
	}
	mygo.App.WhenReady(func() {
		a := newDesktop()
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "Nightcord OAuth Probe", Width: 760, Height: 540, Content: ui.View(a.view)})
		a.storagePath = filepath.Join(temporary, "state.json")
		f, err := newOAuthFlow(base, defaultOAuthClient, defaultOAuthRedirect)
		if err != nil {
			finish(err)
			return
		}
		a.authFlow = f
		a.authBusy = true
		a.authCancel = func() { cancel(); f.close() }
		if mode == "protocol" {
			mygo.App.OnSecondInstance(func(args []string, _ string) { a.focusWindow(); a.post(func() { a.protocolArguments(args) }) })
			if err := registerOAuthProtocol(); err != nil {
				finish(err)
				return
			}
			go func() {
				s, err := f.finish(ctx, newOAuthStore(a.storagePath, base, defaultOAuthClient, "protocol-probe"))
				if err == nil && s.tokens.AccessToken != "probe-access" {
					err = fmt.Errorf("wrong protocol session")
				}
				finish(err)
			}()
			a.window.Minimize()
			if err := mygo.Shell.OpenExternal(defaultOAuthRedirect + "?" + url.Values{"state": {f.state}, "code": {"probe-code"}}.Encode()); err != nil {
				finish(err)
			}
			return
		}
		if err := a.openOAuthBrowser(f); err != nil {
			finish(err)
			return
		}
		b := a.authBrowser
		b.web.Page().OnDidFailLoad(func(e *mygo.LoadError) { fmt.Printf("Probe: page load failure %d\n", e.Code) })
		b.web.Page().OnWillNavigate(func(e *mygo.NavigateEvent) {
			u, _ := url.Parse(e.URL)
			if u != nil {
				fmt.Printf("Probe: navigation scheme %s prevented=%v\n", u.Scheme, e.DefaultPrevented())
			}
		})
		b.web.Page().OnDidFinishLoad(func() { fmt.Println("Probe: page load finished") })
		if mode == "production" {
			go func() {
				ticker := time.NewTicker(350 * time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
					}
					value, err := b.web.Page().EvalContext(ctx, `({title:document.title,ready:!!document.querySelector('input[type="password"]'),text:document.body.innerText})`)
					if err != nil {
						continue
					}
					encoded, _ := json.Marshal(value)
					if !strings.Contains(string(encoded), `"ready":true`) {
						continue
					}
					if path := os.Getenv("NIGHTCORD_AUTH_BROWSER_SCREENSHOT"); path != "" {
						png, err := b.web.CapturePage()
						if err != nil {
							finish(err)
							return
						}
						if err = os.WriteFile(path, png, 0600); err != nil {
							finish(err)
							return
						}
					}
					fmt.Println("Production SEKAI Pass sign-in form rendered in actual WebView2")
					finish(nil)
					return
				}
			}()
		} else {
			go func() {
				s, err := f.finish(ctx, newOAuthStore(a.storagePath, base, defaultOAuthClient, "local-probe"))
				if err == nil && s.tokens.AccessToken != "probe-access" {
					err = fmt.Errorf("wrong native session")
				}
				finish(err)
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return fmt.Errorf("probe exited without a result")
	}
}

// The real ShellExecute test temporarily registers its own test executable.
// Restore existing values (or remove only newly created keys) on completion.
func preserveProtocolRegistration() (func(), error) {
	type savedValue struct {
		path, name, value string
		existed           bool
	}
	root := `Software\Classes\` + oauthProtocol
	paths := []string{root, root + `\DefaultIcon`, root + `\shell`, root + `\shell\open`, root + `\shell\open\command`}
	created := map[string]bool{}
	for _, path := range paths {
		key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.READ)
		if err == nil {
			key.Close()
		} else if errors.Is(err, registry.ErrNotExist) {
			created[path] = true
		} else {
			return nil, err
		}
	}
	var saved []savedValue
	for _, entry := range []struct{ path, name string }{{root, ""}, {root, "URL Protocol"}, {root + `\DefaultIcon`, ""}, {root + `\shell\open\command`, ""}} {
		value := savedValue{path: entry.path, name: entry.name}
		key, err := registry.OpenKey(registry.CURRENT_USER, entry.path, registry.READ)
		if err == nil {
			v, _, getErr := key.GetStringValue(entry.name)
			key.Close()
			if getErr == nil {
				value.value, value.existed = v, true
			} else if !errors.Is(getErr, registry.ErrNotExist) {
				return nil, getErr
			}
		}
		saved = append(saved, value)
	}
	return func() {
		for _, value := range saved {
			key, err := registry.OpenKey(registry.CURRENT_USER, value.path, registry.SET_VALUE)
			if err != nil {
				continue
			}
			if value.existed {
				key.SetStringValue(value.name, value.value)
			} else {
				key.DeleteValue(value.name)
			}
			key.Close()
		}
		for i := len(paths) - 1; i >= 0; i-- {
			if created[paths[i]] {
				registry.DeleteKey(registry.CURRENT_USER, paths[i])
			}
		}
	}, nil
}

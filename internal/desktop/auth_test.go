//go:build windows

package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
)

func fixtureStore(t *testing.T, issuer, server string) *oauthStore {
	t.Helper()
	return newOAuthStore(filepath.Join(t.TempDir(), "state.json"), issuer, defaultOAuthClient, server)
}

func fixtureOAuth(t *testing.T, store *oauthStore, client *http.Client, expiry time.Time) *oauthSession {
	t.Helper()
	s := &oauthSession{base: store.issuer, clientID: store.clientID, tokens: oauthTokens{AccessToken: "fixture-access", RefreshToken: "fixture-refresh", ExpiresIn: 3600}, expires: expiry, id: randomToken(), store: store, http: client}
	if err := store.write(s.record()); err != nil {
		t.Fatal(err)
	}
	return s
}

func loopbackRedirect(t *testing.T, host, path string) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return (&url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(port)), Path: path}).String()
}

func TestOAuthCallbackPKCEAndEncryptedRestart(t *testing.T) {
	var grant url.Values
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		grant = r.Form
		calls.Add(1)
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "fixture-access", RefreshToken: "fixture-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	redirect := loopbackRedirect(t, "localhost", "")
	f, err := newOAuthFlow(server.URL, defaultOAuthClient, redirect)
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	u, _ := url.Parse(f.authorizeURL())
	q := u.Query()
	store := fixtureStore(t, server.URL, "https://chat.example.test")
	type completion struct {
		session *oauthSession
		err     error
	}
	done := make(chan completion, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() { s, err := f.finish(ctx, store); done <- completion{s, err} }()
	callback := redirect + "/?" + url.Values{"state": {q.Get("state")}, "iss": {server.URL}, "code": {"fixture-code"}}.Encode()
	res, err := http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	res.Body.Close()
	completed := <-done
	if completed.err != nil {
		t.Fatal(completed.err)
	}
	if res.StatusCode != 200 || !strings.Contains(string(body), "登录成功") {
		t.Fatal("browser did not receive success")
	}
	challenge := sha256.Sum256([]byte(grant.Get("code_verifier")))
	if grant.Get("redirect_uri") != redirect || grant.Get("code") != "fixture-code" || grant.Get("grant_type") != "authorization_code" || base64.RawURLEncoding.EncodeToString(challenge[:]) != q.Get("code_challenge") || q.Get("code_challenge_method") != "S256" {
		t.Fatal("authorization/code exchange lost exact redirect or PKCE")
	}
	data, err := os.ReadFile(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("fixture-access")) || bytes.Contains(data, []byte("fixture-refresh")) || json.Valid(data) {
		t.Fatal("credentials saved in plaintext")
	}
	saved, err := store.read()
	if err != nil {
		t.Fatal(err)
	}
	restarted := &oauthSession{base: server.URL, clientID: defaultOAuthClient, store: store, id: saved.ID, http: server.Client()}
	if token, err := restarted.access(ctx); err != nil || token != "fixture-access" || calls.Load() != 1 {
		t.Fatal("restart unnecessarily authenticated or refreshed", err)
	}
	res, err = http.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 409 || calls.Load() != 1 {
		t.Fatal("callback replay exchanged a second code")
	}
}

func TestOAuthCallbackRejectsForgedRequests(t *testing.T) {
	f, err := newOAuthFlow(passBase, defaultOAuthClient, loopbackRedirect(t, "localhost", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	valid := url.Values{"state": {f.state}, "iss": {passBase}, "code": {"code"}}
	for _, tc := range []struct{ name, method, host, path, query string }{
		{"state", "GET", f.host, "/", "state=wrong&iss=" + url.QueryEscape(passBase) + "&code=c"},
		{"issuer", "GET", f.host, "/", "state=" + f.state + "&iss=https://other.invalid&code=c"},
		{"host", "GET", "evil.invalid", "/", valid.Encode()},
		{"path", "GET", f.host, "/other", valid.Encode()},
		{"method", "POST", f.host, "/", valid.Encode()},
		{"duplicate-state", "GET", f.host, "/", valid.Encode() + "&state=" + f.state},
		{"duplicate-code", "GET", f.host, "/", valid.Encode() + "&code=other"},
		{"code-and-error", "GET", f.host, "/", valid.Encode() + "&error=access_denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, "http://"+tc.host+tc.path+"?"+tc.query, nil)
			w := httptest.NewRecorder()
			f.callback(w, req)
			if w.Code != 400 || f.accepted.Load() {
				t.Fatal("forged callback accepted")
			}
		})
	}
	if _, err := newOAuthFlow(passBase, defaultOAuthClient, f.redirect); err == nil {
		t.Fatal("occupied callback port accepted")
	}
	f.close()
	retry, err := newOAuthFlow(passBase, defaultOAuthClient, f.redirect)
	if err != nil {
		t.Fatal("callback port not released", err)
	}
	retry.close()
}

func TestOAuthCancelAndDeny(t *testing.T) {
	for _, deny := range []bool{false, true} {
		f, err := newOAuthFlow(passBase, defaultOAuthClient, loopbackRedirect(t, "127.0.0.1", "/callback"))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		done := make(chan error, 1)
		store := fixtureStore(t, passBase, "chat")
		go func() { _, err := f.finish(ctx, store); done <- err }()
		if deny {
			res, err := http.Get(f.redirect + "?" + url.Values{"state": {f.state}, "iss": {passBase}, "error": {"access_denied"}}.Encode())
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
		} else {
			cancel()
		}
		if err := <-done; err == nil {
			t.Fatal("cancel/denial succeeded")
		}
		if _, err := os.Stat(store.path); !os.IsNotExist(err) {
			t.Fatal("cancel saved a login")
		}
		cancel()
		f.close()
	}
}

func TestOAuthRotationAcrossInstancesAndLogout(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("refresh_token") != "fixture-refresh" {
			t.Error("used stale refresh token")
		}
		calls.Add(1)
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "rotated-access", RefreshToken: "rotated-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	store := fixtureStore(t, server.URL, "chat")
	first := fixtureOAuth(t, store, server.Client(), time.Now().Add(-time.Hour))
	second := &oauthSession{base: server.URL, clientID: defaultOAuthClient, store: store, id: first.id, http: server.Client()}
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Go(func() {
			for _, s := range []*oauthSession{first, second} {
				if token, err := s.access(context.Background()); err != nil || token != "rotated-access" {
					t.Error("rotation failed", err)
				}
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatal("concurrent sessions reused the one-time refresh token")
	}
	saved, err := store.read()
	if err != nil || saved.Tokens.RefreshToken != "rotated-refresh" {
		t.Fatal("rotated token not persisted", err)
	}
	if _, err := first.forget(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := second.access(context.Background()); !errors.Is(err, errLoginExpired) {
		t.Fatal("another window resurrected a logged-out session", err)
	}
	newer := fixtureOAuth(t, store, server.Client(), time.Now().Add(time.Hour))
	if _, err := first.forget(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved, err = store.read()
	if err != nil || saved.ID != newer.id {
		t.Fatal("old logout erased newer login", err)
	}
}

func TestOAuthTransientFailuresKeepCredentials(t *testing.T) {
	var invalid atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if invalid.Load() {
			w.WriteHeader(400)
			io.WriteString(w, `{"error":"invalid_grant"}`)
			return
		}
		w.WriteHeader(503)
		io.WriteString(w, "temporarily unavailable")
	}))
	defer server.Close()
	store := fixtureStore(t, server.URL, "chat")
	s := fixtureOAuth(t, store, server.Client(), time.Now().Add(-time.Hour))
	if _, err := s.access(context.Background()); err == nil || errors.Is(err, errLoginExpired) {
		t.Fatal("outage treated as expiration", err)
	}
	if _, err := store.read(); err != nil {
		t.Fatal("outage removed credentials", err)
	}
	invalid.Store(true)
	if _, err := s.access(context.Background()); !errors.Is(err, errLoginExpired) {
		t.Fatal("revoked refresh not recognized", err)
	}
	if _, err := os.Stat(store.path); !os.IsNotExist(err) {
		t.Fatal("invalid grant was persisted")
	}
}

func TestOAuthStoreScopeAndTampering(t *testing.T) {
	store := fixtureStore(t, passBase, "https://chat.example.test")
	fixtureOAuth(t, store, http.DefaultClient, time.Now().Add(time.Hour))
	copyStore := *store
	copyStore.clientID = "other"
	if _, err := copyStore.read(); err == nil {
		t.Fatal("credentials crossed client scope")
	}
	data, _ := os.ReadFile(store.path)
	data[len(data)-1] ^= 0xFF
	if err := os.WriteFile(store.path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.read(); err == nil {
		t.Fatal("tampered DPAPI data accepted")
	}
	state := filepath.Join(t.TempDir(), "state.json")
	if newOAuthStore(state, passBase, "a", "server").path == newOAuthStore(state, passBase, "b", "server").path || newOAuthStore(state, passBase, "a", "server").path == newOAuthStore(state, passBase, "a", "other").path {
		t.Fatal("login store is not scoped")
	}
}

func TestOAuthStartupRestoresWithoutBrowserOrGuest(t *testing.T) {
	var guestCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/api/guest/session", func(w http.ResponseWriter, r *http.Request) { guestCalls.Add(1); w.WriteHeader(500) })
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		var hello map[string]any
		if websocket.JSON.Receive(ws, &hello) != nil {
			return
		}
		if hello["accessToken"] != "fixture-access" {
			t.Error("saved access token not used")
		}
		websocket.JSON.Send(ws, serverEvent{Type: "session", User: serverUser{ID: "pass:fixture", Name: "Fixture", Authenticated: true}})
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		var frame any
		websocket.JSON.Receive(ws, &frame)
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	a := newDesktop()
	a.live = true
	a.loginOpen = true
	a.serverURL = server.URL
	a.roomName = "local"
	a.oauthClient = defaultOAuthClient
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	store := newOAuthStore(a.storagePath, passBase, a.oauthClient, a.serverURL)
	fixtureOAuth(t, store, http.DefaultClient, time.Now().Add(time.Hour))
	a.restoreOAuth()
	defer a.shutdown()
	deadline := time.After(3 * time.Second)
	for !a.connected {
		select {
		case update := <-a.updates:
			update()
		case <-deadline:
			t.Fatal("restore did not connect")
		}
	}
	if a.loginOpen || a.authBusy || a.oauth == nil || guestCalls.Load() != 0 || a.members[0].id != "pass:fixture" {
		t.Fatal("startup restored wrong identity")
	}
	other := newDesktop()
	other.storagePath = a.storagePath
	other.serverURL = server.URL
	other.oauthClient = defaultOAuthClient
	other.restoreOAuth()
	if other.oauth != nil || other.client != nil {
		t.Fatal("demo accessed real saved credentials")
	}
	// Revoke only against the local fixture; never submit fixture tokens to production.
	a.oauth.base = server.URL
	a.logoutOAuth()
	deadline = time.After(3 * time.Second)
	for a.authBusy {
		select {
		case update := <-a.updates:
			update()
		case <-deadline:
			t.Fatal("logout blocked")
		}
	}
	if a.oauth != nil || a.accessToken != "" || !a.loginOpen || a.connected {
		t.Fatal("logout left an authenticated UI")
	}
}

func TestOAuthRejectedAccessRefreshesBeforeReauthorization(t *testing.T) {
	var refreshes, connections atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/token", func(w http.ResponseWriter, r *http.Request) {
		refreshes.Add(1)
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "new-access", RefreshToken: "new-refresh", ExpiresIn: 3600})
	})
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		connections.Add(1)
		var identity map[string]any
		if websocket.JSON.Receive(ws, &identity) != nil {
			return
		}
		if identity["accessToken"] == "fixture-access" {
			websocket.JSON.Send(ws, serverEvent{Code: "auth_invalid", Error: "expired"})
			return
		}
		if identity["accessToken"] != "new-access" {
			t.Error("reconnect used wrong token")
			return
		}
		websocket.JSON.Send(ws, serverEvent{Type: "session", User: serverUser{ID: "fixture", Authenticated: true}})
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		var frame any
		websocket.JSON.Receive(ws, &frame)
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	s := fixtureOAuth(t, fixtureStore(t, server.URL, server.URL), server.Client(), time.Now().Add(time.Hour))
	n, err := newChatClient(server.URL, "https://nightcord.de5.net", "", "local", "fixture-access")
	if err != nil {
		t.Fatal(err)
	}
	n.refreshToken, n.rejectToken, n.acceptToken = s.access, s.rejectAccess, s.acceptedAccess
	n.retryDelay = time.Millisecond
	n.start()
	defer n.close()
	awaitEvent(t, n, func(e serverEvent) bool {
		if e.Type == "auth-error" {
			t.Fatal("requested reauthorization before trying refresh")
		}
		return e.Ready
	})
	if refreshes.Load() != 1 || connections.Load() != 2 {
		t.Fatal("access rejection was not recovered once")
	}
}

func TestOAuthRefreshFailureClassificationOnSocket(t *testing.T) {
	for _, expired := range []bool{false, true} {
		t.Run(strconv.FormatBool(expired), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
				defer ws.Close()
				var identity map[string]any
				if websocket.JSON.Receive(ws, &identity) != nil {
					return
				}
				websocket.JSON.Send(ws, serverEvent{Ready: true})
				for {
					var frame any
					if websocket.JSON.Receive(ws, &frame) != nil {
						return
					}
				}
			}))
			defer server.Close()
			n, err := newChatClient(server.URL, "https://nightcord.de5.net", "", "local", "fixture-access")
			if err != nil {
				t.Fatal(err)
			}
			n.refreshDelay = 10 * time.Millisecond
			n.retryDelay = time.Millisecond
			n.refreshToken = func(context.Context) (string, error) {
				if calls.Add(1) == 2 {
					if expired {
						return "", errLoginExpired
					}
					return "", errors.New("temporary network failure")
				}
				return "fixture-access", nil
			}
			n.start()
			defer n.close()
			awaitEvent(t, n, func(e serverEvent) bool { return e.Ready })
			if expired {
				awaitEvent(t, n, func(e serverEvent) bool { return e.Type == "auth-error" })
				select {
				case <-n.done:
				case <-time.After(time.Second):
					t.Fatal("invalid login kept reconnecting")
				}
			} else {
				awaitEvent(t, n, func(e serverEvent) bool {
					if e.Type == "auth-error" {
						t.Fatal("network outage opened login")
					}
					return e.Ready
				})
			}
		})
	}
}

func TestOAuthCredentialLockCancellation(t *testing.T) {
	store := fixtureStore(t, passBase, "chat")
	unlock, err := store.lock(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if release, err := store.lock(ctx); err == nil {
		release()
		t.Fatal("second process bypassed credential lock")
	}
}

func TestOAuthCancellationDuringCodeExchange(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "cancelled", RefreshToken: "cancelled-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	f, err := newOAuthFlow(server.URL, defaultOAuthClient, loopbackRedirect(t, "127.0.0.1", ""))
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	store := fixtureStore(t, server.URL, "chat")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := f.finish(ctx, store); done <- err }()
	response := make(chan struct{})
	go func() {
		defer close(response)
		res, err := http.Get(f.redirect + "/?state=" + f.state + "&code=fixture")
		if err == nil {
			res.Body.Close()
		}
	}()
	// Omitting iss is compatible with the older production authorization server.
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("issuer-less callback was not accepted")
	}
	cancel()
	close(release)
	if err := <-done; err == nil {
		t.Fatal("cancelled code exchange succeeded")
	}
	f.close()
	<-response
	if _, err := os.Stat(store.path); !os.IsNotExist(err) {
		t.Fatal("cancelled exchange persisted a session")
	}
}

func TestOAuthLoginControlsAndCancel(t *testing.T) {
	for _, width := range []int{1200, 760} {
		a := newDesktop()
		a.loginOpen = true
		a.authBusy = true
		a.authStatus = "请在浏览器中完成授权，完成后会自动连接。"
		cancelled := false
		a.authCancel = func() { cancelled = true }
		tt := ui.NewTester(a.view, width, 540)
		tt.Frame()
		for _, label := range []string{"使用 SEKAI Pass 登录", "取消登录"} {
			r, ok := tt.Find(label)
			if !ok || r.Y < 0 || r.Y+r.H > 540 {
				t.Fatalf("login action offscreen at %d: %s %+v", width, label, r)
			}
		}
		click(t, tt, "进入 Nightcord")
		if a.client != nil {
			t.Fatal("guest connection started during authorization")
		}
		click(t, tt, "取消登录")
		if !cancelled || a.authBusy || a.authCancel != nil || a.authStatus != "" {
			t.Fatal("cancel control left an active flow")
		}
	}
}

func TestOAuthNativeFlowNeedsNoPort(t *testing.T) {
	// Hold the old development port if available. Native auth must work with
	// it occupied, and creates no HTTP server or network listener at all.
	occupied, _ := net.Listen("tcp4", "127.0.0.1:8000")
	if occupied != nil {
		defer occupied.Close()
	}
	f, err := newOAuthFlow(passBase, defaultOAuthClient, defaultOAuthRedirect)
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	if f.server != nil || f.redirect != oauthProtocol+":/oauth/callback" {
		t.Fatal("native auth created an HTTP listener")
	}
	q := url.Values{"state": {f.state}, "iss": {passBase}, "code": {"native-code"}}
	for _, raw := range []string{
		"net.de5.nightcord.desktop://oauth/callback?" + q.Encode(),
		"net.de5.nightcord.desktop:/other?" + q.Encode(),
		"other.app:/oauth/callback?" + q.Encode(),
		defaultOAuthRedirect + "?" + q.Encode() + "#fragment",
		defaultOAuthRedirect + "?state=wrong&code=forged",
		defaultOAuthRedirect + "?" + q.Encode() + "&code=duplicate",
	} {
		if err := f.acceptURL(raw); err == nil || f.accepted.Load() {
			t.Fatal("forged native callback accepted")
		}
	}
	if err := f.acceptURL(defaultOAuthRedirect + "?" + q.Encode()); err != nil {
		t.Fatal(err)
	}
	if got := <-f.result; got.code != "native-code" || got.response != nil {
		t.Fatal("native callback not delivered")
	}
	if err := f.acceptURL(defaultOAuthRedirect + "?" + q.Encode()); err == nil {
		t.Fatal("native callback replay accepted")
	}
	fresh, err := newOAuthFlow(passBase, defaultOAuthClient, defaultOAuthRedirect)
	if err != nil {
		t.Fatal(err)
	}
	fresh.close()
	if err := fresh.acceptURL(defaultOAuthRedirect + "?state=" + fresh.state + "&code=late"); err == nil {
		t.Fatal("cancelled native flow accepted")
	}
}

func TestOAuthNativeExchangePersistsExactRedirect(t *testing.T) {
	var grant url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		grant = r.Form
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "native-access", RefreshToken: "native-refresh", ExpiresIn: 3600})
	}))
	defer server.Close()
	f, err := newOAuthFlow(server.URL, defaultOAuthClient, defaultOAuthRedirect)
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	store := fixtureStore(t, server.URL, "chat")
	if err := f.acceptURL(defaultOAuthRedirect + "?state=" + f.state + "&code=native-code"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s, err := f.finish(ctx, store)
	if err != nil {
		t.Fatal(err)
	}
	if s.tokens.RefreshToken != "native-refresh" || grant.Get("redirect_uri") != defaultOAuthRedirect || grant.Get("client_id") != defaultOAuthClient || grant.Get("code_verifier") != f.verifier {
		t.Fatal("native code exchange was not bound to original request")
	}
	if saved, err := store.read(); err != nil || saved.Tokens.RefreshToken != "native-refresh" {
		t.Fatal("native login was not saved", err)
	}
}

func TestOAuthSaveFailureRetainsRotatedToken(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "new", RefreshToken: "rotated", ExpiresIn: 3600})
	}))
	defer server.Close()
	store := fixtureStore(t, server.URL, "chat")
	s := fixtureOAuth(t, store, server.Client(), time.Now().Add(-time.Hour))
	// Windows denies replacement while this open handle lacks FILE_SHARE_DELETE.
	handle, err := os.Open(store.path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.access(context.Background())
	handle.Close()
	if err == nil || !s.dirty || s.tokens.RefreshToken != "rotated" {
		t.Fatal("failed persistence discarded rotated token")
	}
	if token, err := s.access(context.Background()); err != nil || token != "new" {
		t.Fatal("failed to recover persistence", err)
	}
	saved, err := store.read()
	if err != nil || saved.Tokens.RefreshToken != "rotated" || calls.Load() != 1 {
		t.Fatal("retried rotation instead of saving new token", err)
	}
}

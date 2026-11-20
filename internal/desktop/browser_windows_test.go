package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func probeLinkBrowser() error {
	temporary, err := os.MkdirTemp("", "nightcord-link-probe-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	result := make(chan error, 1)
	var once sync.Once
	finish := func(err error) { once.Do(func() { result <- err; mygo.App.Quit() }) }
	go func() { <-ctx.Done(); finish(errors.New("link browser probe timed out")) }()
	mux := http.NewServeMux()
	mux.HandleFunc("/one", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>第一页</title><body style="background:#242132;color:#fff;font:24px sans-serif;padding:32px"><h1>Nightcord 内置浏览器</h1><p>链接、历史导航与下载检查</p><a id="next" href="/two">下一页</a><script>localStorage.setItem('probe','retained')</script>`)
	})
	mux.HandleFunc("/two", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>第二页</title><a id="popup" href="/three" target="_blank">New window</a>`)
	})
	mux.HandleFunc("/three", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>第三页</title><a id="download" href="/file" download>Download</a>`)
	})
	mux.HandleFunc("/file", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="fixture.txt"`)
		w.Header().Set("Content-Type", "application/octet-stream")
		fmt.Fprint(w, "nightcord-download-fixture")
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	mygo.App.SetName("Nightcord Link Browser Probe")
	mygo.App.WhenReady(func() {
		a := newDesktop()
		a.storagePath = filepath.Join(temporary, "state.json")
		a.window = mygo.NewWindow(mygo.WindowOptions{Title: "Native parent", Width: 760, Height: 540, Content: ui.View(a.view)})
		b := a.newLinkBrowser()
		a.browser = b
		if b.web == nil {
			finish(errors.New("WebView2 creation failed"))
			return
		}
		b.load(server.URL + "/one")
		p := b.web.Page()
		downloaded := make(chan error, 1)
		p.OnWillDownload(func(e *mygo.DownloadEvent) { e.Path = filepath.Join(temporary, "fixture.txt") })
		p.OnDownloadDone(func(d *mygo.Download) { downloaded <- d.Err })
		go func() {
			waitPath := func(path string) error {
				ticker := time.NewTicker(100 * time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return ctx.Err()
					case <-ticker.C:
					}
					value, err := p.EvalContext(ctx, `location.pathname + ':' + document.readyState`)
					if err == nil && value == path+":complete" {
						return nil
					}
				}
			}
			eval := func(script string) error { _, err := p.EvalContext(ctx, script); return err }
			if err := waitPath("/one"); err != nil {
				finish(err)
				return
			}
			if path := os.Getenv("NIGHTCORD_LINK_BROWSER_SCREENSHOT"); path != "" {
				png, err := b.window.CapturePage()
				if err != nil {
					finish(err)
					return
				}
				if err = os.WriteFile(path, png, 0600); err != nil {
					finish(err)
					return
				}
				// Native CapturePage omits WebView2's separate composited surface.
				// Capture that surface as well, rather than mistaking it for a blank page.
				png, err = b.web.CapturePage()
				if err != nil {
					finish(err)
					return
				}
				if err = os.WriteFile(path+".web.png", png, 0600); err != nil {
					finish(err)
					return
				}
			}
			if err := eval(`document.getElementById('next').click()`); err != nil {
				finish(err)
				return
			}
			if err := waitPath("/two"); err != nil {
				finish(err)
				return
			}
			if !p.CanGoBack() {
				finish(errors.New("missing Back history"))
				return
			}
			p.GoBack()
			if err := waitPath("/one"); err != nil {
				finish(err)
				return
			}
			if !p.CanGoForward() {
				finish(errors.New("missing Forward history"))
				return
			}
			p.GoForward()
			if err := waitPath("/two"); err != nil {
				finish(err)
				return
			}
			if err := eval(`document.getElementById('popup').click()`); err != nil {
				finish(err)
				return
			}
			if err := waitPath("/three"); err != nil {
				finish(err)
				return
			}
			if err := eval(`document.getElementById('download').click()`); err != nil {
				finish(err)
				return
			}
			select {
			case err := <-downloaded:
				if err != nil {
					finish(err)
					return
				}
			case <-ctx.Done():
				finish(ctx.Err())
				return
			}
			data, err := os.ReadFile(filepath.Join(temporary, "fixture.txt"))
			if err != nil || string(data) != "nightcord-download-fixture" {
				finish(errors.New("download content mismatch"))
				return
			}
			mygo.RunOnMain(func() {
				b.close()
				if a.browser != nil {
					finish(errors.New("closing browser left stale window"))
					return
				}
				b = a.newLinkBrowser()
				a.browser = b
				b.load(server.URL + "/three")
				p = b.web.Page()
			})
			if err := waitPath("/three"); err != nil {
				finish(err)
				return
			}
			value, err := p.EvalContext(ctx, `localStorage.getItem('probe')`)
			if err != nil || value != "retained" {
				finish(errors.New("browser lost website session after reopening"))
				return
			}
			mygo.RunOnMain(func() {
				a.shutdown()
				if !b.closed {
					finish(errors.New("main shutdown left browser running"))
				}
			})
			finish(nil)
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	select {
	case err := <-result:
		return err
	default:
		return errors.New("browser probe ended early")
	}
}

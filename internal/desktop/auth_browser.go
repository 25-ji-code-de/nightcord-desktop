package desktop

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// This separate authorization window hosts WebView2. The main chat
// window remains a native MyGo Content view. No web page gets Go bindings.
type oauthBrowser struct {
	window       *mygo.Window
	web          *mygo.WebView
	flow         *oauthFlow
	host, status string
	closed       bool
	onExternal   func(*ui.Context)
	onCancel     func()
	onCallback   func(string)
	theme        *ui.Theme
}

func (a *desktop) openOAuthBrowser(flow *oauthFlow) error {
	if a.window == nil {
		return errors.New("native window unavailable")
	}
	b := &oauthBrowser{flow: flow, host: "id.nightcord.de5.net", status: "正在加载登录页面…", theme: a.theme}
	b.onExternal = func(c *ui.Context) { a.startOAuthMode(c, true) }
	b.onCancel = a.cancelOAuth
	b.onCallback = a.receiveOAuthURL
	b.window = mygo.NewWindow(mygo.WindowOptions{Title: "SEKAI Pass · Nightcord", Width: 560, Height: 760, MinWidth: 440, MinHeight: 540,
		UseContentSize: true, TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, TitleBarHeight: 48, BackgroundColor: "#50476A", Content: ui.View(b.view)})
	b.window.SetIcon(applicationIcon)
	a.authBrowser = b
	b.window.OnClosed(func() {
		if !b.closed {
			b.closed = true
			if a.authBrowser == b {
				a.cancelOAuth()
			}
		}
	})
	web, err := b.window.NewWebView(mygo.WebViewOptions{URL: "about:blank", Page: mygo.PageOptions{Untrusted: true, DevTools: mygo.DevToolsDisabled, Session: mygo.NewEphemeralSession()}})
	if err != nil {
		a.closeOAuthBrowser()
		return err
	}
	b.web = web
	page := web.Page()
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if b.navigate(e.URL) {
			e.PreventDefault()
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if !b.navigate(req.URL) {
			page.LoadURL(req.URL)
		}
		return nil
	})
	page.OnDidNavigate(func(raw string) {
		if u, err := url.Parse(raw); err == nil && u.Scheme == "https" {
			b.host = u.Host
		}
		b.window.Invalidate()
	})
	page.OnDidFinishLoad(func() {
		if !flow.accepted.Load() {
			b.status = ""
		}
		b.window.Invalidate()
	})
	page.OnDidFailLoad(func(err *mygo.LoadError) {
		if b.closed || flow.accepted.Load() {
			return
		}
		if err.Code == 9 {
			return
		} // WebView2 OPERATION_CANCELED while replacing about:blank.
		// Do not display/log the failed URL: it may contain an authorization code.
		b.status = "登录页面加载失败，可重试或改用系统浏览器。"
		b.window.Invalidate()
	})
	page.OnRenderProcessGone(func(string) {
		b.status = "登录页面已关闭，请重试或改用系统浏览器。"
		b.window.Invalidate()
	})
	// Some third-party providers decline embedded browsers. The external
	// option stays available in the native toolbar even if the page fails.
	time.AfterFunc(20*time.Second, func() {
		a.post(func() {
			if a.authBrowser == b && strings.HasPrefix(b.status, "正在加载") {
				b.status = "登录页面仍在加载，可重试或改用系统浏览器。"
				b.window.Invalidate()
			}
		})
	})
	if err := page.LoadURL(flow.authorizeURL()); err != nil {
		a.closeOAuthBrowser()
		return err
	}
	b.window.Invalidate()
	return nil
}

// Return true to stop a navigation. The callback is intercepted before the
// web engine tries to invoke Windows; other executable schemes are denied.
func (b *oauthBrowser) navigate(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || b.closed {
		return true
	}
	redirect, _ := url.Parse(b.flow.redirect)
	if u.Scheme == redirect.Scheme && (u.Scheme == oauthProtocol || u.Host == redirect.Host) {
		b.status = "正在完成登录…"
		b.onCallback(raw)
		b.window.Invalidate()
		return true
	}
	issuer, _ := url.Parse(b.flow.base)
	localFixture := issuer.Scheme == "http" && (issuer.Hostname() == "127.0.0.1" || issuer.Hostname() == "::1") && u.Scheme == "http" && u.Host == issuer.Host
	if (u.Scheme != "https" && !localFixture) || u.Host == "" || u.User != nil {
		b.status = "此链接无法在登录窗口中打开，请改用系统浏览器。"
		b.window.Invalidate()
		return true
	}
	return false
}

func (b *oauthBrowser) view(c *ui.Context) {
	c.SetTheme(b.theme)
	ui.Column(c).Fill().Background(ui.Hex("#50476A")).Children(func() {
		ui.Row(c).FillWidth().Height(48).Padding(0, 16).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "SEKAI Pass").Bold().FontSize(14).Grow(1)
			ui.Button(c, "取消").OnClick(b.onCancel)
		})
		ui.Row(c).FillWidth().Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, b.host).FontSize(12).SingleLine().MinWidth(0).Grow(1)
			ui.Button(c, "系统浏览器登录").OnClick(func() { b.onExternal(c) })
		})
		if b.status != "" {
			ui.Row(c).FillWidth().Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, b.status).FontSize(12).Grow(1)
				if strings.Contains(b.status, "失败") || strings.Contains(b.status, "已关闭") || strings.Contains(b.status, "仍在加载") {
					ui.Button(c, "重试").OnClick(func() {
						if b.web != nil {
							b.web.Page().LoadURL(b.flow.authorizeURL())
						}
					})
				}
			})
		}
		if b.web != nil {
			ui.WebView(c, b.web).FillWidth().Grow(1)
		}
	})
}

func (a *desktop) closeOAuthBrowser() {
	if b := a.authBrowser; b != nil {
		a.authBrowser = nil
		b.closed = true
		b.window.Close()
	}
}

func (a *desktop) focusWindow() {
	if w, ok := a.window.(interface {
		Restore()
		Show()
		Focus()
	}); ok {
		w.Restore()
		w.Show()
		w.Focus()
	}
}

func (a *desktop) receiveOAuthURL(raw string) {
	if a.authFlow == nil {
		a.authError = "这次登录已结束，请重新点击 SEKAI Pass 登录。"
		if a.oauth == nil {
			a.loginOpen = true
		}
	} else if err := a.authFlow.acceptURL(raw); err != nil {
		a.authError = err.Error()
		if a.authBrowser != nil {
			a.authBrowser.status = err.Error()
			a.authBrowser.window.Invalidate()
		}
	} else {
		a.authStatus = "正在验证授权并保存登录…"
	}
	a.focusWindow()
	a.services.Invalidate()
}

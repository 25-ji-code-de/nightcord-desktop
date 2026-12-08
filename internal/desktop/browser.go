package desktop

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type pageBrowser interface {
	load(string) error
	focus()
	close()
}

// ui.Link has its own automatic system-browser action. Pass an empty URL
// and handle the click ourselves, preserving its rich-text and keyboard role.
func (a *desktop) webLink(c *ui.Context, label, target string) ui.Element {
	return ui.Link(c, label, "").Tooltip(target).OnClick(func() { a.openLink(c, target) })
}

func browserURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "\\\r\n\t") || strings.ContainsAny(u.Host, " <>\"") {
		return "", errors.New("只能在内置浏览器中打开有效的 HTTP 或 HTTPS 网页地址")
	}
	return u.String(), nil
}

func (a *desktop) openLink(c *ui.Context, raw string) {
	if a.openNativeLink(raw) {
		return
	}
	target, err := browserURL(raw)
	if err == nil && a.browser == nil && preferExternalBrowser() {
		if err := mygo.Shell.OpenExternal(target); err != nil {
			c.Toast(err.Error())
		}
		return
	}
	if err == nil && a.browser == nil {
		if a.window == nil {
			err = errors.New("浏览窗口尚未准备好")
		} else {
			a.browser = a.newLinkBrowser()
		}
	}
	if err == nil {
		err = a.browser.load(target)
		a.browser.focus()
	}
	if err != nil {
		c.Toast(err.Error())
	}
}

type linkBrowser struct {
	window                                      *mygo.Window
	web                                         *mygo.WebView
	chrome                                      *desktop
	theme                                       *ui.Theme
	background                                  ui.Color
	address, current, title, status, downloaded string
	addressInput                                ui.Handle
	closed                                      bool
	session                                     *mygo.Session
}

func (a *desktop) newLinkBrowser() *linkBrowser {
	b := &linkBrowser{theme: a.theme, background: a.colors.navigation, title: "浏览网页"}
	// A named browser profile retains website sessions. It is separate from
	// the temporary OAuth page and scoped to this app's selected data directory.
	profile, _ := filepath.Abs(a.storagePath)
	b.session = mygo.NewSession("nightcord-links-" + scopeKey(profile, a.serverURL, "browser"))
	b.window = mygo.NewWindow(mygo.WindowOptions{Title: "浏览网页 · Nightcord", Width: 1100, Height: 780, MinWidth: 640, MinHeight: 480,
		UseContentSize: true, TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, TitleBarHeight: 42, BackgroundColor: "#50476A", Content: ui.View(b.view)})
	b.chrome = &desktop{window: b.window, rounded: a.rounded}
	b.window.SetIcon(applicationIcon)
	b.window.OnClosed(func() {
		b.closed = true
		if a.browser == b {
			a.browser = nil
		}
	})
	b.createWebView()
	return b
}

func (b *linkBrowser) createWebView() {
	web, err := b.window.NewWebView(mygo.WebViewOptions{URL: "about:blank", Page: mygo.PageOptions{Untrusted: true, DevTools: mygo.DevToolsDisabled, Session: b.session}})
	if err != nil {
		b.status = "无法启动内置浏览器，请重试或在系统浏览器中打开。"
		return
	}
	b.web = web
	p := web.Page()
	p.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if _, err := browserURL(e.URL); err != nil {
			e.PreventDefault()
			b.status = "此链接不是网页地址，未打开。"
			b.window.Invalidate()
			return
		}
		b.address = e.URL
		b.status = "正在加载…"
		b.window.Invalidate()
	})
	p.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		// target=_blank/window.open must never fall through to MyGo's external
		// browser default. Reuse this window so Back returns to the source.
		if err := b.load(req.URL); err != nil {
			b.status = err.Error()
			b.window.Invalidate()
		}
		return nil
	})
	p.OnDidNavigate(func(raw string) {
		if target, err := browserURL(raw); err == nil {
			b.current = target
			b.address = target
		}
		b.window.Invalidate()
	})
	p.OnPageTitleUpdated(func(e *mygo.TitleEvent) { e.PreventDefault(); b.title = e.Title; b.window.Invalidate() })
	p.OnDidFinishLoad(func() {
		if strings.HasPrefix(b.status, "正在加载") {
			b.status = ""
		}
		b.window.Invalidate()
	})
	p.OnDidFailLoad(func(e *mygo.LoadError) {
		if e.Code == 9 {
			return
		}
		b.status = "网页加载失败，请刷新或在系统浏览器中打开。"
		b.window.Invalidate()
	})
	p.OnRenderProcessGone(func(string) { b.status = "网页进程已退出，请刷新重试。"; b.window.Invalidate() })
	p.OnWillDownload(func(e *mygo.DownloadEvent) {
		if _, err := browserURL(strings.TrimPrefix(e.URL, "blob:")); err != nil {
			e.PreventDefault()
			b.status = "此下载地址不受支持。"
		} else {
			b.status = "正在下载：" + e.SuggestedName
		}
		b.window.Invalidate()
	})
	p.OnDownloadDone(func(d *mygo.Download) {
		if d.Err != nil {
			b.status = "下载失败，请重试。"
		} else {
			b.downloaded = d.Path
			b.status = "已保存到下载文件夹：" + filepath.Base(d.Path)
		}
		b.window.Invalidate()
	})
}

func (b *linkBrowser) load(raw string) error {
	target, err := browserURL(raw)
	if err != nil {
		return err
	}
	if b.closed {
		return errors.New("浏览窗口已关闭")
	}
	b.current, b.address, b.status = target, target, "正在加载…"
	if b.web == nil {
		b.createWebView()
	}
	if b.web != nil {
		if err := b.web.Page().LoadURL(target); err != nil {
			b.status = "网页无法打开，请刷新或使用系统浏览器。"
		}
	}
	b.window.Invalidate()
	return nil
}

func (b *linkBrowser) focus() {
	if !b.closed {
		b.window.Restore()
		b.window.Show()
		b.window.Focus()
	}
}
func (b *linkBrowser) close() {
	if !b.closed {
		b.window.Close()
	}
}

func (b *linkBrowser) external() {
	target, err := browserURL(b.current)
	if err != nil {
		return
	}
	if err := mygo.Shell.OpenExternal(target); err != nil {
		b.status = "无法打开系统浏览器，请检查默认浏览器设置。"
		b.window.Invalidate()
	}
}

func (b *linkBrowser) reload() {
	if b.web == nil {
		b.load(b.current)
	} else {
		b.status = "正在加载…"
		b.web.Page().Reload()
		b.window.Invalidate()
	}
}

func (b *linkBrowser) view(c *ui.Context) {
	c.SetTheme(b.theme)
	c.OnShortcut(ui.Cmd, ui.KeyL, func() { b.addressInput.Focus(c) })
	c.OnShortcut(ui.Cmd, ui.KeyR, b.reload)
	ui.Column(c).Fill().Background(b.background).Children(func() {
		ui.Row(c).FillWidth().Height(42).Padding(0, 16).Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Text(c, b.title).FontSize(13).SingleLine().MinWidth(0).Grow(1).DragWindow()
			ui.Row(c).Size(52, 28).Children(func() {
				if b.chrome != nil {
					b.chrome.windowDots(c)
				}
			})
		})
		ui.Row(c).FillWidth().Padding(6, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			var p *mygo.Page
			if b.web != nil {
				p = b.web.Page()
			}
			ui.Button(c, "后退").Height(36).Disabled(p == nil || !p.CanGoBack()).OnClick(func() { p.GoBack() })
			ui.Button(c, "前进").Height(36).Disabled(p == nil || !p.CanGoForward()).OnClick(func() { p.GoForward() })
			ui.Button(c, "刷新").Height(36).OnClick(b.reload)
			ui.TextInput(c, &b.address).Bind(&b.addressInput).Label("网页地址").Height(36).Grow(1).MinWidth(60).OnSubmit(func() {
				if err := b.load(b.address); err != nil {
					b.status = err.Error()
				}
			})
			ui.Button(c, "系统浏览器").Label("在系统浏览器中打开").Height(36).OnClick(b.external)
		})
		if b.web != nil {
			ui.WebView(c, b.web).FillWidth().Grow(1)
		} else {
			ui.Column(c).FillWidth().Grow(1).Center().Children(func() {
				ui.Text(c, "内置浏览器暂不可用")
				ui.Text(c, "可点击刷新重试，或使用系统浏览器打开。").FontSize(13)
			})
		}
		ui.Row(c).FillWidth().Height(32).Padding(0, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, b.status).FontSize(12).SingleLine().Grow(1).MinWidth(0)
			if b.downloaded != "" {
				ui.Button(c, "显示下载文件").Height(26).OnClick(func() { mygo.Shell.ShowItemInFolder(b.downloaded) })
			}
		})
	})
}

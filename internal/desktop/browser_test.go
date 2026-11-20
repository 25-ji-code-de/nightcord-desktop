package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

type recordingBrowser struct {
	urls            []string
	focused, closed int
}

func (b *recordingBrowser) load(raw string) error { b.urls = append(b.urls, raw); return nil }
func (b *recordingBrowser) focus()                { b.focused++ }
func (b *recordingBrowser) close()                { b.closed++ }

func TestBrowserURLValidation(t *testing.T) {
	for _, raw := range []string{"https://example.com/a?q=b#c", "http://127.0.0.1:8888/page", "https://例子.中国/路径"} {
		if _, err := browserURL(raw); err != nil {
			t.Fatalf("valid web URL rejected: %s", raw)
		}
	}
	for _, raw := range []string{"javascript:alert(1)", "file:///C:/Windows/notepad.exe", "data:text/html,test", "net.de5.nightcord.desktop:/oauth/callback?code=x", "https://user:pass@example.com", "https://", "https://example.com\n/path", "https://example.com\\@other.test"} {
		if _, err := browserURL(raw); err == nil {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
}

func TestWebLinksStayInApplication(t *testing.T) {
	for _, tc := range []struct{ name, body, label, target string }{
		{"inline", "https://example.com/path", "打开网页 https://example.com/path", "https://example.com/path"},
		{"nested", "**网址 https://example.com/path**", "打开网页 https://example.com/path", "https://example.com/path"},
		{"card", "<$SEKAI:Embed:title=Example:https://example.com/path>", "打开链接 Example", "https://example.com/path"},
		{"file", "[file:https://example.com/sample.pdf|sample.pdf|128]", "sample.pdf", "https://example.com/sample.pdf"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newDesktop()
			browser := &recordingBrowser{}
			a.browser = browser
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, tc.body) }, 700, 300)
			click(t, tt, tc.label)
			if len(browser.urls) != 1 || browser.urls[0] != tc.target || browser.focused != 1 || len(tt.OpenedURLs()) != 0 {
				t.Fatalf("link escaped internal browser: %v / %v", browser.urls, tt.OpenedURLs())
			}
		})
	}
	a := newDesktop()
	browser := &recordingBrowser{}
	a.browser = browser
	tt := ui.NewTester(func(c *ui.Context) { a.webLink(c, "Invalid", "javascript:alert(1)") }, 600, 120)
	click(t, tt, "Invalid")
	if len(browser.urls) != 0 || len(tt.OpenedURLs()) != 0 {
		t.Fatal("invalid link reached browser")
	}
}

func TestBrowserToolbarFitsAndWindowControls(t *testing.T) {
	for _, width := range []int{640, 1100} {
		a := newDesktop()
		w := &testWindow{}
		b := &linkBrowser{theme: a.theme, background: a.colors.navigation, title: "一个很长的网页标题", chrome: &desktop{window: w, rounded: true}}
		tt := ui.NewTester(b.view, width, 480)
		tt.Frame()
		for _, label := range []string{"后退", "前进", "刷新", "网页地址", "在系统浏览器中打开"} {
			r, ok := tt.Find(label)
			if !ok || r.X < 0 || r.X+r.W > float32(width) {
				t.Fatalf("%s offscreen at %d: %+v", label, width, r)
			}
		}
		click(t, tt, "最小化窗口")
		click(t, tt, "最大化窗口")
		click(t, tt, "关闭窗口")
		if w.minimized != 1 || w.toggles != 1 || w.closed != 1 {
			t.Fatal("browser dots did not control its own window")
		}
	}
}

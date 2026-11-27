package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFormatTokensRoundTrip(t *testing.T) {
	for _, test := range []struct {
		f             formatEditor
		kind, payload string
		desc          map[string]string
	}{
		{formatEditor{kind: "code", content: "if x > 1 {\n  @Nako [stamp0042]\n}", language: "go", codeName: "demo:源码.go", collapse: true}, "code", "if x > 1 {\n  @Nako [stamp0042]\n}", map[string]string{"name": "demo:源码.go", "collapse": "true", "enc": "base64"}},
		{formatEditor{kind: "link", url: "https://example.org/?a=1&b=2", caption: "链接 + 标题", source: "来源;网站", description: "简介", tint: true, accent: ui.Hex("#123456")}, "embed", "https://example.org/?a=1&b=2", map[string]string{"title": "链接 + 标题", "domain": "来源;网站", "color": "123456"}},
		{formatEditor{kind: "color", content: "彩字", ink: ui.Hex("#112233"), preserve: true, spoiler: true}, "format", "彩字", map[string]string{"color": "112233", "preserve": "true", "spoiler": "true"}},
		{formatEditor{kind: "media", media: "图片", resource: "images/demo", width: "320", height: "640", hideImage: true}, "image", "images/demo", map[string]string{"w": "320", "h": "640", "spoiler": "true"}},
		{formatEditor{kind: "media", media: "自定义贴纸", resource: "stickers/demo"}, "stamp", "stickers/demo", map[string]string{"custom": "true"}},
		{formatEditor{kind: "media", media: "音乐", resource: "https://example.org/song.ogg?x=1", track: "新曲", artist: "K", duration: "90.5"}, "files", "https://example.org/song.ogg?x=1", map[string]string{"title": "新曲", "artist": "K", "type": "audio/ogg", "duration": "90.5"}},
		{formatEditor{kind: "media", media: "文件", resource: "files/demo", filename: "工程.zip", size: "128"}, "files", "files/demo", map[string]string{"name": "工程.zip", "size": "128"}},
	} {
		wire, err := formatToken(test.f)
		if err != nil {
			t.Fatal(err)
		}
		p, n := sekaiAt(wire)
		if n != len(wire) || p.kind != test.kind || p.text != test.payload {
			t.Fatalf("round trip: %s → %+v", wire, p)
		}
		for key, value := range test.desc {
			if p.desc[key] != value {
				t.Fatalf("descriptor %s: %+v", key, p.desc)
			}
		}
	}
	for _, f := range []formatEditor{{kind: "link", url: "javascript:alert(1)"}, {kind: "media", media: "图片", resource: "images/demo", width: "30"}, {kind: "media", media: "图片", resource: "images/demo", width: "1.5", height: "2"}, {kind: "media", media: "文件", resource: "files/demo", size: "NaN"}, {kind: "media", media: "音乐", resource: "files/demo"}, {kind: "media", media: "图片", resource: "../demo"}} {
		if _, err := formatToken(f); err == nil {
			t.Fatalf("invalid form accepted: %+v", f)
		}
	}
}

func TestFormatPopoverAndDraftSafety(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	before, _ := tt.Find("输入框容器")
	click(t, tt, "消息输入框")
	tt.Type("前文 后文")
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	click(t, tt, "文本格式")
	tt.Frame()
	after, _ := tt.Find("输入框容器")
	panel, ok := tt.Find("文本格式面板")
	if !ok || before != after || panel.Y+panel.H > after.Y-7 {
		t.Fatalf("popover displaced composer: before=%+v after=%+v panel=%+v", before, after, panel)
	}
	click(t, tt, "链接卡片")
	click(t, tt, "网址输入框")
	tt.Type("https://example.org")
	click(t, tt, "标题（可选）输入框")
	tt.Type("参考")
	click(t, tt, "插入草稿")
	tt.Frame()
	if a.formatOpen || !strings.HasPrefix(a.draft, "前文 <$SEKAI:Embed:") || !strings.HasSuffix(a.draft, ">后文") {
		t.Fatalf("form replaced wrong range: %s open=%v editor=%+v", a.draft, a.formatOpen, a.format)
	}
	if !tt.Focused("消息输入框") {
		t.Fatal("format insertion did not restore composer focus")
	}
	click(t, tt, "文本格式")
	click(t, tt, "代码块")
	click(t, tt, "代码输入框")
	tt.Type("x > 1")
	a.draft += " 上传完成"
	tt.Frame()
	changed := a.draft
	click(t, tt, "插入草稿")
	tt.Frame()
	if a.draft != changed || !a.formatOpen || !tt.HasText("草稿已更新，请重新选择插入位置。") {
		t.Fatalf("stale form result: draft=%q changed=%q open=%v form=%+v", a.draft, changed, a.formatOpen, a.format)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.formatOpen {
		t.Fatal("escape did not close form")
	}
	click(t, tt, "文本格式")
	click(t, tt, "消息输入框")
	if a.formatOpen {
		t.Fatal("outside click did not dismiss form")
	}
}

func TestFormatSelectionAndLength(t *testing.T) {
	for _, test := range []struct {
		draft, mark, want string
		start, end, caret int
	}{
		{"前文引用后文", "> ", "前文\n> 引用\n后文", 2, 4, 7},
		{"一\n\n二", "**", "**一**\n\n**二**", 0, 4, 12},
		{"前后", "`", "前``后", 1, 1, 2},
	} {
		a := newDesktop()
		a.draft = test.draft
		a.completionStart, a.completionEnd = test.start, test.end
		a.toggleFormat()
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Button(c, "应用").OnClick(func() { a.wrapDraft(test.mark, c) })
		}, 400, 200)
		click(t, tt, "应用")
		if a.draft != test.want || a.pendingCaret == nil || *a.pendingCaret != test.caret {
			t.Fatalf("selection result: %q caret=%v", a.draft, a.pendingCaret)
		}
	}
	a := newDesktop()
	a.draft = strings.Repeat("😀", 127)
	a.completionStart, a.completionEnd = 127, 127
	a.toggleFormat()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Button(c, "应用").OnClick(func() { a.wrapDraft("**", c) })
	}, 400, 200)
	click(t, tt, "应用")
	if a.draft != strings.Repeat("😀", 127) || !a.formatOpen || a.format.error == "" {
		t.Fatal("oversized token truncated or replaced draft")
	}
}

func TestFormatMediaOptionsAndIdentity(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "文本格式")
	click(t, tt, "媒体卡片")
	if !tt.Focused("资源网址或资源 ID输入框") {
		t.Fatal("media form did not focus first resource field")
	}
	tt.Type("images/demo")
	click(t, tt, "更多选项")
	click(t, tt, "宽度（像素）输入框")
	tt.Type("320")
	formatClick(t, tt, "插入草稿")
	tt.Frame()
	if a.format.error != "图片宽度和高度需要一起填写。" || a.draft != "" {
		t.Fatal("partial dimensions accepted")
	}
	click(t, tt, "高度（像素）输入框")
	tt.Type("640")
	formatClick(t, tt, "插入草稿")
	tt.Frame()
	parts := sekaiParts(a.draft)
	if len(parts) != 1 || parts[0].kind != "image" || parts[0].desc["w"] != "320" || parts[0].desc["h"] != "640" {
		t.Fatalf("media form token: %s", a.draft)
	}
	click(t, tt, "文本格式")
	click(t, tt, "文字颜色")
	click(t, tt, "文字颜色选择")
	tt.Frame()
	if !a.format.colorOpen {
		t.Fatal("color control did not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.formatOpen || a.format.colorOpen {
		t.Fatal("nested color picker escape closed wrong panel")
	}
	a.activateIdentity("sekai:other")
	tt.Frame()
	if a.formatOpen || a.format.draft != "" {
		t.Fatal("identity change retained format selection")
	}
}

func formatClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 12; i++ {
		panel, ok := tt.Find("文本格式面板")
		if !ok {
			t.Fatal("format panel closed")
		}
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		if r.W > 0 && r.H > 0 && r.Y >= panel.Y+10 && r.Y+r.H <= panel.Y+panel.H-10 {
			click(t, tt, label)
			return
		}
		delta := float32(80)
		if r.Y < panel.Y+10 {
			delta = -80
		}
		tt.Scroll(panel.X+panel.W-16, panel.Y+panel.H/2, 0, delta)
	}
	t.Fatalf("could not scroll to %s", label)
}

func TestFormatReferenceSnapshots(t *testing.T) {
	dir := os.Getenv("NIGHTCORD_SNAPSHOTS")
	if dir == "" {
		t.Skip("explicit screenshot capture")
	}
	for _, width := range []int{1200, 900, 760} {
		height := 780
		if width == 760 {
			height = 540
		}
		for _, kind := range []string{"home", "link", "color", "code", "media"} {
			a := newDesktop()
			a.toggleFormat()
			if kind != "home" {
				a.openFormatEditor(kind)
				a.format.focusPending = false
			}
			tt := ui.NewTester(a.view, width, height)
			tt.Frame()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			panel, ok := tt.Find("文本格式面板")
			if !ok || panel.Y < 0 || panel.Y+panel.H > float32(height) {
				t.Fatalf("format panel bounds: %+v", panel)
			}
			if kind == "home" {
				for _, label := range []string{"文字颜色", "代码块", "链接卡片", "媒体卡片"} {
					if _, ok := tt.Find(label); !ok {
						t.Fatalf("home missing %s: %v", label, tt.Texts())
					}
				}
			}
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("format-%s-%d.png", kind, width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func formatTabTo(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 20 && !tt.Focused(label); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused(label) {
		t.Fatalf("Tab did not reach %s", label)
	}
}

func TestFormatSelectionFocusAndValidation(t *testing.T) {
	for _, selection := range []string{"https://example.org/夜", "夜の作品 😀"} {
		t.Run(selection, func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, 360, 640)
			click(t, tt, "消息输入框")
			tt.Type(selection)
			tt.Key(ui.Cmd, ui.KeyA)
			click(t, tt, "文本格式")
			click(t, tt, "链接卡片")
			target := "网址输入框"
			if strings.HasPrefix(selection, "https:") {
				target = "标题（可选）输入框"
			}
			if !tt.Focused(target) {
				t.Fatal("wrong selection entry focus", target)
			}
			if target == "网址输入框" {
				tt.Type("https://example.org")
			} else {
				tt.Type("夜の作品 😀")
			}
			formatClick(t, tt, "插入草稿")
			p := sekaiParts(a.draft)
			if a.formatOpen || !tt.Focused("消息输入框") || len(p) != 1 || p[0].desc["title"] != "夜の作品 😀" {
				t.Fatal("selected range did not become link", a.draft)
			}
		})
	}
	for _, test := range []struct {
		name, kind, target string
		setup              func(*formatEditor)
	}{
		{"url", "link", "网址", func(f *formatEditor) { f.url = "javascript:bad" }},
		{"content", "color", "文字", func(f *formatEditor) {}},
		{"code", "code", "代码", func(f *formatEditor) {}},
		{"language", "code", "语言（可选）", func(f *formatEditor) { f.content = "夜"; f.language = strings.Repeat("x", 33) }},
		{"resource", "media", "资源网址或资源 ID", func(f *formatEditor) { f.resource = "../bad" }},
		{"missing-height", "media", "高度（像素）", func(f *formatEditor) { f.resource = "images/demo"; f.width = "320" }},
		{"negative-width", "media", "宽度（像素）", func(f *formatEditor) { f.resource = "images/demo"; f.width = "-1"; f.height = "200" }},
		{"size", "media", "大小（kB）", func(f *formatEditor) { f.media = "文件"; f.resource = "files/demo"; f.size = "NaN" }},
		{"duration", "media", "时长（秒）", func(f *formatEditor) { f.media = "音频"; f.resource = "files/demo"; f.duration = "-1" }},
		{"track", "media", "曲名", func(f *formatEditor) { f.media = "音乐"; f.resource = "files/demo" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			a.toggleFormat()
			a.openFormatEditor(test.kind)
			test.setup(&a.format)
			tt := ui.NewTester(a.view, 360, 400)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			formatTabTo(t, tt, "插入草稿")
			tt.Key(0, ui.KeyEnter)
			if a.format.error == "" || !a.formatOpen || a.draft != "" || !tt.Focused(test.target+"输入框") {
				t.Fatalf("validation lost field/draft: %s %+v", test.target, a.format)
			}
			field, _ := tt.Find(test.target + "输入框")
			panel, _ := tt.Find("文本格式面板")
			if field.H <= 0 || field.Y < panel.Y || field.Y+field.H > panel.Y+panel.H {
				t.Fatal("invalid field not revealed", field, panel)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("1")
			if a.format.error != "" {
				t.Fatal("editing did not clear error")
			}
		})
	}
}

func TestFormatMediaSwitchAndTint(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 760, 640)
	click(t, tt, "文本格式")
	click(t, tt, "媒体卡片")
	tt.Type("files/demo.mp3")
	click(t, tt, "更多选项")
	// Keep each media type's entries when switching, but validate/encode only
	// those belonging to the selected type, as the web disables hidden fields.
	a.format.width, a.format.height = "320", "200"
	for _, kind := range []string{"音乐", "自定义贴纸", "图片", "文件"} {
		formatClick(t, tt, "媒体类型")
		if !a.formatOpen || !tt.Focused("选择媒体类型") {
			t.Fatal("clicking the media label dismissed the panel or lost focus")
		}
		formatClick(t, tt, "选择媒体类型")
		click(t, tt, kind)
		if a.format.media != kind || a.format.resource != "files/demo.mp3" {
			t.Fatal("media switch lost resource")
		}
		if kind == "自定义贴纸" {
			if _, ok := tt.Find("更多选项"); ok {
				t.Fatal("sticker retained options")
			}
		}
	}
	a.format.filename = "夜.mp3"
	formatClick(t, tt, "插入草稿")
	p := sekaiParts(a.draft)
	if len(p) != 1 || p[0].desc["name"] != "夜.mp3" || p[0].desc["w"] != "" {
		t.Fatal("hidden media fields leaked", a.draft)
	}
	click(t, tt, "文本格式")
	click(t, tt, "链接卡片")
	tt.Type("https://example.org")
	formatClick(t, tt, "更多选项")
	formatTabTo(t, tt, "自定义强调色")
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("插入草稿") {
		t.Fatal("disabled accent remains in tab order")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Key(0, ui.KeySpace)
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("卡片强调色") {
		t.Fatal("enabled accent not reachable")
	}
	tt.Key(0, ui.KeyEnter)
	if !a.format.colorOpen {
		t.Fatal("accent picker did not open")
	}
	tt.Key(0, ui.KeyEscape)
	if !a.formatOpen || !tt.Focused("卡片强调色") {
		t.Fatal("accent escape focus")
	}
	tt.Key(ui.Shift, ui.KeyTab)
	tt.Key(0, ui.KeySpace)
	if a.format.colorOpen || a.format.tint {
		t.Fatal("disabling tint retained picker")
	}
	formatClick(t, tt, "插入草稿")
	p = sekaiParts(a.draft)
	if p[len(p)-1].desc["color"] != "" {
		t.Fatal("disabled tint leaked into token")
	}
}

func TestFormatEditorThemesAndTooltip(t *testing.T) {
	for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
		for _, width := range []int{320, 1200} {
			t.Run(fmt.Sprintf("%s-%d", palette, width), func(t *testing.T) {
				a := chatVisualFixture()
				defer a.closeAccountFeatures()
				a.paletteName = palette
				a.applyAppearance()
				tt := ui.NewTester(a.view, width, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				capture := func(state string) {
					tt.Move(float32(width-2), 2)
					capturePrivateRound(t, tt, fmt.Sprintf("format-editor-%s-%s-%d", state, palette, width))
				}
				click(t, tt, "消息输入框")
				tt.Type("https://example.org/夜")
				tt.Key(ui.Cmd, ui.KeyA)
				click(t, tt, "文本格式")
				click(t, tt, "链接卡片")
				tt.Type("夜の作品")
				if !tt.Focused("标题（可选）输入框") {
					t.Fatal("link caption focus")
				}
				capture("link")
				tt.Key(0, ui.KeyEscape)
				click(t, tt, "消息输入框")
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(0, ui.KeyBackspace)
				click(t, tt, "文本格式")
				click(t, tt, "文字颜色")
				tt.Type("夜の色彩")
				formatTabTo(t, tt, "原色模式")
				tt.Advance(700 * time.Millisecond)
				tip, ok := tt.Find("原色模式说明")
				if !ok || tip.W <= 0 || tip.X < 0 || tip.X+tip.W > float32(width) || tip.Y < 0 {
					t.Fatal("tooltip missing or overflows", tip)
				}
				capture("truecolor")
				tt.Key(0, ui.KeyEscape)
				if !a.formatOpen || !tt.Focused("原色模式") {
					t.Fatal("tooltip escape closed parent")
				}
				if _, ok := tt.Find("原色模式说明"); ok {
					t.Fatal("tooltip did not dismiss")
				}
				tt.Key(0, ui.KeyEscape)
				if a.formatOpen {
					t.Fatal("second escape did not close format")
				}
				click(t, tt, "文本格式")
				click(t, tt, "媒体卡片")
				tt.Type("files/demo.mp3")
				formatClick(t, tt, "选择媒体类型")
				click(t, tt, "音乐")
				formatTabTo(t, tt, "曲名输入框")
				tt.Type("夜の曲")
				tt.Key(0, ui.KeyTab)
				tt.Type("K")
				capture("music")
			})
		}
	}
}

func TestFormatCoarseTargetsAndZoom(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, int(360*scale), int(640*scale))
			tt.SetZoom(scale)
			tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
			click(t, tt, "文本格式")
			tt.Key(ui.Shift, ui.KeyTab)
			for _, label := range []string{"关闭文本格式", "文字颜色", "代码块", "链接卡片", "媒体卡片"} {
				formatTabTo(t, tt, label)
				r, _ := tt.Find(label)
				if r.H < 44*scale {
					t.Fatal("touch target too small", label, r)
				}
			}
			tt.Key(0, ui.KeyEnter)
			formatTabTo(t, tt, "插入草稿")
			r, _ := tt.Find("插入草稿")
			if r.H < 44*scale {
				t.Fatal("touch apply too small", r)
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.Focused("资源网址或资源 ID输入框") {
				t.Fatal("zoomed validation focus")
			}
		})
	}
}

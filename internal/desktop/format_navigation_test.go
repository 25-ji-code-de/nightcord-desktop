package desktop

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The format popover must remain usable above the composer even when the
// window is too short to show its fields at once.
func TestFormatNavigationAndBounds(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			click(t, tt, "消息输入框")
			for i := 0; i < 6 && !tt.Focused("文本格式"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("文本格式") {
				t.Fatal("format trigger not keyboard reachable")
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.Focused("加粗") {
				t.Fatal("opening must focus first formatting action")
			}
			panel, _ := tt.Find("文本格式面板")
			composer, _ := tt.Find("输入框容器")
			if panel.X < 0 || panel.Y < 0 || panel.W > composer.W || panel.X+panel.W > float32(size[0]) || panel.Y+panel.H > composer.Y-7 {
				t.Fatalf("popover overflows composer/window: panel=%+v composer=%+v", panel, composer)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("format-detail-home-%dx%d", size[0], size[1]))
			formatClick(t, tt, "代码块")
			if !tt.Focused("代码输入框") {
				t.Fatal("editor entry focus")
			}
			tt.Type("const 夜 = 25;")
			capturePrivateRound(t, tt, fmt.Sprintf("format-detail-code-%dx%d", size[0], size[1]))
			formatClick(t, tt, "更多选项")
			for i := 0; i < 12 && !tt.Focused("代码名称输入框"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("代码名称输入框") {
				t.Fatal("expanded field not keyboard reachable")
			}
			tt.Type("night.js")
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("插入草稿") {
				t.Fatal("expanded apply focus")
			}
			button, _ := tt.Find("插入草稿")
			panel, _ = tt.Find("文本格式面板")
			if button.Y < panel.Y || button.Y+button.H > panel.Y+panel.H {
				t.Fatal("keyboard did not reveal apply button")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("format-detail-expanded-%dx%d", size[0], size[1]))
			for i := 0; i < 12 && !tt.Focused("返回文本格式"); i++ {
				tt.Key(ui.Shift, ui.KeyTab)
			}
			if !tt.Focused("返回文本格式") {
				t.Fatal("back not keyboard reachable")
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.Focused("代码块") {
				t.Fatal("back must return to previous home entry")
			}
			tt.Key(0, ui.KeyEscape)
			if a.formatOpen || !tt.Focused("文本格式") || a.draft != "" {
				t.Fatal("escape must return to trigger without modifying draft")
			}
			click(t, tt, "文本格式")
			formatClick(t, tt, "代码块")
			tt.Type("夜")
			// Reach and submit with the keyboard, including scrolling in short windows.
			for i := 0; i < 12 && !tt.Focused("插入草稿"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("插入草稿") {
				t.Fatal("apply not keyboard reachable")
			}
			tt.Key(0, ui.KeyEnter)
			if a.formatOpen || !tt.Focused("消息输入框") || len(sekaiParts(a.draft)) != 1 {
				t.Fatal("keyboard insertion did not restore draft focus")
			}
		})
	}
}

func TestFormatDismissalFocus(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 760, 640)
	click(t, tt, "文本格式")
	click(t, tt, "文字颜色")
	click(t, tt, "文字颜色选择")
	tt.Key(0, ui.KeyEscape)
	if !a.formatOpen || a.format.colorOpen || !tt.Focused("文字颜色选择") {
		t.Fatal("color escape must return to color button")
	}
	tt.Key(0, ui.KeyEscape)
	if a.formatOpen || !tt.Focused("文本格式") {
		t.Fatal("outer escape must return to format trigger")
	}
	click(t, tt, "文本格式")
	click(t, tt, "关闭文本格式")
	if a.formatOpen || !tt.Focused("文本格式") {
		t.Fatal("close button must return to trigger")
	}
	click(t, tt, "文本格式")
	click(t, tt, "消息输入框")
	if a.formatOpen || !tt.Focused("消息输入框") {
		t.Fatal("outside click must keep destination focus")
	}
	click(t, tt, "文本格式")
	formatClick(t, tt, "媒体卡片")
	// Tabbing past the final field closes a non-modal popover without trapping focus.
	for i := 0; i < 20 && a.formatOpen; i++ {
		tt.Key(0, ui.KeyTab)
	}
	if a.formatOpen {
		t.Fatal("tab out did not dismiss format panel")
	}
	click(t, tt, "文本格式")
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	if a.panel != "search" || a.formatOpen || !tt.Focused("搜索关键词") {
		t.Fatal("tool switch retained popover or stole search focus")
	}
}

func TestFormatOptionsMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			click(t, tt, "文本格式")
			click(t, tt, "代码块")
			click(t, tt, "更多选项")
			tt.Advance(40 * time.Millisecond)
			r, _ := tt.Find("更多选项箭头")
			clip := image.Rect(int(r.X)-4, int(r.Y)-4, int(r.X+r.W)+4, int(r.Y+r.H)+4)
			mid := tt.Image()
			tt.Advance(200 * time.Millisecond)
			end := tt.Image()
			changed := false
			for y := clip.Min.Y; y < clip.Max.Y; y++ {
				for x := clip.Min.X; x < clip.Max.X; x++ {
					if mid.At(x, y) != end.At(x, y) {
						changed = true
					}
				}
			}
			if changed == reduce {
				t.Fatalf("arrow transition changed=%v reduce-motion=%v", changed, reduce)
			}
		})
	}
}

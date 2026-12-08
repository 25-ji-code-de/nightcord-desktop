package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMediaPickerResponsiveGrid(t *testing.T) {
	for _, source := range []string{"public", "dm"} {
		for _, width := range []int{320, 360, 520, 521, 760, 1200} {
			t.Run(fmt.Sprintf("%s-%d", source, width), func(t *testing.T) {
				a := newDesktop()
				if source == "dm" {
					a.shutdown()
					a = mainDMFixture()
				}
				defer a.shutdown()
				tt := ui.NewTester(a.view, width, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				label, category := "输入补全", "smileys_&_emotion"
				if source == "dm" {
					click(t, tt, "私信输入框")
					tt.Type("保留文字")
					click(t, tt, "选择表情")
					label = "会话表情选择器"
				} else {
					click(t, tt, "消息输入框")
					tt.Type("::")
				}
				tt.Frame()
				panel, ok := tt.Find(label)
				if !ok || panel.X < 0 || panel.X+panel.W > float32(width) {
					t.Fatalf("picker outside viewport: %+v", panel)
				}
				columns := 5
				if width <= 520 {
					columns = 4
				}
				options := a.pickerOptions("emoji", "", category)
				first, ok := tt.Find("表情 " + options[0].label)
				if !ok {
					t.Fatal("first item missing")
				}
				for i := 1; i <= columns; i++ {
					r, ok := tt.Find("表情 " + options[i].label)
					if !ok || r.X < panel.X || r.X+r.W > panel.X+panel.W || (i < columns && math.Abs(float64(r.Y-first.Y)) > 1) || (i == columns && r.Y <= first.Y) {
						t.Fatalf("item %d does not follow %d-column grid: %+v first=%+v", i, columns, r, first)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("%s-picker-grid-%d", source, width))
				click(t, tt, "表情 "+options[columns].label)
				if source == "dm" {
					if a.dmDraft().Text != "保留文字"+options[columns].insertion || !tt.Focused("私信输入框") {
						t.Fatal("second-row choice lost draft or focus")
					}
				} else if a.draft != options[columns].insertion || !tt.Focused("消息输入框") {
					t.Fatal("second-row choice lost insertion or focus", a.draft)
				}
			})
		}
	}
}

func TestMainDMPickerBoundsKeyboardAndScope(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			click(t, tt, "私信输入框")
			tt.Type("保留文字")
			click(t, tt, "选择表情")
			tt.Frame()
			if !tt.Focused("分类 表情") || a.dmDraft().Text != "保留文字" || a.windowDialog() != "" {
				t.Fatal("picker focus/draft/window scope")
			}
			panel, _ := tt.Find("会话表情选择器")
			composer, _ := tt.Find("私信输入栏")
			if panel.X < 0 || panel.Y < 0 || panel.X+panel.W > float32(size[0]) || panel.Y+panel.H > composer.Y+1 || panel.H > float32(size[1])*.45+1 {
				t.Fatalf("picker bounds: %+v composer: %+v", panel, composer)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("dm-picker-%dx%d", size[0], size[1]))
			if size[1] == 640 {
				capturePrivateRound(t, tt, fmt.Sprintf("dm-picker-%d", size[0]))
			}
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			if !tt.Focused("分类 人物") {
				t.Fatal("category roving focus")
			}
			tt.Key(0, ui.KeyHome)
			tt.Frame()
			tt.Key(0, ui.KeyTab)
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.privatePicker.open || !tt.Focused("私信输入框") || !strings.HasPrefix(a.dmDraft().Text, "保留文字:") {
				t.Fatal("keyboard selection did not insert/restore", a.dmDraft().Text)
			}
			click(t, tt, "选择表情")
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.privatePicker.open || !tt.Focused("私信输入框") || a.panel != "dm" || a.dm.listOnly {
				t.Fatal("picker Escape navigated away")
			}
			a.dmDraft().Text = ""
			a.setPrivateReply(a.dmDraft(), a.dm.messages[0], "雪")
			tt.Frame()
			if !tt.HasText("取消回复") {
				t.Fatal("missing composer reply preview")
			}
			if size[1] == 640 {
				tt.Move(float32(size[0]-1), 639)
				capturePrivateRound(t, tt, fmt.Sprintf("dm-reply-%d", size[0]))
			}
			click(t, tt, "选择表情")
			a.dm.mode = "read-only"
			tt.Frame()
			if a.privatePicker.open || tt.HasText("会话表情选择器") {
				t.Fatal("read-only left picker active")
			}
		})
	}
}

func TestMainDMMessageAndListFocus(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 360, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click(t, tt, "私信输入框")
	for i := 0; i < 12 && !tt.Focused("私信消息行 2"); i++ {
		tt.Key(ui.Shift, ui.KeyTab)
	}
	if !tt.Focused("私信消息行 2") {
		t.Fatal("message not keyboard reachable")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.Focused("私信输入框") || a.dm.listOnly {
		t.Fatal("message Escape must restore composer before navigating")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.dm.listOnly || !tt.Focused("私信列表标题") {
		t.Fatal("list return focus")
	}
	click(t, tt, "私信管理")
	click(t, tt, "私信请求")
	tt.Frame()
	if !tt.Focused("私信筛选标题") {
		t.Fatal("filter return focus")
	}
}

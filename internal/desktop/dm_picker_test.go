package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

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

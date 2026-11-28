package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestSettingsCompactCategoriesAndBack(t *testing.T) {
	for _, width := range []int{320, 760, 900, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.settingsOpen = true
			tt := ui.NewTester(a.view, width, 640)
			prefs := ui.Preferences{ReduceMotion: true}
			if width == 900 {
				prefs.Pointer = ui.PointerCoarse
			}
			tt.SetPreferences(prefs)
			tt.Frame()
			if width == 900 {
				if !a.settingsMobilePage {
					t.Fatal("resizing should preserve selected page")
				}
				click(t, tt, "返回设置分类")
			}
			compact := width <= 900
			if compact && tt.HasText("提醒音量") {
				t.Fatal("compact shows contents before choosing category")
			}
			click(t, tt, "设置分类 声音与免打扰")
			tt.Frame()
			tt.Frame()
			if !tt.HasText("提醒音量") || compact && !tt.HasText("返回设置分类") {
				t.Fatal("category missing")
			}
			if compact {
				click(t, tt, "返回设置分类")
				tt.Frame()
				if !tt.Focused("设置分类 声音与免打扰") {
					t.Fatal("back focus")
				}
				click(t, tt, "设置分类 消息提醒")
				tt.Frame()
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if !a.settingsOpen || a.settingsMobilePage {
					t.Fatal("first Escape should return to categories")
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.settingsOpen {
					t.Fatal("second Escape should close")
				}
			}
		})
	}
}
func TestAlertControlKeyboardAndLayout(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.settingsOpen = true
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("settings-home-%d", width))
			for i, page := range settingsPages {
				if i == 0 {
					continue
				}
				a.selectSettingsPage(i)
				tt.Frame()
				tt.Frame()
				tt.Move(float32(width-1), 639)
				capturePrivateRound(t, tt, fmt.Sprintf("settings-%s-%d", page.key, width))
			}
			a.selectSettingsPage(1)
			tt.Frame()
			tt.Frame()
			r, ok := tt.Find("提醒音量")
			if !ok || r.W < 80 || r.X+r.W > float32(width) {
				t.Fatal("volume bounds", r)
			}
			focusToolWithTab(t, tt, "提醒音量")
			tt.Key(0, ui.KeyRight)
			if a.alertsFor(a.currentAlertScope()).Volume != 55 {
				t.Fatal("slider keyboard/step")
			}
			focusToolWithTab(t, tt, "暂停提醒时长")
			tt.Key(0, ui.KeyDown)
		})
	}
}
func TestAlertRadioKeyboardAndRecentDisclosure(t *testing.T) {
	a := newDesktop()
	a.settingsOpen = true
	a.settingsPage = "messages"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	focusToolWithTab(t, tt, "新消息悬浮提醒：未被查看时")
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if a.alertsFor(a.currentAlertScope()).MessageNotice != "always" || !tt.Focused("新消息悬浮提醒：始终") {
		t.Fatal("radio selection/focus")
	}
	tt.Key(0, ui.KeyLeft)
	if a.alertsFor(a.currentAlertScope()).MessageNotice != "away" {
		t.Fatal("second radio move")
	}
	for i, page := range settingsPages {
		if page.key == "presence" {
			a.selectSettingsPage(i)
			break
		}
	}
	tt.Frame()
	tt.Frame()
	a.alerts.presenceScope = a.currentAlertScope()
	a.alerts.recent = []string{"测试成员上线"}
	focusToolWithTab(t, tt, "近期动态")
	tt.Key(0, ui.KeyEnter)
	tt.Advance(250 * time.Millisecond)
	if !a.alertActivityOpen || !tt.HasText("测试成员上线") {
		t.Fatal("recent disclosure")
	}
}

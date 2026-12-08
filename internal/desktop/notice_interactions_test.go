package desktop

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNoticeTouchDismiss(t *testing.T) {
	for _, width := range []int{360, 760, 1200} {
		for _, scenario := range []struct {
			name    string
			dx, dy  float32
			dismiss bool
		}{
			{"right", 100, 0, true}, {"left", -100, 0, true},
			{"short", 70, 0, false}, {"threshold", 71, 44, true},
			{"vertical-limit", 100, 45, false}, {"vertical", 0, 60, false},
			{"outside", 500, 0, false},
		} {
			t.Run(fmt.Sprintf("%d/%s", width, scenario.name), func(t *testing.T) {
				a := navigationFixture()
				defer a.shutdown()
				a.draft = "保留我的草稿"
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				click(t, tt, "消息输入框")
				showNoticeFixture(a, "message")
				tt.Frame()
				r, _ := tt.Find("消息提醒卡片")
				x, y := r.X+r.W/2, r.Y+40
				tt.TouchDown(1, x, y)
				tt.TouchMove(1, x+scenario.dx, y+scenario.dy)
				if a.alerts.notice == nil {
					t.Fatal("dismissed before release")
				}
				tt.TouchUp(1, x+scenario.dx, y+scenario.dy)
				tt.Frame()
				if (a.alerts.notice == nil) != scenario.dismiss {
					t.Fatal("wrong release outcome")
				}
				if a.panel != "chat" || a.draft != "保留我的草稿" || a.readMessages[2] || a.toolJumpFocusID != 0 || !tt.Focused("消息输入框") {
					t.Fatal("swipe opened/read message or changed draft/focus")
				}
			})
		}
	}
}

func TestNoticeTouchCancellationAndReplacement(t *testing.T) {
	for _, action := range []string{"cancel", "second-finger", "replacement", "dialog", "drawer", "background", "scope"} {
		t.Run(action, func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			showNoticeFixture(a, "message")
			tt.Frame()
			r, _ := tt.Find("消息提醒卡片")
			x, y := r.X+r.W/2, r.Y+40
			tt.TouchDown(1, x, y)
			tt.TouchMove(1, x+100, y)
			switch action {
			case "cancel":
				tt.TouchCancel(1)
			case "second-finger":
				tt.TouchDown(2, x-50, y)
				tt.TouchUp(2, x-50, y)
			case "replacement":
				showNoticeFixture(a, "message")
			case "dialog":
				a.settingsOpen = true
				tt.Frame()
				a.settingsOpen = false
			case "drawer":
				a.drawerOpen = true
				tt.Frame()
				a.drawerOpen = false
			case "background":
				a.setWindowAway(true)
				a.setWindowAway(false)
			case "scope":
				a.roomName = "another-room"
				tt.Frame()
				showNoticeFixture(a, "message")
			}
			tt.Frame()
			tt.TouchUp(1, x+100, y)
			if a.alerts.notice == nil || a.readMessages[2] {
				t.Fatal("old/canceled gesture affected current notice")
			}
			// The next gesture must work, even when the platform reuses a finger ID.
			tt.TouchDown(1, x, y)
			tt.TouchUp(1, x-100, y)
			if a.alerts.notice != nil {
				t.Fatal("next gesture did not recover")
			}
		})
	}
}

func TestNoticeTouchDoesNotChangeOtherCardsOrMouse(t *testing.T) {
	for _, kind := range []string{"mention", "everyone", "reply", "message"} {
		t.Run(kind, func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			showNoticeFixture(a, kind)
			tt.Frame()
			label, close := "消息提醒卡片", "关闭提醒"
			if kind == "reply" {
				label, close = "回复提醒胶囊", "关闭回复提醒"
			}
			r, _ := tt.Find(label)
			x, y := r.X+r.W/2, r.Y+2 // padding, outside the action buttons
			if kind == "message" {
				tt.Press(x, y)
				tt.Move(x-90, y)
				tt.Release(x-90, y)
			} else {
				tt.TouchDown(1, x, y)
				tt.TouchUp(1, x-90, y)
			}
			if !tt.HasText(label) {
				t.Fatal("gesture applied to a different kind/device")
			}
			click(t, tt, close)
			tt.Frame()
			if tt.HasText(label) {
				t.Fatal("visible close button no longer works")
			}
		})
	}
}

func TestNoticeSwipeCompatibilityClickAndStaleAction(t *testing.T) {
	a := navigationFixture()
	defer a.shutdown()
	var context *ui.Context
	tt := ui.NewTesterWith(func(c *ui.Context) { context = c; a.view(c) }, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	showNoticeFixture(a, "message")
	tt.Frame()
	old := a.alerts.notice
	r, _ := tt.Find("查看消息")
	x, y := r.X+r.W/2, r.Y+r.H/2
	tt.UsePointer(ui.PointerTouch, .5)
	tt.TouchDown(1, x, y)
	tt.Press(x, y)
	tt.TouchUp(1, x-100, y)
	tt.Release(x-100, y)
	if a.alerts.notice != nil || a.readMessages[2] || a.toolJumpFocusID != 0 {
		t.Fatal("compatibility click opened swiped message")
	}
	showNoticeFixture(a, "message")
	current := a.alerts.notice
	tt.Frame()
	a.dismissMainNotice(context, old, true)
	if a.alerts.notice != current || a.readMessages[2] || a.toolJumpFocusID != 0 {
		t.Fatal("stale callback opened previous message")
	}
	// A stationary touch still activates the real action button.
	r, _ = tt.Find("查看消息")
	x, y = r.X+r.W/2, r.Y+r.H/2
	tt.TouchDown(1, x, y)
	tt.Press(x, y)
	tt.TouchUp(1, x, y)
	tt.Release(x, y)
	if a.alerts.notice != nil || !a.readMessages[2] {
		t.Fatal("tap no longer opens message")
	}
}

func TestNoticeMotionColorsAndReducedMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprint(reduced), func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			tt.Frame()
			showNoticeFixture(a, "message")
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			r, _ := tt.Find("消息提醒卡片")
			pixel := func() color.RGBA { return tt.Image().RGBAAt(int(r.X+3), int(r.Y+30)) }
			tt.Move(0, 0)
			tt.Advance(160 * time.Millisecond)
			base := pixel()
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Advance(60 * time.Millisecond)
			middle := pixel()
			capturePrivateRound(t, tt, fmt.Sprintf("notice-hover-middle-%t", reduced))
			tt.Advance(100 * time.Millisecond)
			end := pixel()
			if base == end || reduced && middle != end || !reduced && (middle == base || middle == end) {
				t.Fatalf("incorrect hover transition: %v %v %v", base, middle, end)
			}
			open, _ := tt.Find("查看消息")
			tt.Press(open.X+open.W/2, open.Y+open.H/2)
			tt.Advance(60 * time.Millisecond)
			pressedMiddle := pixel()
			tt.Advance(100 * time.Millisecond)
			pressed := pixel()
			if pressed == end || reduced && pressedMiddle != pressed || !reduced && (pressedMiddle == end || pressedMiddle == pressed) {
				t.Fatal("press transition missing", end, pressedMiddle, pressed)
			}
			tt.CancelPress()
			tt.Advance(160 * time.Millisecond)
			if pixel() != end {
				t.Fatal("canceled press did not restore hover")
			}
			// New content and tool placement take their final bounds immediately.
			for _, panel := range []string{"tasks", "help", "search", "inbox", "chat"} {
				a.panel = panel
				tt.Frame()
				r, _ = tt.Find("消息提醒卡片")
				if r.H <= 0 || panel == "chat" && r.Y != 72 || panel != "chat" && r.Y+r.H != 620 {
					t.Fatal("card layout animated away from main anchor", panel, r)
				}
			}
		})
	}
}

func TestNoticeEntranceAndPreferenceChange(t *testing.T) {
	a := navigationFixture()
	defer a.shutdown()
	tt := ui.NewTester(a.view, 760, 640)
	tt.Frame()
	showNoticeFixture(a, "message")
	tt.Frame()
	tt.Advance(60 * time.Millisecond)
	r, _ := tt.Find("消息提醒卡片")
	if r.Y <= 66 || r.Y >= 72 {
		t.Fatal("missing entrance motion", r)
	}
	capturePrivateRound(t, tt, "notice-enter-middle")
	tt.Advance(130 * time.Millisecond)
	r, _ = tt.Find("消息提醒卡片")
	if r.Y != 72 {
		t.Fatal("entrance did not settle at 180ms", r)
	}
	a.alerts.notice = nil
	tt.Frame()
	showNoticeFixture(a, "message")
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	r, _ = tt.Find("消息提醒卡片")
	if r.Y != 72 {
		t.Fatal("reduced motion did not finish entrance", r)
	}
	capturePrivateRound(t, tt, "notice-enter-reduced")
}

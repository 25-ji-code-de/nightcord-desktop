package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"strings"
	"testing"
	"time"
)

func dmToastFixture() *desktop {
	a := mainDMFixture()
	base := navigationFixture()
	a.panel = "chat"
	a.draft = ""
	a.dm.conversations[0].Unread = 1
	a.dm.conversations[1].Unread = 0
	a.messages = base.messages
	a.members = base.members
	a.knownMembers = base.knownMembers
	a.voiceState = base.voiceState
	a.dm.toast = &dmToast{ID: a.dm.conversations[0].ID, Name: "雪", Remaining: 6500 * time.Millisecond}
	return a
}
func TestDMToastMainLayoutCapture(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"normal", "long", "hover"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := dmToastFixture()
				defer a.shutdown()
				if state == "long" {
					a.dm.toast.Name = strings.Repeat("新しい作品", 12)
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				tt.Frame()
				tt.Move(float32(width-1), 0)
				if state == "hover" {
					r, _ := tt.Find("查看私信")
					tt.Move(r.X+r.W/2, r.Y+r.H/2)
					tt.Advance(200 * time.Millisecond)
				}
				r, ok := tt.Find("后台私信提醒")
				close, closeOK := tt.Find("关闭私信提醒")
				if !ok || !closeOK || math.Abs(float64(r.X+r.W/2-float32(width)/2)) > 1 || r.X < 15 || r.X+r.W > float32(width-15) || r.Y != 16 || close.W != 44 || close.H != 44 {
					t.Fatal("toast bounds", r, close)
				}
				if close.X+close.W > r.X+r.W || close.Y+close.H > r.Y+r.H {
					t.Fatal("long sender hid close button")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("dm-toast-%s-%d", state, width))
			})
		}
	}
}
func TestDMToastMainRestartsAfterHoverAndFocus(t *testing.T) {
	a := dmToastFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	tt.Move(0, 639)
	tt.Advance(5 * time.Second)
	r, _ := tt.Find("后台私信提醒")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(10 * time.Second)
	if a.dm.toast == nil {
		t.Fatal("hover failed to pause")
	}
	tt.Move(0, 639)
	tt.Frame()
	tt.Advance(6 * time.Second)
	if a.dm.toast == nil {
		t.Fatal("hover leave resumed old remainder instead of full main interval")
	}
	tt.Advance(600 * time.Millisecond)
	if a.dm.toast != nil {
		t.Fatal("toast failed to expire")
	}
	a.dm.toast = &dmToast{ID: a.dm.conversations[0].ID, Name: "雪", Remaining: 6500 * time.Millisecond}
	tt.Frame()
	click(t, tt, "消息输入框")
	for i := 0; i < 60 && !tt.Focused("关闭私信提醒"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("关闭私信提醒") {
		t.Fatal("close inaccessible")
	}
	tt.Advance(10 * time.Second)
	if a.dm.toast == nil {
		t.Fatal("keyboard focus failed to pause")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	tt.Advance(6 * time.Second)
	if a.dm.toast == nil {
		t.Fatal("focus leave did not restart interval")
	}
	tt.Advance(600 * time.Millisecond)
	if a.dm.toast != nil {
		t.Fatal("focus leave timer failed to expire")
	}
}
func TestDMToastMainCloseReturnsNavigationWithoutOpening(t *testing.T) {
	for _, width := range []int{360, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := dmToastFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			click(t, tt, "消息输入框")
			tt.Type("保留的草稿")
			before := a.draft
			selected := a.dm.selected
			for i := 0; i < 60 && !tt.Focused("关闭私信提醒"); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("关闭私信提醒") {
				t.Fatal("close inaccessible")
			}
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			tt.Frame()
			target := "私信"
			if width < 768 {
				target = "切换成员列表"
			}
			if a.dm.toast != nil || a.panel != "chat" || a.dm.selected != selected || a.draft != before || !tt.Focused(target) {
				t.Fatal("dismiss changed conversation/draft or lost focus", target, tt.Focused(target))
			}
		})
	}
}
func TestDMToastMainArrivalDoesNotStealAndReplacementSurvives(t *testing.T) {
	a := dmToastFixture()
	defer a.shutdown()
	a.dm.toast = nil
	tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	click(t, tt, "消息输入框")
	old := &dmToast{ID: a.dm.conversations[0].ID, Name: "旧昵称", Remaining: 6500 * time.Millisecond}
	a.dm.toast = old
	tt.Frame()
	if !tt.Focused("消息输入框") {
		t.Fatal("arrival stole input")
	}
	tt.Move(0, 639)
	tt.Advance(6 * time.Second)
	a.dm.toast = &dmToast{ID: a.dm.conversations[1].ID, Name: "奏", Remaining: 6500 * time.Millisecond}
	tt.Frame()
	tt.Advance(time.Second)
	if a.dm.toast == nil || a.dm.toast.Name != "奏" {
		t.Fatal("old countdown dismissed replacement")
	}
	a.closeAccountFeatures()
	tt.Frame()
	if tt.HasText("后台私信提醒") {
		t.Fatal("toast crossed logout")
	}
}

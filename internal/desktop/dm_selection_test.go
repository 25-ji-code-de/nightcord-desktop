package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestDMMainClickSelectionAndReply(t *testing.T) {
	for _, width := range []int{360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainDMFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse}})
			tt.Frame()
			click(t, tt, "一起完成今晚的计划。")
			tt.Frame()
			tt.Move(float32(width-1), 639)
			if a.dm.selectedMessage != 1 {
				t.Fatal("text tap did not select message", a.dm.selectedMessage)
			}
			r, ok := tt.Find("回复私信 1")
			if !ok || r.W != 44 && width <= 1024 || r.X < 0 || r.X+r.W > float32(width) {
				t.Fatal("reply button unreachable", r)
			}
			click(t, tt, "回复私信 1")
			tt.Frame()
			if a.dm.selectedMessage != 0 || a.dmDraft().ReplyTo != 1 || !tt.Focused("私信输入框") {
				t.Fatal("reply failed to reset selection and focus")
			}
		})
	}
}

func TestDMMainSelectionToggleOutsideEscapeAndMode(t *testing.T) {
	a := mainDMFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	tt.Advance(600 * time.Millisecond)
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	if a.dm.selectedMessage != 0 {
		t.Fatal("second click did not clear")
	}
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	click(t, tt, "私信输入框")
	tt.Frame()
	if a.dm.selectedMessage != 0 {
		t.Fatal("outside press did not clear")
	}
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.dm.selectedMessage != 0 || !tt.Focused("私信输入框") || a.dm.listOnly {
		t.Fatal("message Escape navigated instead of returning composer")
	}
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	a.dm.mode = "read-only"
	tt.Frame()
	if a.dm.selectedMessage != 0 {
		t.Fatal("read-only kept reply selection")
	}
}
func TestDMMainTouchTapCancelAndTextSelection(t *testing.T) {
	a := mainDMFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true, Pointer: ui.PointerCoarse}})
	tt.Frame()
	r, _ := tt.Find("一起完成今晚的计划。")
	x, y := r.X+10, r.Y+r.H/2
	tt.FingerDown(x, y)
	tt.FingerUp(x, y)
	tt.Frame()
	if a.dm.selectedMessage != 1 {
		t.Fatal("finger tap did not persist selection", a.dm.selectedMessage)
	}
	click(t, tt, "私信输入框")
	tt.FingerDown(x, y)
	tt.FingerCancel()
	tt.Frame()
	if a.dm.selectedMessage != 0 {
		t.Fatal("cancelled touch selected message")
	}
	tt.Press(x, y)
	tt.Move(x+90, y)
	tt.Release(x+90, y)
	tt.Frame()
	tt.Key(ui.Ctrl, ui.KeyC)
	if a.dm.selectedMessage != 0 || tt.Clipboard() == "" {
		t.Fatal("text selection was consumed as message tap", a.dm.selectedMessage, tt.Clipboard())
	}
}
func TestDMMainSelectionSurvivesArrivalButNotConversation(t *testing.T) {
	a := mainDMFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	click(t, tt, "一起完成今晚的计划。")
	tt.Frame()
	a.dm.messages = append(a.dm.messages, dmMessage{Seq: 3, SenderID: a.pass.profile.ID, Timestamp: 1795910520000, Kind: "text", Text: "后来的消息"})
	tt.Frame()
	if a.dm.selectedMessage != 1 {
		t.Fatal("arrival erased selection")
	}
	a.dm.selected = a.dm.conversations[1].ID
	tt.Frame()
	if a.dm.selectedMessage != 0 {
		t.Fatal("selection crossed conversation")
	}
}
func TestDMMainSelectionCapture(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"peer", "own", "grouped"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := mainDMFixture()
				defer a.shutdown()
				a.dm.messages = append(a.dm.messages, dmMessage{Seq: 3, SenderID: a.pass.profile.ID, Timestamp: 1795910520000, Kind: "text", Text: "下一句，继续今晚的计划。"})
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				text, seq := "一起完成今晚的计划。", 1
				if state == "own" {
					text, seq = "好，我已经准备好了。", 2
				}
				if state == "grouped" {
					text, seq = "下一句，继续今晚的计划。", 3
				}
				click(t, tt, text)
				tt.Frame()
				tt.Move(float32(width-1), 639)
				tt.Frame()
				if a.dm.selectedMessage != int64(seq) {
					t.Fatal("selection missing")
				}
				action, _ := tt.Find(fmt.Sprintf("回复私信 %d", seq))
				body, _ := tt.Find(text)
				if width <= 768 && (action.W != 44 || action.Y >= body.Y) {
					t.Fatal("compact reply geometry", action, body)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("dm-selected-%s-%d", state, width))
			})
		}
	}
}

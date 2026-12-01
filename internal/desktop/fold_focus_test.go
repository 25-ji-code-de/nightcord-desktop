package desktop

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRepeatedFoldRetainsActiveMessage(t *testing.T) {
	for _, interaction := range []string{"none", "selection", "reply"} {
		t.Run(interaction, func(t *testing.T) {
			a := newDesktop()
			defer a.shutdown()
			a.messages = nil
			for i := 0; i < 7; i++ {
				a.messages = append(a.messages, message{id: 1000 + i*1000, author: memberFor(serverUser{ID: fmt.Sprint("user-", i%4), Name: fmt.Sprint("作者", i%4)}), body: "一起完成今天的作品", date: "2026-12-01", when: "14:00:00"})
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			copied := ""
			switch interaction {
			case "selection":
				r, _ := tt.Find("消息正文 1000")
				x, y := r.X+2, r.Y+r.H/2
				tt.Press(x, y)
				tt.Move(x+85, y)
				tt.Release(x+85, y)
				tt.Key(ui.Cmd, ui.KeyC)
				copied = tt.Clipboard()
				if copied == "" {
					t.Fatal("no text selection")
				}
			case "reply":
				for i := 0; i < 80 && !tt.Focused("回复消息 1000"); i++ {
					tt.Key(0, ui.KeyTab)
				}
				if !tt.Focused("回复消息 1000") {
					t.Fatal("reply unreachable")
				}
			}
			a.messages = append(a.messages, message{id: 8000, author: memberFor(serverUser{ID: "user-3", Name: "作者3"}), body: "一起完成今天的作品", date: "2026-12-01", when: "14:00:01"})
			tt.Frame()
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			g := a.folds.groups[1000]
			if g == nil || !g.active {
				t.Fatal("cluster did not activate")
			}
			if interaction == "none" {
				if a.folds.open[g.key] {
					t.Fatal("unfocused group unexpectedly expanded")
				}
				capturePrivateRound(t, tt, "fold-preserve-none")
				click(t, tt, "8 条相似消息 · 4 人 · 展开")
				click(t, tt, "8 条相似消息 · 4 人 · 收起")
				if a.folds.open[g.key] {
					t.Fatal("explicit collapse failed")
				}
				return
			}
			if !a.folds.open[g.key] {
				t.Fatal("new cluster hid active message")
			}
			capturePrivateRound(t, tt, "fold-preserve-"+interaction)
			control, ok := tt.AccessByRole(ui.RoleButton, "8 条相似消息 · 4 人 · 收起")
			if !ok || !control.Expanded {
				t.Fatal("missing expanded state")
			}

			if interaction == "reply" {
				if !tt.Focused("回复消息 1000") {
					t.Fatal("reply focus lost")
				}
				tt.Key(0, ui.KeyEnter)
				if a.draft != "<$SEKAI:Reply::1000> " {
					t.Fatal("reply stopped working", a.draft)
				}
			} else {
				tt.SetClipboard("")
				tt.Key(ui.Cmd, ui.KeyC)
				if tt.Clipboard() != copied {
					t.Fatal("new cluster cleared selection", tt.Clipboard(), copied)
				}
			}
		})
	}
}

func TestManagedRepeatedFoldRetainsFocusAndResetsRoom(t *testing.T) {
	a := mainManagedFixture()
	defer a.shutdown()
	a.managedChat.messages = nil
	makeMessage := func(i int) managedMessage {
		return managedMessage{dmMessage: dmMessage{Seq: int64(i + 1), SenderID: fmt.Sprint("sekai:peer-", i%4), Timestamp: int64(1000 + i*1000), Kind: "text", Text: "继续完成今天的作品"}, Sender: roomProfile{ID: fmt.Sprint("sekai:peer-", i%4), DisplayName: fmt.Sprint("作者", i%4)}}
	}
	for i := 0; i < 7; i++ {
		a.managedChat.messages = append(a.managedChat.messages, makeMessage(i))
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for i := 0; i < 80 && !tt.Focused("回复用户房消息 1"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("回复用户房消息 1") {
		t.Fatal("managed reply unreachable")
	}
	a.managedChat.messages = append(a.managedChat.messages, makeMessage(7))
	tt.Frame()
	tt.Frame()
	g := a.folds.groups[1]
	if g == nil || !g.active || !a.folds.open[g.key] || !tt.Focused("回复用户房消息 1") {
		t.Fatal("managed focus hidden")
	}
	capturePrivateRound(t, tt, "fold-preserve-managed")
	a.managedChat.room.ID = "other-room"
	a.managedChat.messages = nil
	tt.Frame()
	if len(a.folds.open) != 0 || len(a.folds.visibleRows) != 0 {
		t.Fatal("fold focus state crossed room")
	}
}

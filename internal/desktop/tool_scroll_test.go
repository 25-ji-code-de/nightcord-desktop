package desktop

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestToolReadingPosition(t *testing.T) {
	for _, panel := range []string{"search", "inbox"} {
		t.Run(panel, func(t *testing.T) {
			a := toolPageFixture(55)
			defer a.closeAccountFeatures()
			a.panel = panel
			tt := ui.NewTester(a.view, 760, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			scrollDown := func() {
				tt.Scroll(700, 450, 0, 900)
				if a.toolResults.scroll.Y < 200 {
					t.Fatal("fixture did not scroll", a.toolResults.scroll.Y)
				}
			}
			assertTop := func() {
				t.Helper()
				tt.Frame()
				if a.toolResults.scroll.Y != 0 {
					t.Fatal("changed destination/filter retained old reading position", a.toolResults.scroll.Y)
				}
				if a.draft != "😀 待发送" {
					t.Fatal("tool reset changed chat draft")
				}
			}
			scrollDown()
			before := a.toolResults.scroll.Y
			a.messages = append(a.messages, message{id: 56, author: a.members[1], body: "@K **作品 056** 完成", date: "2026-11-18", mentions: []string{"k"}})
			tt.Frame()
			if a.toolResults.scroll.Y != before {
				t.Fatal("incoming message jumped reading position")
			}
			a.readMessages[55] = true
			tt.Frame()
			if a.toolResults.scroll.Y != before {
				t.Fatal("read refresh jumped reading position")
			}
			if panel == "search" {
				a.searchQuery = "作品"
			} else {
				a.unreadOnly = true
			}
			assertTop()
			scrollDown()
			a.roomName = "new-room"
			assertTop()
			scrollDown()
			a.members[0].id = "other-identity"
			assertTop()
			scrollDown()
			a.panel = "help"
			tt.Frame()
			a.panel = panel
			assertTop()
		})
	}
}

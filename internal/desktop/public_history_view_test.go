package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestPublicHistoryPreservesViewportAndEditing(t *testing.T) {
	for _, width := range []int{360, 1200} {
		for _, added := range []int{0, 100, 1200} {
			t.Run(fmt.Sprintf("%d/%d", width, added), func(t *testing.T) {
				a := readingFixture()
				defer a.shutdown()
				for i := range a.messages {
					a.messages[i].id += 10000
					a.messages[i].body = fmt.Sprintf("保留第 %d 行文字，正在阅读。", i+1)
					a.messages[i].mentions = nil
				}
				tt := ui.NewTester(a.view, width, 780)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				a.list.ScrollTo(30, ui.Start)
				tt.Frame()
				tt.Frame()
				tt.Advance(250 * time.Millisecond)
				before, ok := tt.Find("消息 10031")
				if !ok {
					t.Fatal("missing anchor")
				}
				click(t, tt, "消息输入框")
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(ui.Cmd, ui.KeyC)
				draft := tt.Clipboard()
				rows := []serverEvent{{Timestamp: 10001, Message: "duplicate"}}
				for i := 0; i < added; i++ {
					rows = append(rows, serverEvent{Timestamp: int64(10000 - added + i), Message: fmt.Sprintf("更早的历史 %d", i), User: serverUser{ID: "fixture", Name: "雪"}})
				}
				a.acceptPublicHistory(serverEvent{Direction: "before", Messages: rows, OldestTimestamp: 1})
				tt.Frame()
				tt.Frame()
				tt.Advance(60 * time.Millisecond)
				tt.Frame()
				tt.Frame()
				after, ok := tt.Find("消息 10031")
				if !ok || math.Abs(float64(after.Y-before.Y)) > .5 {
					t.Error("history moved viewport", before, after)
				}
				if !tt.Focused("消息输入框") || a.highlightID != 0 || a.toolJumpFocusID != 0 {
					t.Error("silent history took focus or highlighted", a.highlightID, a.toolJumpFocusID)
				}
				tt.SetClipboard("")
				tt.Key(ui.Cmd, ui.KeyC)
				if tt.Clipboard() != draft {
					t.Error("draft selection changed", tt.Clipboard(), draft)
				}
				if a.reading.unread != 0 {
					t.Error("history generated unread")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("history-preserve-%d-%d", width, added))
				tt.Type("替换草稿")
				if a.draft != "替换草稿" {
					t.Error("history interrupted editing", a.draft)
				}
			})
		}
	}
}

func TestPublicHistoryPreservesTextSelectionAndBottom(t *testing.T) {
	for _, bottom := range []bool{false, true} {
		t.Run(fmt.Sprint(bottom), func(t *testing.T) {
			a := readingFixture()
			defer a.shutdown()
			for i := range a.messages {
				a.messages[i].id += 10000
				a.messages[i].body = fmt.Sprintf("正在阅读第 %d 行文字。", i+1)
				a.messages[i].mentions = nil
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			if !bottom {
				a.list.ScrollTo(30, ui.Start)
			}
			tt.Frame()
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			id := 10031
			if bottom {
				id = 10100
			}
			row, _ := tt.Find(fmt.Sprintf("消息正文 %d", id))
			x, y := row.X+2, row.Y+row.H/2
			tt.Press(x, y)
			tt.Move(x+110, y)
			tt.Release(x+110, y)
			tt.Key(ui.Cmd, ui.KeyC)
			selected := tt.Clipboard()
			if selected == "" {
				t.Fatal("selection fixture empty")
			}
			original, _ := tt.Find(fmt.Sprintf("消息 %d", id))
			for page := 0; page < 12; page++ {
				rows := make([]serverEvent, 100)
				for i := range rows {
					rows[i] = serverEvent{Timestamp: int64(10000 - (page+1)*100 + i), Message: fmt.Sprintf("历史 %d/%d", page, i), User: serverUser{ID: "fixture", Name: "雪"}}
				}
				a.acceptPublicHistory(serverEvent{Direction: "before", Messages: rows, OldestTimestamp: 1})
			}
			tt.Frame()
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
			tt.Frame()
			tt.Frame()
			final, ok := tt.Find(fmt.Sprintf("消息 %d", id))
			if !ok || math.Abs(float64(final.Y-original.Y)) > .5 {
				t.Error("batched history moved selected text", original, final)
			}
			tt.SetClipboard("")
			tt.Key(ui.Cmd, ui.KeyC)
			if tt.Clipboard() != selected || a.highlightID != 0 {
				t.Error("history selection/highlight", selected, tt.Clipboard(), a.highlightID)
			}
			if bottom && !a.list.AtEnd() {
				t.Error("history lost bottom following")
			}
		})
	}
}

func TestPublicHistoryKeepsWheelAndExplicitJump(t *testing.T) {
	for _, jump := range []bool{false, true} {
		t.Run(fmt.Sprint(jump), func(t *testing.T) {
			a := readingFixture()
			defer a.shutdown()
			for i := range a.messages {
				a.messages[i].id += 10000
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			a.list.ScrollTo(30, ui.Start)
			tt.Frame()
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			beforeBody, _ := tt.Find("消息正文 10031")
			if jump {
				a.resumeReading(readingBookmark{ID: 10051, Offset: 12})
			}
			rows := make([]serverEvent, 100)
			for i := range rows {
				rows[i] = serverEvent{Timestamp: int64(9900 + i), Message: fmt.Sprintf("历史 %d", i), User: serverUser{ID: "fixture", Name: "雪"}}
			}
			a.acceptPublicHistory(serverEvent{Direction: "before", Messages: rows, OldestTimestamp: 1})
			if !jump {
				tt.Scroll(1100, 400, 0, 30)
			}
			tt.Frame()
			tt.Frame()
			tt.Advance(60 * time.Millisecond)
			tt.Frame()
			tt.Frame()
			if jump {
				target, _ := tt.Find("消息 10051")
				log, _ := tt.Find("消息列表")
				if !tt.Focused("消息 10051") || a.highlightID != 10051 || math.Abs(float64(target.Y-log.Y-12)) > .5 {
					t.Fatal("history replaced explicit navigation", target, log, a.highlightID)
				}
			} else {
				// Find reports clipped bounds. The row's header moves partly
				// behind the toolbar, so compare its still-visible body.
				body, _ := tt.Find("消息正文 10031")
				if math.Abs(float64(beforeBody.Y-body.Y-30)) > .5 {
					t.Fatal("history overrode user wheel", beforeBody, body)
				}
			}
		})
	}
}

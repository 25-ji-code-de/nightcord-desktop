package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Keep these messages in sync with scripts/capture-chat.mjs. Mixed scripts,
// multi-line text and mentions expose baseline and cumulative row-height drift.
func chatVisualFixture() *desktop {
	a := newDesktop()
	a.messages = nil
	for i, body := range []string{"今晚也一起完成新的作品。", "第一行文字\n第二行：夜の作業を続けよう。", "@K 收到，稍后回复你。", "**加粗** 与普通文字，检查基线。"} {
		m := message{id: i + 1, author: a.members[i%3], body: body, when: fmt.Sprintf("20:0%d", i), date: "2026-11-18"}
		if i == 2 {
			m.mentions = []string{"k"}
		}
		a.messages = append(a.messages, m)
	}
	return a
}

func TestChatMessageLayoutAndActions(t *testing.T) {
	for _, width := range []int{360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 540)
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			bounds := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("missing %s: %+v", label, r)
				}
				return r
			}
			metrics := map[string]ui.Rect{}
			for i := 1; i <= 4; i++ {
				for _, prefix := range []string{"消息 ", "消息头 ", "消息作者 ", "消息正文 "} {
					label := fmt.Sprint(prefix, i)
					metrics[label] = bounds(label)
				}
				row, header, body := metrics[fmt.Sprint("消息 ", i)], metrics[fmt.Sprint("消息头 ", i)], metrics[fmt.Sprint("消息正文 ", i)]
				if body.Y < header.Y+header.H || body.Y+body.H > row.Y+row.H || body.X+body.W > float32(width) {
					t.Fatalf("message overlaps or overflows: row=%+v header=%+v body=%+v", row, header, body)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("chat-%d", width))
			if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
				data, err := json.MarshalIndent(metrics, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("chat-%d.json", width)), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
			row := bounds("消息 3")
			x, y := int(row.X+row.W-60), int(row.Y+row.H-6)
			before := tt.Image().At(x, y)
			tt.Move(float32(x), float32(y))
			tt.Advance(250 * time.Millisecond)
			if tt.Image().At(x, y) == before {
				t.Fatal("mention hover has no visible feedback")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("chat-hover-%d", width))
			click(t, tt, "回复消息 3")
			if a.draft != "<$SEKAI:Reply::3> " || !tt.Focused("消息输入框") || len(a.messages) != 4 {
				t.Fatalf("hover reply did not focus composer or sent prematurely: %q", a.draft)
			}
			tt.Type("😀 保留正文")
			click(t, tt, "消息作者 2")
			if !a.profileOpen || a.profile.id != a.messages[1].author.id {
				t.Fatal("author did not open the matching profile")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Advance(250 * time.Millisecond)
			// Return to the row with the keyboard, without the pointer revealing it.
			tt.Move(0, 0)
			for n := 0; n < 100 && !tt.Focused("回复消息 2"); n++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("回复消息 2") {
				t.Fatal("reply is unreachable with Tab")
			}
			tt.Advance(200 * time.Millisecond)
			capturePrivateRound(t, tt, fmt.Sprintf("chat-keyboard-%d", width))
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if !strings.Contains(a.draft, "<$SEKAI:Reply::2> ") || !strings.Contains(a.draft, "😀 保留正文") || !tt.Focused("消息输入框") || len(a.messages) != 4 {
				t.Fatalf("keyboard reply lost draft/focus or sent: %q", a.draft)
			}
			// Long names must leave the body inside the viewport.
			a.messages[0].author.name = strings.Repeat("很长的显示名称", 20)
			tt.Frame()
			name, body := bounds("消息作者 1"), bounds("消息正文 1")
			if name.X+name.W > float32(width) || body.Y < name.Y+name.H {
				t.Fatal("long author overlaps message or escapes viewport", name, body)
			}
		})
	}
}

func TestChatMessageHighlightExpiresAndRestarts(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, 760, 540)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			a.jumpTo(3)
			tt.Frame()
			tt.Advance(1500 * time.Millisecond)
			if a.highlightID != 3 {
				t.Fatal("highlight ended too early")
			}
			a.jumpTo(3)
			tt.Frame()
			tt.Advance(time.Second)
			if a.highlightID != 3 {
				t.Fatal("repeat jump did not restart highlight")
			}
			tt.Advance(1100 * time.Millisecond)
			if a.highlightID != 0 || !a.highlightStarted.IsZero() {
				t.Fatal("highlight stayed after two seconds")
			}
			tt.Advance(150 * time.Millisecond)
			// Restore the mention tint after the temporary location highlight.
			row, _ := tt.Find("消息 3")
			x, y := int(row.X+row.W-60), int(row.Y+row.H-6)
			base := tt.Image().At(x, y)
			a.jumpTo(3)
			tt.Frame()
			tt.Advance(150 * time.Millisecond)
			if tt.Image().At(x, y) == base {
				t.Fatal("location highlight not visible")
			}
			tt.Advance(2100 * time.Millisecond)
			tt.Advance(150 * time.Millisecond)
			if tt.Image().At(x, y) != base {
				t.Fatal("mention tint not restored")
			}
		})
	}
}

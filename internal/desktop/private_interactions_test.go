package desktop

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func capturePrivateRound(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		saveReferenceImage(t, dir, name, tt.Image())
	}
}

func TestPrivateTypingCompletion(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		for _, width := range []int{760, 1200} {
			t.Run(fmt.Sprintf("%s-%d", source, width), func(t *testing.T) {
				a := privateFixture(source)
				defer a.closeAccountFeatures()
				d, label := a.dmDraft(), "私信输入框"
				if source == "room-chat" {
					d, label = a.managedDraft(), "用户房消息输入"
				}
				d.ReplyTo, d.ReplyLabel = 1, "雪：一起听吧"
				height := 780
				if width == 760 {
					height = 540
				}
				tt := ui.NewTester(a.view, width, height)
				click(t, tt, label)
				tt.Type("给你 😀 :smil")
				tt.Frame()
				if !tt.HasText("会话自动补全") {
					t.Fatal("typing did not open completion")
				}
				options := a.pickerOptions("emoji", "smil", "")
				tt.Key(0, ui.KeyDown)
				capturePrivateRound(t, tt, fmt.Sprintf("completion-%s-%d", source, width))
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if d.Text != "给你 😀 "+options[1].insertion || d.ClientID != "" || d.ReplyTo != 1 || !tt.Focused(label) {
					t.Fatalf("selection sent, lost reply/focus or broke Unicode range: %+v", d)
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type("[knd_nihao] 尾巴")
				caret := len([]rune("[knd_nihao"))
				d.caret = &caret
				tt.Frame()
				tt.Key(0, ui.KeyTab)
				tt.Frame()
				if d.Text != "[knd_你好]  尾巴" || !tt.Focused(label) {
					t.Fatal("sticker range or Tab", d.Text)
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(":smile")
				tt.Frame()
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if tt.HasText("会话自动补全") || a.panel != source || d.Text != ":smile" {
					t.Fatal("Escape reopened completion or left conversation")
				}
				tt.Type("y")
				tt.Frame()
				if !tt.HasText("会话自动补全") {
					t.Fatal("changed query did not reopen")
				}
				click(t, tt, "补全 :smiley:")
				tt.Frame()
				if d.Text != ":smiley: " || !tt.Focused(label) {
					t.Fatal("mouse selection/focus", d.Text)
				}
				if a.draft != "公共房草稿" {
					t.Fatal("private completion changed public draft")
				}
				// An old popup callback cannot write through a changed identity.
				tt.Type("::smile")
				tt.Frame()
				before := d.Text
				a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
				if a.choosePrivateCompletion(d, options[0], nil) || d.Text != before {
					t.Fatal("completion crossed accounts")
				}
			})
		}
	}
}

func TestShortcodeCompletionBoundaries(t *testing.T) {
	for _, text := range []string{"12:30", "https://host", "https:host", "完成 :smile:", "foo:smile", "a@b", "[knd_你好]"} {
		got := completionAt(text, len([]rune(text)), len([]rune(text)))
		if got.kind != "" {
			t.Errorf("unexpected completion for %q: %+v", text, got)
		}
	}
	for _, text := range []string{":smile", "::smile", "::", "中文 :+1", "(:heart"} {
		got := completionAt(text, len([]rune(text)), len([]rune(text)))
		if got.kind != "emoji" {
			t.Errorf("missing completion for %q", text)
		}
	}
}

func TestPrivateGroupingBoundaries(t *testing.T) {
	base := time.Date(2026, 11, 27, 23, 58, 0, 0, time.Local).UnixMilli()
	prev := dmMessage{SenderID: "one", Timestamp: base}
	for _, tc := range []struct {
		name, sender string
		delta, reply int64
		day, grouped bool
	}{
		{"same", "one", 60000, 0, false, true},
		{"reply", "one", 60000, 1, false, false},
		{"sender", "two", 60000, 0, false, false},
		{"midnight", "one", 120000, 0, true, false},
		{"backwards", "one", -1, 0, false, false},
	} {
		day, group := privateMessageGroup(dmMessage{SenderID: tc.sender, Timestamp: base + tc.delta, ReplyTo: tc.reply}, &prev)
		if day != tc.day || group != tc.grouped {
			t.Fatal(tc.name, day, group)
		}
	}
	prev.Timestamp = time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local).UnixMilli()
	if _, group := privateMessageGroup(dmMessage{SenderID: "one", Timestamp: prev.Timestamp + 300000}, &prev); group {
		t.Fatal("five minute boundary")
	}
}

func TestPrivateHistoryAnchorAndGroups(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		a := privateFixture(source)
		defer a.closeAccountFeatures()
		base := time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local).UnixMilli()
		messages := make([]dmMessage, 100)
		for i := range messages {
			messages[i] = dmMessage{Seq: int64(i + 11), SenderID: "sekai:peer", Timestamp: base + int64(i)*1000, Text: strings.Repeat("深夜作业 ", 3), Kind: "text"}
		}
		assign := func(ms []dmMessage) {
			a.dm.messages = ms
			a.managedChat.messages = nil
			for _, m := range ms {
				a.managedChat.messages = append(a.managedChat.messages, managedMessage{dmMessage: m, Sender: roomProfile{ID: m.SenderID, DisplayName: "雪"}})
			}
		}
		assign(messages)
		list, row := &a.dm.list, "私信"
		if source == "room-chat" {
			list, row = &a.managedChat.list, "用户房消息"
		}
		tt := ui.NewTester(a.view, 760, 540)
		list.ScrollTo(45, ui.Start)
		tt.Frame()
		if list.AtEnd() || !tt.HasText("回到最新消息") {
			t.Fatal("history should not follow tail")
		}
		before, ok := tt.Find(fmt.Sprintf("%s 56", row))
		if !ok {
			t.Fatal("anchor row not visible")
		}
		older := make([]dmMessage, 10)
		for i := range older {
			older[i] = dmMessage{Seq: int64(i + 1), SenderID: "sekai:peer", Timestamp: base - int64(10-i)*1000, Text: "更早的消息", Kind: "text"}
		}
		assign(append(older, messages...))
		tt.Frame()
		after, ok := tt.Find(fmt.Sprintf("%s 56", row))
		if !ok || math.Abs(float64(after.Y-before.Y)) > 1 {
			t.Fatal("prepend lost anchor", before, after)
		}
		if tt.HasText("消息发送者 56") != (source == "room-chat") {
			t.Fatal("only DM groups consecutive senders; rooms repeat each sender")
		}
		click(t, tt, "复制"+row+" 56")
		if tt.Clipboard() != messages[45].Text {
			t.Fatal("group lost message action")
		}
		capturePrivateRound(t, tt, "groups-"+source)
		click(t, tt, "回到最新消息")
		tt.Advance(250 * time.Millisecond)
		if !list.AtEnd() {
			t.Fatal("return to latest")
		}
	}
}

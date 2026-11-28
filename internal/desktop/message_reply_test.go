package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
)

func TestReplyChipInlineWrappingKeyboardAndHistory(t *testing.T) {
	a := newDesktop()
	a.messages = []message{{id: 1, author: member{name: "雪"}, body: "**短消息**"}}
	body := "<$SEKAI:Reply::1> 后面的正文"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Padding(12).Children(func() { ui.Column(c).Label("测试正文").Children(func() { a.messageBody(c, body) }) })
	}, 320, 180)
	for range 3 {
		tt.Frame()
	}
	chip, ok := tt.Find("查看回复 1")
	if !ok {
		t.Fatal("missing chip")
	}
	text, _ := tt.Find("测试正文")
	if text.H > chip.H+10 {
		t.Fatal("reply split onto separate row", chip, text)
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("查看回复 1") {
		t.Fatal("unreachable quote")
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.highlightID != 1 {
		t.Fatal("Space did not jump")
	}
	a.highlightID = 0
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.highlightID != 1 {
		t.Fatal("Enter did not jump")
	}
	a.messages[0].body = strings.Repeat("长原文😀", 35)
	tt.Frame()
	tt.Frame()
	chip, _ = tt.Find("查看回复 1")
	text, _ = tt.Find("测试正文")
	if chip.X+chip.W > 309 || text.H < chip.H+15 {
		t.Fatal("long chip overflow or failed wrap", chip, text)
	}
	tt.SetSize(760, 180)
	tt.Frame()
	tt.Frame()
	chip, _ = tt.Find("查看回复 1")
	text, _ = tt.Find("测试正文")
	if text.H > chip.H+10 {
		t.Fatal("resize failed to restore inline flow", chip, text)
	}
	body = "<$SEKAI:Reply::99> 不在记录中的引用"
	tt.Frame()
	tt.Frame()
	a.highlightID = 0
	click(t, tt, "查看回复 99")
	if a.highlightID != 0 {
		t.Fatal("missing public reply changed reading position")
	}
	a.messages = append(a.messages, message{id: 99, author: member{name: "后来载入"}, body: "记录"})
	tt.Frame()
	if !tt.HasText("后来载入: 记录") {
		t.Fatal("history preview did not update")
	}
	click(t, tt, "查看回复 99")
	if a.highlightID != 99 {
		t.Fatal("loaded public reply not navigable")
	}
	body = "[re:1|旧版提供的预览] 后面的正文"
	tt.Frame()
	if !tt.HasText("旧版提供的预览") {
		t.Fatal("legacy preview was replaced")
	}
	body = "<$SEKAI:Reply::1> 后面的正文"
	a.messages[0].body = "**短消息**"
	tt.Frame()
	tt.Frame()
	chip, _ = tt.Find("查看回复 1")
	tt.ClickAt(chip.X+chip.W+15, chip.Y+12)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if copied := tt.Clipboard(); !strings.Contains(copied, "后面的正文") || strings.Contains(copied, "短消息") || strings.ContainsRune(copied, '\ufffc') {
		t.Fatal("reply selection leaked non-selectable preview", copied)
	}

}

func TestMainManagedReplyUsesRoomPreviewAndInlineBody(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	m := a.managedChat.messages[0]
	m.Seq = 2
	m.ReplyTo = 1
	m.Text = "回复正文"
	a.managedChat.messages = append(a.managedChat.messages, m)
	tt := ui.NewTester(a.view, 760, 640)
	for range 3 {
		tt.Frame()
	}
	chip, ok := tt.Find("引用消息 1")
	if !ok {
		t.Fatal("no managed quote")
	}
	body, _ := tt.Find("用户房消息正文 2")
	if body.H > chip.H+10 {
		t.Fatal("managed quote did not flow inline", chip, body)
	}
	click(t, tt, "引用消息 1")
	if a.managedChat.jump.highlight != 1 || a.highlightID != 0 {
		t.Fatal("quote crossed scopes")
	}
	a.managedChat.messages[0].Kind = "sticker"
	if got, _ := a.managedReplyPreview(1); got != "雪" {
		t.Fatal("sticker payload leaked into preview", got)
	}
}

func TestReplyChipScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
			t.Run(fmt.Sprintf("%s/%d", palette, width), func(t *testing.T) {
				a := newDesktop()
				a.messages = nil
				a.paletteName = palette
				a.classicMembers = true
				a.applyAppearance()
				inputs := []string{"**短消息**。", "<$SEKAI:Reply::1> 接着写正文。", "格式 <$SEKAI:Format:color=A78BFA:消息> 与中文长内容，检查预览超出五十个字符时是否正确截断并在窄窗内显示省略号。继续写一小段用于核查。", "<$SEKAI:Reply::3> 长引用后继续正文。", "[re:1|旧版提供的预览] 兼容已有消息。", "<$SEKAI:Reply::999> 尚未载入的引用。"}
				for i, input := range inputs {
					a.messages = append(a.messages, message{id: i + 1, author: a.members[0], body: input, when: fmt.Sprintf("15:%02d:00", 30+i), date: "2026-11-28"})
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				for range 4 {
					tt.Frame()
				}
				tt.Advance(250 * time.Millisecond)
				capturePrivateRound(t, tt, fmt.Sprintf("replies-%s-%d", palette, width))
			})
		}
	}
}

func TestRichMessageIdleWithOffscreenRows(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Scroll(c).Fill().Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for i := range 80 {
					a.messageBody(c.Key(i), "**混排内容** <$SEKAI:Reply::1> 正文")
				}
			})
		})
	}, 320, 180, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	for range 5 {
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("off-screen rich text keeps scheduling frames")
	}
	tt.SetSize(760, 180)
	for range 5 {
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("rich text did not settle after resize")
	}
}

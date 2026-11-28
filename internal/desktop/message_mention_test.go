package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestMentionMainActionTypesAndKnownProfiles(t *testing.T) {
	a := newDesktop()
	a.knownMembers = []member{memberFor(serverUser{ID: "cached", Name: "已离线的新昵称", Username: "known", Authenticated: true})}
	body := "<$SEKAI:Mention:type=all:everyone> <$SEKAI:Mention:type=role;display=角色:role-one> <$SEKAI:Mention:type=ai;display=未知:unknown> <$SEKAI:Mention:type=ai;display=Nako:ai:nako> <$SEKAI:Mention:type=ai;display=Nako:nako> <$SEKAI:Mention:type=user;display=旧昵称:cached>"
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Children(func() { a.messageBody(c, body) })
	}, 760, 320, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	for _, id := range []string{"everyone", "role-one", "unknown", "ai:nako"} {
		if _, ok := tt.AccessByRole(ui.RoleButton, "提及 "+id); ok {
			t.Fatal("non-actionable mention has button role", id)
		}
		click(t, tt, "提及 "+id)
		if a.profileOpen || a.draft != "" {
			t.Fatal("non-actionable mention altered UI", id)
		}
	}
	a.draft = "前文旧后文"
	a.completionStart, a.completionEnd = 2, 3
	click(t, tt, "提及 nako")
	if a.draft != "前文<$SEKAI:Mention:type=ai;display=Nako:nako> 后文" {
		t.Fatal("AI mention did not replace selected text", a.draft)
	}
	click(t, tt, "提及 cached")
	if !a.profileOpen || a.profile.name != "已离线的新昵称" || !a.profile.profile.Authenticated {
		t.Fatal("known identity profile lost", a.profile)
	}
	a.profileOpen = false
	tt.Key(0, ui.KeyTab)
	for n := 0; n < 12 && !tt.Focused("提及 nako"); n++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("提及 nako") {
		t.Fatal("AI mention cannot be reached by keyboard")
	}
	a.draft = ""
	a.completionStart, a.completionEnd = 0, 0
	tt.Key(0, ui.KeySpace)
	if a.draft != "<$SEKAI:Mention:type=ai;display=Nako:nako> " {
		t.Fatal("Space failed to insert AI")
	}
	tt.Key(0, ui.KeyTab)
	if !tt.Focused("提及 cached") {
		t.Fatal("Tab did not skip inert chips")
	}
	tt.Key(0, ui.KeyEnter)
	if !a.profileOpen {
		t.Fatal("Enter failed to open user")
	}
	a.profileOpen = false
	a.draft = strings.Repeat("a", 250)
	a.completionStart, a.completionEnd = 250, 250
	click(t, tt, "提及 nako")
	if len(a.draft) != 250 || a.connectionError == "" {
		t.Fatal("AI insertion exceeded draft budget")
	}
}
func TestMentionFallbackCopyAndRoomScope(t *testing.T) {
	if got := mentionDisplay(sekaiPart{kind: "mention", desc: map[string]string{}}); got != "@user" {
		t.Fatal(got)
	}
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	body := "前文 <$SEKAI:Mention:type=user;display=雪:sekai:peer> 后文"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Padding(12).Children(func() { a.managedMessageBody(c, dmMessage{Seq: 2, Text: body}) })
	}, 360, 160)
	r, _ := tt.Find("提及 sekai:peer")
	tt.ClickAt(r.X+r.W+15, r.Y+10)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); !strings.Contains(got, "@雪") || strings.ContainsRune(got, '\ufffc') || strings.Contains(got, "SEKAI") {
		t.Fatal("inline mention copy changed visible text", got)
	}
	click(t, tt, "提及 sekai:peer")
	if a.profile.id != "sekai:peer" || !a.profileOpen {
		t.Fatal("managed member did not open")
	}
	a.profileOpen = false
	scope := &messageRenderScope{auth: a.pass, room: a.managedChat.room.ID}
	a.managedChat.room.ID = "different"
	ui.NewTester(func(c *ui.Context) {
		a.messageMention(c, sekaiPart{kind: "mention", text: "sekai:peer", desc: map[string]string{"type": "user"}}, scope)
	}, 320, 100)
	if a.profileOpen {
		t.Fatal("stale private mention crossed room")
	}
}
func TestMentionChipScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
			t.Run(fmt.Sprintf("%s/%d", palette, width), func(t *testing.T) {
				a := newDesktop()
				a.messages = nil
				a.paletteName = palette
				a.classicMembers = true
				a.applyAppearance()
				inputs := []string{"请 <$SEKAI:Mention:type=user;display=雪:yuki> 看看这段。", "<$SEKAI:Mention:type=ai;display=Nako:nako> 帮忙整理计划。", "<$SEKAI:Mention:type=all:everyone> 一起完成新的作品。", "<$SEKAI:Mention:type=role;display=作曲:composer> 和 <$SEKAI:Mention:type=ai;display=未登记:unknown>。", "<$SEKAI:Mention:type=user;display=这是很长的显示名称用于检查窄窗标签是否保持单行和完整复制:long-name> 后续文字。"}
				for i, body := range inputs {
					ids, all := a.messageMentions(body)
					a.messages = append(a.messages, message{id: i + 1, author: a.members[0], body: body, mentions: ids, everyone: all, when: fmt.Sprintf("15:%02d:00", 30+i), date: "2026-11-28"})
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				for range 3 {
					tt.Frame()
				}
				tt.Advance(200 * time.Millisecond)
				capturePrivateRound(t, tt, fmt.Sprintf("mention-chip-%s-%d", palette, width))
				r, _ := tt.Find("提及 yuki")
				tt.Move(r.X+5, r.Y+5)
				tt.Advance(200 * time.Millisecond)
				capturePrivateRound(t, tt, fmt.Sprintf("mention-chip-hover-%s-%d", palette, width))
			})
		}
	}
}

package desktop

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func roleplayFixture() *desktop {
	a := newDesktop()
	a.roomName = roleplayRoom
	a.messages = nil
	for i := range a.members {
		a.members[i].profile = serverUser{ID: a.members[i].id, Name: a.members[i].name}
	}
	return a
}
func TestRoleplayValidationStorageAndAliases(t *testing.T) {
	a := roleplayFixture()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	for _, bad := range []string{"", "K", "k", "雪", "Nako", "ASAGI", "系统", "a[b", "a]b", "a\nb", strings.Repeat("字", 17)} {
		if _, err := validateRole(bad, a.roleplay.roles()); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	a.roleplay.name = "  自定义 🎵  "
	a.addRole()
	if a.roleplay.Active != "自定义 🎵" {
		t.Fatal("add did not select")
	}
	b := roleplayFixture()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.roleplay.Custom, b.roleplay.Custom) || b.roleplay.Active != a.roleplay.Active {
		t.Fatal("role persistence")
	}
	b.removeRole("K")
	if len(b.roleplay.roles()) != 5 {
		t.Fatal("deleted default")
	}
	b.removeRole(b.roleplay.Active)
	if b.roleplay.Active != "" || len(b.roleplay.Custom) != 0 {
		t.Fatal("active deletion")
	}
	b.roleplay.restore(roleplaySettings{Custom: []string{"valid", "K", "Nako", "bad\nname", "VALID"}, Active: "Yuki"})
	if !slices.Equal(b.roleplay.Custom, []string{"valid"}) || b.roleplay.Active != "雪" {
		t.Fatal("untrusted data/legacy alias")
	}
	b.roleplay.restore(roleplaySettings{Custom: []string{"Yuki"}, Active: "Yuki"})
	if b.roleplay.Active != "Yuki" {
		t.Fatal("custom alias overwritten")
	}
	for i := len(b.roleplay.Custom); i < 16; i++ {
		b.roleplay.name = fmt.Sprint("角色", i)
		b.addRole()
	}
	b.roleplay.name = "第十七个"
	b.addRole()
	if len(b.roleplay.Custom) != 16 || b.roleplay.error == "" {
		t.Fatal("custom limit")
	}
}
func TestRoleplayWireLimitsAndRoomIsolation(t *testing.T) {
	a := roleplayFixture()
	a.selectRole("えななん")
	prefix := "[角色:えななん]"
	text := strings.Repeat("x", 256-utf16Length(prefix))
	if !a.send(text) || a.messages[0].role != "えななん" || a.messages[0].body != text {
		t.Fatal("boundary send")
	}
	a.draft = text + "x"
	if a.send(a.draft) || a.draft != text+"x" || !strings.Contains(a.connectionError, "角色前缀") {
		t.Fatal("oversize lost draft")
	}
	if !a.send("/nako 你好") || a.messages[len(a.messages)-1].role != "" {
		t.Fatal("AI trigger encoded")
	}
	a.roomName = "nightcord-default"
	if a.roleplayEncode("hello") != "hello" {
		t.Fatal("public room leak")
	}
	a.roomName = roleplayRoom
	a.panel = "room-chat"
	if a.roleplayEncode("hello") != "hello" {
		t.Fatal("managed leak")
	}
	for _, text := range []string{"[角色:Nako]x", "[角色:系统]x", "[角色: K]x", "[角色:K]", "[角色:a[b]x", " [角色:K]x"} {
		if _, _, ok := decodeRoleplay(roleplayRoom, text); ok {
			t.Fatal("decoded malformed", text)
		}
	}
	if _, _, ok := decodeRoleplay("nightcord-default", "[角色:K]hi"); ok {
		t.Fatal("decoded wrong room")
	}
}
func TestRoleplayReceiveSenderAndHistory(t *testing.T) {
	a := roleplayFixture()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	user := serverUser{ID: "sekai:peer", Name: "真实发送者", Authenticated: true}
	stamp := time.Date(2026, 11, 29, 2, 0, 0, 0, time.Local).UnixMilli()
	a.receive(serverEvent{User: user, Message: "[角色:K]第一行\n第二行", Timestamp: stamp})
	m := a.messages[0]
	if m.author.name != "K" || m.author.id != "" || m.author.profile.Authenticated || m.sender == nil || *m.sender != user || m.body != "第一行\n第二行" {
		t.Fatal("forged identity", m)
	}
	if len(a.messageAlertReasons(m)) != 0 {
		t.Fatal("forwarded messages must not produce attention alerts")
	}
	a.receive(serverEvent{User: user, Message: "[Nako][角色:K]hi", Timestamp: stamp + 1})
	if a.messages[1].role != "" || a.messages[1].author.id != "ai:nako" || a.messages[1].body != "[角色:K]hi" {
		t.Fatal("AI precedence")
	}
	a.persist()
	b := roleplayFixture()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if b.messages[0].role != "K" || b.messages[0].sender == nil || b.messages[0].sender.ID != user.ID {
		t.Fatal("lost sender on reload")
	}
	tt := ui.NewTester(b.view, 760, 640)
	tt.Frame()
	click(t, tt, "转发者资料 "+fmt.Sprint(stamp))
	if b.profile.id != user.ID || !b.profileOpen {
		t.Fatal("badge opened character account")
	}
	a.members[0] = memberFor(user)
	if len(a.messageAlertReasons(m)) != 0 {
		t.Fatal("notified own forwarded message")
	}
}
func TestRoleplayPickerKeyboardBoundsAndDraft(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := roleplayFixture()
			defer a.closeAccountFeatures()
			a.draft = "保留输入"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("roleplay-self-%dx%d", size[0], size[1]))
			click(t, tt, "发言身份：本人，切换角色")
			tt.Frame()
			if !tt.Focused("使用角色 本人") {
				t.Fatal("selected role not focused")
			}
			b, ok := tt.Find("角色选择面板")
			if !ok || b.X < 0 || b.Y < 0 || b.X+b.W > float32(size[0])+1 || b.Y+b.H > float32(size[1])+1 {
				t.Fatal("picker bounds", b)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("roleplay-picker-%dx%d", size[0], size[1]))
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			if !tt.Focused("使用角色 K") {
				t.Fatal("arrow focus")
			}
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.roleplay.Active != "K" || a.roleplay.open || !tt.Focused("发言身份：K，切换角色") || a.draft != "保留输入" {
				t.Fatal("select/focus/draft")
			}
			click(t, tt, "发言身份：K，切换角色")
			tt.Frame()
			// Keyboard End reaches the last built-in role even when the popup scrolls.
			tt.Key(0, ui.KeyEnd)
			tt.Frame()
			if !tt.Focused("使用角色 Amia") {
				t.Fatal("End")
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			click(t, tt, "添加角色")
			tt.Frame()
			if !tt.Focused("角色名称") {
				t.Fatal("add focus")
			}
			tt.Type("Nako")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.roleplay.error == "" || !a.roleplay.adding {
				t.Fatal("reserved feedback")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("roleplay-invalid-%dx%d", size[0], size[1]))
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if !a.roleplay.open || a.roleplay.adding || !tt.Focused("添加角色") {
				t.Fatal("Escape should close form only")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.roleplay.open || !tt.Focused("发言身份：K，切换角色") {
				t.Fatal("Escape picker")
			}
			click(t, tt, "发言身份：K，切换角色")
			a.panel = "help"
			tt.Frame()
			a.panel = "chat"
			tt.Frame()
			if a.roleplay.open {
				t.Fatal("picker reopened after navigation")
			}
			a.roomName = "nightcord-default"
			tt.Frame()
			if tt.HasText("语C发言身份") {
				t.Fatal("selector leaked other room")
			}
		})
	}
}

func TestRoleplayEchoKeepsNewDraftAndCharacterChoice(t *testing.T) {
	a := roleplayFixture()
	a.live, a.connected, a.sending = true, true, true
	a.pendingDraft, a.pendingMessage = "旧草稿", "[角色:K]旧草稿"
	a.draft = "新的草稿"
	a.selectRole("Amia")
	a.receive(serverEvent{User: serverUser{ID: "other", Name: "K"}, Message: a.pendingMessage, Timestamp: 1000})
	if !a.sending {
		t.Fatal("other identity acknowledged a role message")
	}
	a.receive(serverEvent{User: a.members[0].profile, Message: a.pendingMessage, Timestamp: 1001})
	if a.sending || a.draft != "新的草稿" || a.roleplay.Active != "Amia" || a.messages[1].role != "K" {
		t.Fatal("late echo changed draft/selected role or decoded with current choice")
	}
}

func TestRoleplayMessagesAndCustomScreens(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := roleplayFixture()
			a.draft = "保留输入"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			for i, name := range []string{"K", "雪", "自定义角色"} {
				a.receive(serverEvent{User: serverUser{ID: "peer", Name: "真实发送者"}, Message: "[角色:" + name + "]今晚也一起完成新的作品。", Timestamp: 1795003200000 + int64(i)*60000})
			}
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("roleplay-messages-%dx%d", size[0], size[1]))
			a.roleplay.name = "自定义角色"
			a.addRole()
			a.roleplay.name = "第二个角色"
			a.addRole()
			tt.Frame()
			click(t, tt, "发言身份：第二个角色，切换角色")
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("roleplay-custom-%dx%d", size[0], size[1]))
			// The active row is focused and deletion must leave a usable target.
			click(t, tt, "删除角色 第二个角色")
			tt.Frame()
			if a.roleplay.Active != "" || !tt.Focused("使用角色 自定义角色") {
				t.Fatal("delete did not restore own identity and next focus")
			}
		})
	}
}

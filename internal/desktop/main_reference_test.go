package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Shipping constructors must follow the deployed main@336554a entrypoint.
// Archived dev protocol tests explicitly opt in via newDevDesktop instead.
func TestMainNavigationAndRoster(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, classic := range []bool{true, false} {
			t.Run(fmt.Sprintf("%d-%t", width, classic), func(t *testing.T) {
				a := navigationFixture()
				a.classicMembers = classic
				if a.devFeatures {
					t.Fatal("production constructor enabled dev features")
				}
				tt := ui.NewTester(a.view, width, 540)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				if width <= 768 {
					click(t, tt, "切换成员列表")
				}
				for _, label := range []string{"频道消息", "频道动态", "用户房", "消息与动态"} {
					if _, ok := tt.Find(label); ok {
						t.Fatal("dev navigation exposed", label)
					}
				}
				for _, label := range []string{"聊天", "房间大厅", "搜索", "私信（暂未开放）", "提及成员", "收件箱", "收起成员列表", "任务", "帮助", "设置", "账号栏"} {
					if _, ok := tt.Find(label); !ok {
						t.Fatal("main navigation missing", label)
					}
				}
				click(t, tt, "私信（暂未开放）")
				if a.panel != "chat" || a.dm.auth != nil {
					t.Fatal("disabled placeholder opened DM")
				}
				for _, label := range []string{"成员 えななん", "成员 Amia", "移动端在线 yuki"} {
					if _, ok := tt.Find(label); !ok {
						t.Fatal("main roster missing", label)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("main-navigation-%t-%d", classic, width))
				if width <= 768 {
					tt.Key(0, ui.KeyEscape)
				}
				a.settingsOpen = true
				a.settingsPage = "presence"
				a.settingsMobilePage = true
				tt.Frame()
				if !tt.HasText("我的显示状态") || !tt.HasText("显示为离线") {
					t.Fatal("main visibility setting missing")
				}
				if !tt.HasText("成员动态提醒范围") {
					t.Fatal("main presence settings lost")
				}
				a.settingsOpen = false
				a.profile = a.members[1]
				a.profileOpen = true
				tt.Frame()
				if tt.HasText("发送私信") {
					t.Fatal("profile exposes DM")
				}
			})
		}
	}
}

func TestMainAccountBindsRoomsButDoesNotStartDM(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); http.Error(w, "fixture", 503) }))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	auth := dmTestSession(server.URL, "sekai:self")
	a.oauth, a.serverURL = auth.oauth, server.URL
	a.receive(serverEvent{Type: "session", User: serverUser{ID: "sekai:self", Name: "Self", Authenticated: true}})
	if a.pass == nil {
		t.Fatal("main room account not bound")
	}
	a.openDM()
	a.ensureDM()
	a.createDM(a.members[0])
	ui.NewTester(a.view, 1200, 540).Frame()
	if a.dm.auth != nil || a.dm.watch != nil || requests.Load() != 0 {
		t.Fatal("disabled DM performed account requests")
	}
	for _, panel := range []string{"dm", "activity"} {
		a.panel = panel
		ui.NewTester(a.view, 760, 540).Frame()
		if a.panel != "chat" {
			t.Fatal("disabled destination survived", panel)
		}
	}
	a.receive(serverEvent{Type: "room:visibility", UserID: "sekai:self", Visibility: "hidden"})
	if a.visibility.value != "hidden" {
		t.Fatal("main visibility event ignored")
	}
}

func TestMainSystemNoticesStayInChat(t *testing.T) {
	a := newDesktop()
	a.messages = nil
	a.alertsFor(a.currentAlertScope()).Effects = false
	a.receive(serverEvent{Ready: true})
	a.receive(serverEvent{Ready: true})
	if len(a.messages) != 3 || len(a.activity.items) != 0 || !strings.HasPrefix(a.messages[0].body, "警告:") || a.messages[2].body != "欢迎来到聊天室: nightcord-default" {
		t.Fatal("main welcome not rendered once in chat", len(a.messages))
	}
	a.receive(serverEvent{Name: "系统", Message: "本地测试提示"})
	a.draft = "/clear"
	if !a.send(a.draft) || a.draft != "" || a.aiClearTimestamp == 0 || len(a.messages) != 5 || !strings.Contains(a.messages[4].body, "上下文已清除") {
		t.Fatal("main /clear feedback")
	}
	for _, m := range a.messages {
		if !m.system || m.id >= 0 {
			t.Fatal("system notice identity")
		}
	}
	if len(a.snapshotScope().Messages) != 0 || len(a.searchResults()) != 0 {
		t.Fatal("system notices entered saved/searchable history")
	}
	tt := ui.NewTester(a.view, 1200, 780)
	if _, ok := tt.Find(fmt.Sprintf("回复消息 %d", a.messages[4].id)); ok {
		t.Fatal("system notice exposes reply")
	}
	capturePrivateRound(t, tt, "main-system-notices")
	// Transient notices must not consume the 2000 persisted message slots.
	a.messages = nil
	for i := 1; i <= 2002; i++ {
		a.messages = append(a.messages, message{id: i, body: "saved", author: a.members[0]})
	}
	a.systemNotice("transient")
	snapshot := a.snapshotScope()
	if len(snapshot.Messages) != 2000 || snapshot.Messages[0].ID != 3 {
		t.Fatal("transient notice displaced saved history")
	}
}

func TestMainPresenceSettingsResetPendingFeedback(t *testing.T) {
	a := newDesktop()
	a.observePresence(true)
	p := a.alertsFor(a.currentAlertScope())
	p.Sound = false
	p.Presence = "off"
	flush := func() {
		a.alerts.transitions["fixture"] = presenceChange{Name: "Fixture", Online: true, Due: time.Now().Add(-time.Second)}
		ui.NewTester(a.view, 760, 540).Frame()
	}
	flush()
	if len(a.alerts.recent) != 0 {
		t.Fatal("off preference still records recent presence")
	}
	p.Presence = "all"
	p.PausedUntil = time.Now().Add(time.Hour).UnixMilli()
	flush()
	if len(a.alerts.recent) != 0 {
		t.Fatal("paused preference still records recent presence")
	}
	p.PausedUntil = 0
	flush()
	if len(a.alerts.recent) != 1 {
		t.Fatal("enabled presence lost")
	}
	a.queuePresence("pending", "Pending", true)
	a.saveAlertSettings()
	if len(a.alerts.transitions) != 0 || a.alerts.notice != nil {
		t.Fatal("changed settings retained pending feedback")
	}
}

func TestMainHistoryRetention(t *testing.T) {
	a := toolPageFixture(2005)
	defer a.closeAccountFeatures()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.persist()
	b := newDesktop()
	defer b.closeAccountFeatures()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if len(b.messages) != 2000 || b.messages[0].id != 6 || b.messages[1999].id != 2005 || b.draft != a.draft {
		t.Fatal("latest 2000 messages or draft lost on restart")
	}
}

func TestMainLocalCommandsAndStampBudget(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	count := len(a.messages)
	a.draft = "/CLEAR"
	if !a.send(a.draft) || a.draft != "" || len(a.messages) != count+1 || a.aiClearTimestamp == 0 || len(a.activity.items) != 0 {
		t.Fatal("clear should be local and visible in chat")
	}
	if !strings.Contains(a.messages[len(a.messages)-1].body, "上下文已清除") {
		t.Fatal("clear feedback missing")
	}
	if !a.send("[STAMP_0806] [stamp0042]") || a.messages[len(a.messages)-1].body != "[stamp:0806] [stamp:0042]" {
		t.Fatal("wire stamp normalization")
	}
	a.draft = strings.Repeat("a", 244) + "[stamp0001]"
	if !a.send(a.draft) || utf16Length(a.messages[len(a.messages)-1].body) != 256 {
		t.Fatal("256-unit boundary")
	}
	a.draft = strings.Repeat("a", 245) + "[stamp0001]"
	count = len(a.messages)
	if a.send(a.draft) || a.draft == "" || len(a.messages) != count {
		t.Fatal("format expansion bypassed budget or lost draft")
	}
}

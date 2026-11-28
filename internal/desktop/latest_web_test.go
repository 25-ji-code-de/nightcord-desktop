package desktop

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestLatestWebMessagesPreserveReadingPosition(t *testing.T) {
	a := toolPageFixture(100)
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.list.ScrollTo(30, ui.Start)
	tt.Frame()
	before, ok := tt.Find("消息 31")
	if !ok || a.list.AtEnd() {
		t.Fatal("fixture did not scroll")
	}
	click(t, tt, "频道动态")
	click(t, tt, "频道消息")
	tt.Frame()
	after, ok := tt.Find("消息 31")
	if !ok || a.list.AtEnd() || math.Abs(float64(before.Y-after.Y)) > 1 || a.draft != "😀 待发送" {
		t.Fatal("messages tab changed reading position/draft", before, after)
	}
	click(t, tt, "作业频道")
	tt.Frame()
	if !a.list.AtEnd() {
		t.Fatal("channel did not return to latest")
	}
}

func TestLatestWebDMNavigationAndCompactLayout(t *testing.T) {
	for _, width := range []int{360, 900, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := privateFixture("dm")
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			if r, ok := tt.Find("私信会话栏"); ok != (width > 768) || ok && r.W != 280 {
				t.Fatal("wide conversation rail", r, ok)
			}
			if width > 768 {
				rail, _ := tt.Find("私信会话栏")
				search, ok := tt.Find("查找会话")
				if !ok || search.X < rail.X || search.X+search.W > rail.X+rail.W {
					t.Fatal("search escaped rail", search, rail)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("latest-dm-%d", width))
			if width <= 768 {
				click(t, tt, "切换成员列表")
			}
			click(t, tt, "提及成员")
			tt.Frame()
			if a.panel != "chat" || !tt.HasText("提及选择器") || a.dm.selected == "" {
				t.Fatal("DM intercepted public mention navigation")
			}
			if width == 900 {
				a.panel = "dm"
				tt.SetPreferences(ui.Preferences{Pointer: ui.PointerCoarse, ReduceMotion: true})
				if _, ok := tt.Find("私信会话栏"); ok {
					t.Fatal("coarse pointer did not compact DM")
				}
				a.iosLayout = true
				tt.Frame()
				if !a.mobile || !tt.HasText("切换成员列表") {
					t.Fatal("iOS landscape drawer missing")
				}
			}
		})
	}
}

func TestLatestWebDMFilters(t *testing.T) {
	a := privateFixture("dm")
	defer a.closeAccountFeatures()
	accepted := a.dm.conversations[0]
	accepted.Peer.Username = "Yuki"
	incoming := accepted
	incoming.ID, incoming.Peer.ID, incoming.State, incoming.Initiator = "request", "sekai:incoming", "pending", "sekai:incoming"
	hidden := accepted
	hidden.ID, hidden.Peer.ID, hidden.Hidden = "hidden", "sekai:hidden", true
	a.dm.conversations = []dmConversation{hidden, incoming, accepted}
	a.dm.selected = ""
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if !tt.HasText("私信会话 sekai:peer") || tt.HasText("私信会话 sekai:incoming") || tt.HasText("私信会话 sekai:hidden") {
		t.Fatal("default filter leaks hidden/request conversation")
	}
	click(t, tt, "查找会话")
	tt.Type("YUKI")
	if len(a.visibleDMConversations()) != 1 {
		t.Fatal("username search")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("absent")
	if !tt.HasText("没有找到会话") {
		t.Fatal("search empty state")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	click(t, tt, "筛选私信请求")
	if !tt.HasText("私信会话 sekai:incoming") || tt.HasText("私信会话 sekai:peer") {
		t.Fatal("requests filter")
	}
	click(t, tt, "筛选已拉黑的会话")
	if !tt.HasText("私信会话 sekai:hidden") || tt.HasText("私信会话 sekai:incoming") {
		t.Fatal("hidden filter")
	}
}

func TestLatestWebDMRequestDoesNotExposeComposer(t *testing.T) {
	a := privateFixture("dm")
	defer a.closeAccountFeatures()
	a.dm.conversations[0].State = "pending"
	tt := ui.NewTester(a.view, 1200, 640)
	if tt.HasText("私信输入框") || !tt.HasText("接受申请") {
		t.Fatal("pending request must show decisions without composer")
	}
	a.dm.conversations[0].State = "accepted"
	tt.Frame()
	if !tt.HasText("私信输入框") {
		t.Fatal("accepted conversation missing composer")
	}
	a.dm.mode = "read-only"
	tt.Frame()
	if tt.HasText("私信输入框") {
		t.Fatal("read-only conversation exposes composer")
	}
}

func TestLatestWebLocalCommandsAndStampBudget(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	count := len(a.messages)
	a.draft = "/CLEAR"
	if !a.send(a.draft) || a.draft != "" || len(a.messages) != count || a.aiClearTimestamp == 0 || len(a.activity.items) != 1 {
		t.Fatal("clear should be local and visible in activity")
	}
	if !strings.Contains(a.activity.items[0].text, "上下文已清除") {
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

func TestLatestWebHistoryRetention(t *testing.T) {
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

func TestLatestWebRoomTransportDestinations(t *testing.T) {
	// All requests are confined to this local server, using a synthetic session.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fixture unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	a := privateFixture("room-chat")
	a.serverURL = server.URL
	a.pass.server = server.URL
	a.oauth = a.pass.oauth
	a.live, a.connected = true, true
	client, err := newChatClient(server.URL, accountOrigin, "fixture", "nightcord-default", "")
	if err != nil {
		t.Fatal(err)
	}
	a.client = client
	defer a.shutdown()
	room := a.managedChat.room
	a.rooms.auth = a.pass
	dm := a.dm.auth
	a.openManagedChat(room)
	if client.ctx.Err() == nil || a.client != nil || !a.publicSuspended || a.connected || a.dm.auth != dm {
		t.Fatal("managed entry retained official transport or lost DM")
	}
	cancelled := false
	a.managedChat.conn.cancel = func() { cancelled = true }
	a.managedDraft().Text = "用户房草稿"
	a.openRooms()
	if cancelled || a.managedChat.conn == nil || a.managedDraft().Text != "用户房草稿" {
		t.Fatal("room settings discarded active conversation")
	}
	a.goChat(false)
	if !cancelled || a.managedChat.conn != nil || a.publicSuspended || a.client == nil || a.dm.auth != dm || a.draft != "公共房草稿" {
		t.Fatal("official return failed to swap transports/preserve draft")
	}
	for _, target := range []string{"rooms", "dm"} {
		b := privateFixture("room-chat")
		cancelled = false
		b.managedChat.conn.cancel = func() { cancelled = true }
		b.rooms.auth = b.pass // no directory fetch
		if target == "rooms" {
			b.openRoomLobby()
		} else {
			b.openDM()
		}
		if !cancelled || b.managedChat.auth != nil || !b.managedChat.retryAt.IsZero() {
			t.Fatal("leaving room kept reconnecting", target)
		}
		b.closeAccountFeatures()
	}
	a.publicSuspended = true
	a.closeAccountFeatures()
	if a.publicSuspended {
		t.Fatal("logout retained automatic room re-entry")
	}
}

func TestLatestWebRoomMessageLayout(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	m := a.managedChat.messages[0]
	m.Timestamp = time.Date(2026, 11, 25, 20, 0, 0, 0, time.Local).UnixMilli()
	a.managedChat.messages = []managedMessage{m, m}
	a.managedChat.messages[1].Seq = 2
	a.managedChat.messages[1].SenderID = a.pass.profile.ID
	tt := ui.NewTester(a.view, 1200, 640)
	for _, seq := range []int{1, 2} {
		if !tt.HasText(fmt.Sprintf("消息发送者 %d", seq)) || tt.HasText(fmt.Sprintf("消息头像 %d", seq)) {
			t.Fatal("room reused DM grouping/avatar")
		}
	}
	first, _ := tt.Find("用户房消息 1")
	second, _ := tt.Find("用户房消息 2")
	if first.X != second.X || first.W != second.W || !tt.HasText("20:00:00") {
		t.Fatal("room row alignment/time")
	}
	capturePrivateRound(t, tt, "latest-room-1200")
}

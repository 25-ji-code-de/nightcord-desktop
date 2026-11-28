package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func mainManagedFixture() *desktop {
	a := privateFixture("room-chat")
	a.pass.profile.DisplayName = "K"
	a.managedChat.messages[0].Sender.Authenticated = true
	a.managedChat.messages[0].Text = "一起完成今晚的计划。"
	a.devFeatures = false
	a.closeDM()
	d := &a.managedChat
	d.visibility.value = "online"
	d.room.VisibilityPolicy = "hidden"
	d.members = []managedMember{{roomProfile: a.pass.profile, Status: "active"}, {roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪", Authenticated: true}, Status: "active"}}
	d.online = []string{a.pass.profile.ID, "sekai:peer"}
	d.messages[0].Timestamp = time.Date(2026, 11, 28, 20, 0, 0, 0, time.Local).UnixMilli()
	return a
}
func TestMainManagedChatUsesSharedSurfaceAndRoomTools(t *testing.T) {
	for _, width := range []int{320, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			for _, label := range []string{"房间信息", "消息头像 1", "用户房消息输入", "文本格式"} {
				if !tt.HasText(label) {
					t.Fatal("missing main surface", label)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("main-managed-%d", width))
			conn := a.managedChat.conn
			a.goCurrentChat(false)
			tt.Frame()
			if a.managedChat.conn != conn || a.panel != "room-chat" {
				t.Fatal("chat rail left managed room")
			}
			a.panel = "search"
			a.searchQuery = ""
			tt.Frame()
			results := a.searchResults()
			if len(results) != len(a.managedChat.messages) || results[0].id != 1 {
				t.Fatal("search leaked public history")
			}
			a.toolReadMessages()[1] = true
			if a.readMessages[1] {
				t.Fatal("managed inbox altered public read state")
			}
			a.jumpTo(1)
			tt.Frame()
			if a.panel != "room-chat" || a.managedChat.conn != conn {
				t.Fatal("search result reconnected official room")
			}
			a.managedDraft().Text = "保留房间草稿"
			click(t, tt, "房间信息")
			if a.managedChat.conn != conn || a.managedDraft().Text != "保留房间草稿" {
				t.Fatal("room information discarded session")
			}
		})
	}
}
func TestMainManagedVisibilityRequiresExplicitConsent(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	d := &a.managedChat
	c := d.conn
	d.room.VisibilityPolicy = "online"
	c.events <- managedEvent{mode: "on", frame: managedFrame{Type: "room:visibility-required", Room: &d.room, Visibility: "hidden", AuthExpiresAt: time.Now().Add(5 * time.Minute).UnixMilli()}}
	tt := ui.NewTester(a.view, 760, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if d.ready || len(d.messages) != 0 || !tt.HasText("确认房间显示规则") || tt.HasText("用户房消息输入") {
		t.Fatal("restricted room exposes messages/composer")
	}
	a.sendManagedChat()
	a.setManagedVisibility("hidden", true)
	a.setManagedVisibility("online", false)
	select {
	case request := <-c.commands:
		t.Fatal("consent bypass", request)
	default:
	}
	click(t, tt, "继续聊天时的显示状态")
	click(t, tt, "正常显示")
	if d.visibilityChoice != "online" {
		t.Fatal("selection did not update", d.visibilityChoice)
	}
	click(t, tt, "确认新状态并继续")
	request := recoveryCommand(t, c)
	if request["type"] != "room:visibility" || request["confirmPolicy"] != "online" || request["visibility"] != "online" {
		t.Fatal("policy confirmation", request)
	}
	capturePrivateRound(t, tt, "main-managed-consent")
	c.events <- managedEvent{mode: "on", initial: false, frame: managedFrame{Type: "ready", Room: &d.room, Visibility: "online", Messages: []managedMessage{recoveryMessage(1)}, LatestSeq: 1, AuthExpiresAt: time.Now().Add(5 * time.Minute).UnixMilli()}}
	c.events <- managedEvent{frame: managedFrame{Type: "room:visibility", UserID: a.pass.profile.ID, Visibility: "online", RequestID: request["requestId"].(string)}}
	tt.Frame()
	if !d.ready || d.visibilityRequired || d.visibility.pending != "" || !tt.HasText("用户房消息输入") {
		t.Fatal("consent did not restore room")
	}
}
func TestMainManagedPolicySocketAcceptsUnsolicitedRecovery(t *testing.T) {
	id := "r_11111111111111111111111111111111"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/rooms/config" {
			json.NewEncoder(w).Encode(roomsResponse{Mode: "on"})
			return
		}
		websocket.Handler(func(ws *websocket.Conn) {
			defer ws.Close()
			var auth map[string]string
			if websocket.JSON.Receive(ws, &auth) != nil {
				return
			}
			f := managedFrame{Type: "room:visibility-required", RequestID: auth["requestId"], Room: &managedRoom{ID: id, OwnerID: "sekai:self", VisibilityPolicy: "online"}, Role: "owner", User: roomProfile{ID: "sekai:self", Authenticated: true}, Visibility: "hidden", AuthExpiresAt: time.Now().Add(5 * time.Minute).UnixMilli()}
			websocket.JSON.Send(ws, f)
			var confirm map[string]string
			if websocket.JSON.Receive(ws, &confirm) != nil {
				return
			}
			if confirm["confirmPolicy"] != "online" {
				t.Error("missing consent")
			}
			f.Type, f.RequestID, f.Visibility = "ready", "", "online"
			websocket.JSON.Send(ws, f)
			websocket.JSON.Send(ws, managedFrame{Type: "room:visibility", RequestID: confirm["requestId"], UserID: "sekai:self", Visibility: "online"})
			websocket.JSON.Receive(ws, &confirm)
		}).ServeHTTP(w, r)
	}))
	defer server.Close()
	c := connectManaged(dmTestSession(server.URL, "sekai:self"), accountOrigin, id)
	defer stopManaged(t, c)
	managedWait(t, c, func(f managedFrame) bool { return f.Type == "room:visibility-required" })
	c.commands <- map[string]any{"type": "room:visibility", "requestId": randomToken(), "visibility": "online", "confirmPolicy": "online"}
	managedWait(t, c, func(f managedFrame) bool { return f.Type == "ready" })
	managedWait(t, c, func(f managedFrame) bool { return f.Type == "room:visibility" })
}

func TestMainManagedTasksStayInTheirOwnRoom(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	original := a.tasks[0].Title
	a.enterManagedTaskScope(a.managedChat.room.ID)
	if len(a.tasks) != 0 {
		t.Fatal("public tasks entered managed room")
	}
	a.tasks = []task{{ID: 1, Title: "用户房任务"}}
	a.persist()
	snapshot := a.snapshotScope()
	if snapshot.Tasks[0].Title != original {
		t.Fatal("public saved scope overwritten")
	}
	key := a.currentTaskScope()
	a.leaveManagedTaskScope()
	if a.tasks[0].Title != original || a.scopes[key].Tasks[0].Title != "用户房任务" || len(a.scopes[key].Messages) != 0 {
		t.Fatal("room tasks lost or history persisted")
	}
	a.enterManagedTaskScope(a.managedChat.room.ID)
	if a.tasks[0].Title != "用户房任务" {
		t.Fatal("room tasks not restored")
	}
	a.enterManagedTaskScope("r_22222222222222222222222222222222")
	if len(a.tasks) != 0 {
		t.Fatal("tasks crossed managed rooms")
	}
}

func TestMainManagedFormattingKeepsPublicDraft(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	draft := a.managedDraft()
	draft.Text = "初稿"
	public := a.draft
	tt := ui.NewTester(a.view, 760, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click(t, tt, "用户房消息输入")
	tt.Key(ui.Cmd, ui.KeyA)
	click(t, tt, "文本格式")
	click(t, tt, "加粗")
	if draft.Text != "**初稿**" || a.draft != public {
		t.Fatal("format changed wrong draft", draft.Text, a.draft)
	}
	if !tt.Focused("用户房消息输入") {
		t.Fatal("format lost input focus")
	}
}

func TestMainManagedRevocationClearsConsentAndRoster(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	d := &a.managedChat
	d.visibilityRequired = true
	d.visibility.pending = "online"
	a.failManaged(&roomsError{Code: "not_found"})
	tt := ui.NewTester(a.view, 1200, 640)
	if d.visibilityRequired || d.visibility.pending != "" || len(d.members) != 0 || tt.HasText("确认新状态并继续") || !tt.HasText("无法访问当前房间") {
		t.Fatal("revoked room retained consent or members")
	}
}

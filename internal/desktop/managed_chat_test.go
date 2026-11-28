package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
)

func managedWait(t *testing.T, c *managedConnection, match func(managedFrame) bool) managedFrame {
	t.Helper()
	deadline := time.NewTimer(12 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case e := <-c.events:
			if e.err != nil {
				t.Fatal(e.err)
			}
			if match(e.frame) {
				return e.frame
			}
		case <-deadline.C:
			t.Fatal("managed event timeout")
		}
	}
}
func stopManaged(t *testing.T, c *managedConnection) {
	t.Helper()
	c.cancel()
	select {
	case <-c.done:
	case <-time.After(time.Second):
		t.Error("managed socket not canceled")
	}
}
func TestManagedSocketIdentityRenewalAndCancellation(t *testing.T) {
	id := "r_" + strings.Repeat("a", 32)
	for _, bad := range []bool{false, true} {
		t.Run(map[bool]string{false: "renew", true: "wrong-room"}[bad], func(t *testing.T) {
			renew := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/rooms/config" {
					json.NewEncoder(w).Encode(roomsResponse{Mode: "on"})
					return
				}
				websocket.Handler(func(ws *websocket.Conn) {
					defer ws.Close()
					for i := 0; ; i++ {
						var auth map[string]string
						if websocket.JSON.Receive(ws, &auth) != nil {
							return
						}
						if auth["type"] != "auth" || auth["accessToken"] != "test" || !managedRequestID.MatchString(auth["requestId"]) {
							t.Error("auth protocol")
						}
						roomID := id
						if bad {
							roomID = "r_" + strings.Repeat("b", 32)
						}
						expiry := time.Now().Add(61 * time.Second).UnixMilli()
						if i > 0 {
							expiry = time.Now().Add(5 * time.Minute).UnixMilli()
							renew <- struct{}{}
						}
						websocket.JSON.Send(ws, managedFrame{Type: "ready", RequestID: auth["requestId"], Room: &managedRoom{ID: roomID, OwnerID: "sekai:self"}, Role: "owner", User: roomProfile{ID: "sekai:self", Authenticated: true}, AuthExpiresAt: expiry})
					}
				}).ServeHTTP(w, r)
			}))
			defer server.Close()
			c := connectManaged(dmTestSession(server.URL, "sekai:self"), "https://nightcord.de5.net", id)
			defer stopManaged(t, c)
			if bad {
				select {
				case e := <-c.events:
					if e.err == nil {
						t.Fatal("wrong room accepted")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("timeout")
				}
				return
			}
			managedWait(t, c, func(f managedFrame) bool { return f.Type == "ready" })
			select {
			case <-renew:
			case <-time.After(3 * time.Second):
				t.Fatal("lease not renewed")
			}
			managedWait(t, c, func(f managedFrame) bool { return f.Type == "ready" })
		})
	}
}
func TestManagedChatDraftHistoryAndNativeIsolation(t *testing.T) {
	for _, size := range [][2]int{{760, 540}, {1200, 780}} {
		a := newDevDesktop()
		s := dmTestSession("http://127.0.0.1:1", "sekai:self")
		a.pass = s
		a.draft = "public draft"
		a.panel = "room-chat"
		conn := &managedConnection{cancel: func() {}, events: make(chan managedEvent, 16), commands: make(chan map[string]any, 4)}
		a.managedChat = managedChatState{auth: s, room: managedRoom{ID: "r_" + strings.Repeat("a", 32), Name: "Native room", Status: "active"}, conn: conn, ready: true, mode: "on"}
		draft := a.managedDraft()
		draft.Text = "**literal** 日本語"
		tt := ui.NewTester(a.view, size[0], size[1])
		click(t, tt, "发送用户房消息")
		sent := <-conn.commands
		if draft.Text == "" || draft.ClientID == "" || a.draft != "public draft" {
			t.Fatal("draft isolation")
		}
		conn.events <- managedEvent{frame: managedFrame{Type: "error", RequestID: sent["requestId"].(string), Code: "rate_limited"}}
		tt.Frame()
		click(t, tt, "重试用户房消息")
		retry := <-conn.commands
		if retry["clientMessageId"] != sent["clientMessageId"] || retry["text"] != sent["text"] {
			t.Fatal("retry identity")
		}
		msg := managedMessage{dmMessage: dmMessage{Seq: 2, SenderID: s.profile.ID, ClientID: draft.ClientID, Text: draft.Text, Kind: "text"}, Sender: roomProfile{ID: s.profile.ID, DisplayName: "Self"}}
		conn.events <- managedEvent{frame: managedFrame{Type: "message", Message: &msg}}
		conn.events <- managedEvent{frame: managedFrame{Type: "ack", Message: &msg}}
		tt.Frame()
		if draft.Text != "" || len(a.managedChat.messages) != 1 {
			t.Fatal("ack/echo dedup")
		}
		tt.Type("next draft")
		if draft.Text != "next draft" {
			t.Fatal("send confirmation did not restore composer focus")
		}
		draft.Text = ""
		click(t, tt, "复制用户房消息 2")
		if tt.Clipboard() != msg.Text {
			t.Fatal("literal body copy")
		}
		a.managedChat.more = true
		tt.Frame()
		click(t, tt, "更早的用户房消息")
		history := <-conn.commands
		if history["beforeSeq"] != int64(2) {
			t.Fatal("history cursor")
		}
		old := msg
		old.Seq = 1
		old.ClientID = randomToken()
		old.Text = "older"
		conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: history["requestId"].(string), Messages: []managedMessage{old}}}
		tt.Frame()
		if len(a.managedChat.messages) != 2 || a.managedChat.messages[0].Seq != 1 {
			t.Fatal("history ordering")
		}
		a.managedDraft().Text = "read only draft"
		a.managedChat.mode = "read-only"
		a.sendManagedChat()
		if len(conn.commands) != 0 || a.managedDraft().ClientID != "" {
			t.Fatal("read-only sent a message")
		}
		a.managedDraft().Text = "private draft"
		a.closeRooms()
		tt.Frame()
		if len(a.managedChat.messages) != 0 || a.managedChat.drafts != nil || tt.HasText("older") {
			t.Fatal("logout cleanup")
		}
	}
}
func TestManagedChatMiniflare(t *testing.T) {
	if os.Getenv("NIGHTCORD_MANAGED_CHAT_TEST") == "" {
		t.Skip("run account-backend-smoke.mjs --room-chat")
	}
	a := dmLogin(t, "native-test-session")
	if os.Getenv("NIGHTCORD_ROOMS_TEST_PHASE") == "verify" {
		mine := roomsCall(t, a, "GET", "/api/me/rooms", nil)
		if len(mine.Rooms) != 1 {
			t.Fatal("native room missing")
		}
		c := connectManaged(a, "https://nightcord.de5.net", mine.Rooms[0].ID)
		defer stopManaged(t, c)
		f := managedWait(t, c, func(f managedFrame) bool { return f.Type == "ready" })
		if len(f.Messages) != 1 || f.Messages[0].Text != "Native managed 日本語" || f.Messages[0].SenderID != a.profile.ID {
			t.Fatal("native send not persisted")
		}
		return
	}
	b := dmLogin(t, "native-peer-session")
	other := dmLogin(t, "native-other-session")
	created := roomsCall(t, a, "POST", "/api/rooms", roomCreation{roomSettings: roomSettings{Name: "Chat room", Discoverability: "unlisted", JoinPolicy: "open"}, RequestID: randomToken()})
	id := created.Room.ID
	roomsCall(t, b, "POST", managedPath(id, "/join"), map[string]any{})
	roster := roomsCall(t, a, "GET", managedPath(id, "/members"), nil)
	foundPeer := false
	for _, m := range roster.Members {
		if m.ID == b.profile.ID && m.Status == "active" {
			foundPeer = true
		}
	}
	if !foundPeer {
		t.Fatal("mention roster omitted active peer")
	}
	ca := connectManaged(a, "https://nightcord.de5.net", id)
	defer stopManaged(t, ca)
	cb := connectManaged(b, "https://nightcord.de5.net", id)
	defer stopManaged(t, cb)
	managedWait(t, ca, func(f managedFrame) bool { return f.Type == "ready" })
	managedWait(t, cb, func(f managedFrame) bool { return f.Type == "ready" })
	mention := mentionToken(memberFor(serverUser{ID: b.profile.ID, Name: b.profile.DisplayName, Authenticated: true}))
	body := map[string]any{"type": "send", "requestId": randomToken(), "kind": "text", "text": "**literal** 雪 " + mention, "clientMessageId": randomToken()}
	ca.commands <- body
	ack := managedWait(t, ca, func(f managedFrame) bool { return f.Type == "ack" })
	peer := managedWait(t, cb, func(f managedFrame) bool { return f.Type == "message" })
	if peer.Message.Text != body["text"] || ack.Message.Seq != peer.Message.Seq {
		t.Fatal("live message")
	}
	ca.commands <- body
	retry := managedWait(t, ca, func(f managedFrame) bool { return f.Type == "ack" })
	if retry.Message.Seq != ack.Message.Seq {
		t.Fatal("duplicate send")
	}
	conflict := map[string]any{"type": "send", "requestId": randomToken(), "kind": "text", "text": "changed", "clientMessageId": body["clientMessageId"]}
	ca.commands <- conflict
	f := managedWait(t, ca, func(f managedFrame) bool { return f.Type == "error" })
	if f.Code != "message_id_conflict" {
		t.Fatal("conflict", f.Code)
	}
	cb.commands <- map[string]any{"type": "send", "requestId": randomToken(), "kind": "sticker", "text": "knd/你好", "replyTo": 1, "clientMessageId": randomToken()}
	managedWait(t, cb, func(f managedFrame) bool { return f.Type == "ack" })
	managedWait(t, ca, func(f managedFrame) bool { return f.Type == "message" && f.Message.SenderID == b.profile.ID })
	ca.commands <- map[string]any{"type": "history", "requestId": randomToken(), "beforeSeq": 2, "limit": 1}
	h := managedWait(t, ca, func(f managedFrame) bool { return f.Type == "history" })
	if len(h.Messages) != 1 || h.Messages[0].Seq != 1 || h.Messages[0].Text != body["text"] {
		t.Fatal("back history")
	}
	time.Sleep(120 * time.Millisecond)
	ca.commands <- map[string]any{"type": "history", "requestId": randomToken(), "afterSeq": 1, "limit": 1}
	h = managedWait(t, ca, func(f managedFrame) bool { return f.Type == "history" })
	if len(h.Messages) != 1 || h.Messages[0].Seq != 2 || h.Messages[0].ReplyTo != 1 || h.Messages[0].Kind != "sticker" {
		t.Fatal("forward history")
	}
	time.Sleep(120 * time.Millisecond)
	ca.commands <- map[string]any{"type": "history", "requestId": randomToken(), "afterSeq": 0, "limit": 1}
	h = managedWait(t, ca, func(f managedFrame) bool { return f.Type == "history" })
	if len(h.Messages) != 1 || h.Messages[0].Seq != 1 || !h.More {
		t.Fatal("pagination more flag")
	}
	stopManaged(t, ca)
	cc := connectManaged(a, "https://nightcord.de5.net", id)
	defer stopManaged(t, cc)
	h = managedWait(t, cc, func(f managedFrame) bool { return f.Type == "ready" })
	if len(h.Messages) != 2 {
		t.Fatal("reconnect history")
	}
	unauthorized := connectManaged(other, "https://nightcord.de5.net", id)
	defer stopManaged(t, unauthorized)
	select {
	case <-unauthorized.done:
	case <-time.After(3 * time.Second):
		t.Fatal("nonmember connected")
	}
	roomsCall(t, b, "POST", managedPath(id, "/leave"), map[string]any{})
	select {
	case <-cb.done:
	case <-time.After(3 * time.Second):
		t.Fatal("membership revocation left WS open")
	}
	// Removed members cannot establish another connection to read the history.
	cb2 := connectManaged(b, "https://nightcord.de5.net", id)
	defer stopManaged(t, cb2)
	select {
	case <-cb2.done:
	case <-time.After(3 * time.Second):
		t.Fatal("former member connected")
	}
	roomsCall(t, a, "POST", managedPath(id, "/archive"), map[string]any{})
	changed := managedWait(t, cc, func(f managedFrame) bool { return f.Type == "changed" && f.Room.Status == "archived" })
	if changed.Room.ID != id {
		t.Fatal("archive target")
	}
	cc.commands <- map[string]any{"type": "send", "requestId": randomToken(), "kind": "text", "text": "after archive", "clientMessageId": randomToken()}
	archived := managedWait(t, cc, func(f managedFrame) bool { return f.Type == "error" })
	if archived.Code != "room_archived" {
		t.Fatal("archive allowed send", archived.Code)
	}
}

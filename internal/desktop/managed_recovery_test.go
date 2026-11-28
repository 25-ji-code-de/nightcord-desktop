package desktop

import (
	"encoding/json"
	"errors"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func recoveryMessage(seq int64) managedMessage {
	return managedMessage{dmMessage: dmMessage{Seq: seq, SenderID: "sekai:peer", ClientID: randomToken(), Kind: "text", Text: "恢复消息"}, Sender: roomProfile{ID: "sekai:peer", DisplayName: "雪"}}
}
func TestManagedRecoveryGapsAndPermissions(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	d := &a.managedChat
	c := d.conn
	d.loaded = true
	d.syncedSeq = 1
	d.latestSeq = 1
	d.more = true
	tt := ui.NewTester(a.view, 1200, 780)
	// A live frame jumps from 1 to 4; fetch after 1, never after the maximum 4.
	m := recoveryMessage(4)
	c.events <- managedEvent{frame: managedFrame{Type: "message", Message: &m}}
	tt.Frame()
	request := recoveryCommand(t, c)
	if request["type"] != "history" || request["afterSeq"] != int64(1) {
		t.Fatal("gap skipped", request)
	}
	c.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: []managedMessage{recoveryMessage(2)}, LatestSeq: 4, More: true}}
	tt.Frame()
	if d.syncedSeq != 2 || !d.syncNeeded {
		t.Fatal("pagination lost gap")
	}
	d.syncAt = time.Now().Add(-time.Second)
	tt.Frame()
	request = recoveryCommand(t, c)
	if request["afterSeq"] != int64(2) {
		t.Fatal("wrong next cursor")
	}
	c.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: []managedMessage{recoveryMessage(3), m}, LatestSeq: 4}}
	tt.Frame()
	if d.syncedSeq != 4 || len(d.messages) != 4 || d.syncNeeded {
		t.Fatal("gap not filled/deduped")
	}
	a.managedDraft().Text = "保留草稿"
	a.managedDraft().ReplyTo = 2
	a.preparePrivateDraft(a.managedDraft())
	clientID := a.managedDraft().ClientID
	c.events <- managedEvent{err: errors.New("network gone")}
	tt.Frame()
	if len(d.messages) != 0 || len(d.retained) != 4 || d.retryAt.IsZero() || a.managedDraft().ClientID != clientID {
		t.Fatal("disconnect lost recovery state or exposed history")
	}
	// A new ready window starts later than the missing range.
	replacement := &managedConnection{cancel: func() {}, events: make(chan managedEvent, 8), commands: make(chan map[string]any, 8)}
	d.conn = replacement
	d.syncAt = time.Time{}
	replacement.events <- managedEvent{initial: true, mode: "on", frame: managedFrame{Type: "ready", Room: &d.room, Messages: []managedMessage{recoveryMessage(8)}, LatestSeq: 8, More: true, AuthExpiresAt: time.Now().Add(5 * time.Minute).UnixMilli()}}
	tt.Frame()
	request = recoveryCommand(t, replacement)
	if request["afterSeq"] != int64(4) || len(d.messages) != 5 || !d.more {
		t.Fatal("reconnect skipped missing history or forgot older pages")
	}
	a.alerts.notice = nil
	replacement.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: []managedMessage{recoveryMessage(5), recoveryMessage(6), recoveryMessage(7)}, LatestSeq: 8}}
	tt.Frame()
	if d.syncedSeq != 8 || a.alerts.notice != nil {
		t.Fatal("history sync rang alerts or stayed incomplete")
	}
	replacement.events <- managedEvent{frame: managedFrame{Type: "error", Code: "not_found"}}
	tt.Frame()
	if !d.retryAt.IsZero() || d.retained != nil || len(d.messages) != 0 || d.drafts != nil || d.ready {
		t.Fatal("revoked access retained private recovery data")
	}
}
func TestManagedRecoveryNoProgressAndLeaseExpiry(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	d := &a.managedChat
	d.loaded = true
	d.syncedSeq = 1
	d.latestSeq = 5
	d.syncNeeded = true
	tt := ui.NewTester(a.view, 1200, 780)
	request := recoveryCommand(t, d.conn)
	d.conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), LatestSeq: 5, More: true}}
	tt.Frame()
	if d.syncNeeded || d.problem == "" {
		t.Fatal("non-progress response loops")
	}
	d.expiresAt = time.Now().Add(-time.Second).UnixMilli()
	tt.Frame()
	if a.pass != nil || a.managedChat.auth != nil || !a.loginOpen {
		t.Fatal("expired identity retained access")
	}
}
func TestManagedReplyWireAndRetry(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	d := a.managedDraft()
	d.Text = "[knd_你好]"
	d.ReplyTo = 1
	a.sendManagedChat()
	first := <-a.managedChat.conn.commands
	if first["kind"] != "sticker" || first["text"] != "knd/你好" || first["replyTo"] != int64(1) {
		t.Fatal("reply sticker wire", first)
	}
	a.managedChat.pending = ""
	a.stickers = nil
	a.sendManagedChat()
	retry := <-a.managedChat.conn.commands
	if first["clientMessageId"] != retry["clientMessageId"] || first["text"] != retry["text"] || first["replyTo"] != retry["replyTo"] {
		t.Fatal("retry changed content")
	}
}

func recoveryCommand(t *testing.T, c *managedConnection) map[string]any {
	t.Helper()
	select {
	case cmd := <-c.commands:
		return cmd
	default:
		t.Fatal("expected history command")
		return nil
	}
}

func TestManagedAutomaticReconnect(t *testing.T) {
	var sockets atomic.Int32
	room := managedRoom{ID: "r_" + strings.Repeat("b", 32), OwnerID: "sekai:self", Name: "Recovery", Status: "active"}
	closeFirst := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/rooms/config" {
			json.NewEncoder(w).Encode(roomsResponse{Mode: "on"})
			return
		}
		websocket.Handler(func(ws *websocket.Conn) {
			var auth map[string]string
			if websocket.JSON.Receive(ws, &auth) != nil {
				return
			}
			n := sockets.Add(1)
			websocket.JSON.Send(ws, managedFrame{Type: "ready", RequestID: auth["requestId"], Room: &room, Role: "owner", User: roomProfile{ID: "sekai:self", Authenticated: true}, AuthExpiresAt: time.Now().Add(5 * time.Minute).UnixMilli()})
			if n == 1 {
				<-closeFirst
				return
			}
			var ignore any
			websocket.JSON.Receive(ws, &ignore)
		}).ServeHTTP(w, r)
	}))
	defer server.Close()
	a := newDevDesktop()
	s := dmTestSession(server.URL, "sekai:self")
	a.pass = s
	a.openManagedChat(room)
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 1200, 780)
	wait := func(ready func() bool) {
		t.Helper()
		until := time.Now().Add(3 * time.Second)
		for !ready() && time.Now().Before(until) {
			tt.Frame()
			time.Sleep(5 * time.Millisecond)
		}
		if !ready() {
			t.Fatal("recovery timeout")
		}
	}
	wait(func() bool { return a.managedChat.ready })
	close(closeFirst)
	wait(func() bool { return !a.managedChat.retryAt.IsZero() })
	a.managedChat.retryAt = time.Now().Add(-time.Second)
	wait(func() bool { return a.managedChat.ready && sockets.Load() == 2 })
	if a.managedChat.retryAttempt != 0 {
		t.Fatal("backoff did not reset")
	}
}

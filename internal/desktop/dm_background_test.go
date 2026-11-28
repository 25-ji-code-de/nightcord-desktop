package desktop

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestDMBackgroundRevisionsHideAndNavigation(t *testing.T) {
	a := newDevDesktop()
	defer a.closeAccountFeatures()
	s := dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.pass = s
	a.dm.auth = s
	cv := dmConversation{ID: strings.Repeat("a", 64), OwnerID: s.profile.ID, Peer: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, Incoming: 2, Version: 1, LastSeq: 2, Unread: 2}
	a.dmChanged(cv, 1, true)
	if a.dm.toast != nil {
		t.Fatal("initial sync notified")
	}
	cv.Incoming = 3
	cv.Version = 2
	cv.LastSeq = 3
	a.dmChanged(cv, 2, false)
	if a.dm.toast == nil || a.dmUnread() != 3 || a.panel != "chat" {
		t.Fatal("background message did not notify without opening DM")
	}
	for _, width := range []int{760, 1200} {
		tt := ui.NewTester(a.view, width, 780)
		if !tt.HasText("后台私信提醒") {
			t.Fatal("background notice absent")
		}
		if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
			os.MkdirAll(dir, 0755)
			if err := writeSnapshot(filepath.Join(dir, fmtWidth("dm-background", width)), a, width, 780); err != nil {
				t.Fatal(err)
			}
		}
	}
	a.panel = "tasks"
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Key(0, ui.KeyEscape)
	if a.dm.toast != nil || a.panel != "tasks" {
		t.Fatal("Escape closed underlying panel")
	}
	// Replayed and silent changes must not regenerate a toast.
	a.dmChanged(cv, 2, false)
	if a.dm.toast != nil {
		t.Fatal("duplicate event notified")
	}
	cv.Incoming = 4
	cv.Version = 3
	cv.LastSeq = 4
	a.dmChanged(cv, 3, true)
	if a.dm.toast != nil {
		t.Fatal("silent update notified")
	}
	cv.Incoming = 5
	cv.Version = 4
	cv.LastSeq = 5
	a.dmChanged(cv, 4, false)
	tt.Frame()
	click(t, tt, "查看私信")
	if a.panel != "dm" || a.dm.selected != cv.ID || a.dm.toast != nil {
		t.Fatal("background notice did not open its conversation")
	}
	a.dm.messages = []dmMessage{{Seq: 1, Text: "private"}}
	hidden := cv
	hidden.Hidden = true
	hidden.ReadSeq = 5
	hidden.ReadIncoming = 5
	a.dmChanged(hidden, 5, true)
	if a.dm.toast != nil || len(a.dm.messages) != 0 || a.dmUnread() != 0 {
		t.Fatal("hide retained preview or unread")
	}
	a.dmChanged(cv, 4, true) // old HTTP list returns after hide
	a.dmChanged(cv, 0, true) // history has no inbox revision
	if !a.dmSelected().Hidden || a.dmSelected().ReadSeq != 5 {
		t.Fatal("stale HTTP undid hide/read")
	}
	a.closeAccountFeatures()
	if a.dm.toast != nil || len(a.dm.conversations) != 0 {
		t.Fatal("logout retained private state")
	}
}

func TestDMBackgroundConnectRetryAndExpiry(t *testing.T) {
	var sockets atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/dm/config" {
			json.NewEncoder(w).Encode(dmResponse{Enabled: true, Mode: "on"})
			return
		}
		if r.URL.Path == "/api/dm/conversations" {
			json.NewEncoder(w).Encode(dmResponse{})
			return
		}
		websocket.Handler(func(ws *websocket.Conn) {
			var auth map[string]string
			if websocket.JSON.Receive(ws, &auth) != nil {
				return
			}
			number := sockets.Add(1)
			websocket.JSON.Send(ws, map[string]any{"type": "dm:ready", "mode": "on", "user": roomProfile{ID: "sekai:self", Authenticated: true}, "expiresAt": time.Now().Add(5 * time.Minute).UnixMilli()})
			if number == 1 {
				return
			}
			var ignore any
			websocket.JSON.Receive(ws, &ignore)
		}).ServeHTTP(w, r)
	}))
	defer server.Close()
	a := newDevDesktop()
	defer a.closeAccountFeatures()
	s := dmTestSession(server.URL, "sekai:self")
	a.oauth = s.oauth
	a.serverURL = s.server
	a.bindAccountFeatures(serverUser{ID: "sekai:self", Authenticated: true})
	if a.dm.watch == nil || a.panel != "chat" {
		t.Fatal("authenticated binding did not start background DM")
	}
	watch := a.dm.watch
	a.bindAccountFeatures(serverUser{ID: "sekai:self", Authenticated: true})
	if a.dm.watch != watch {
		t.Fatal("lease renewal recreated watch")
	}
	tt := ui.NewTester(a.view, 1200, 780)
	deadline := time.Now().Add(3 * time.Second)
	for a.dm.retryAt.IsZero() && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if a.dm.retryAt.IsZero() {
		t.Fatal("disconnect did not schedule retry")
	}
	a.dm.retryAt = time.Now().Add(-time.Second)
	for (!a.dm.ready || sockets.Load() < 2) && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if !a.dm.ready || sockets.Load() != 2 {
		t.Fatal("background reconnection failed")
	}
	for attempt, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 30 * time.Second, 30 * time.Second} {
		if dmRetryDelay(attempt) != want {
			t.Fatal("unbounded retry delay")
		}
	}
	a.dm.expiresAt = time.Now().Add(-time.Second).UnixMilli()
	tt.Frame()
	if a.pass != nil || a.dm.auth != nil || !a.loginOpen {
		t.Fatal("expired DM lease retained private account")
	}
}

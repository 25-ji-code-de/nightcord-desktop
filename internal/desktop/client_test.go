package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func awaitEvent(t *testing.T, n *chatClient, predicate func(serverEvent) bool) serverEvent {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case e, ok := <-n.events:
			if !ok {
				t.Fatal("event stream closed")
			}
			if predicate(e) {
				return e
			}
		case <-timer.C:
			t.Fatal("timed out waiting for protocol event")
		}
	}
}
func TestGuestProtocolReconnectAndCancellation(t *testing.T) {
	var sessions, connections atomic.Int32
	var sawCookie atomic.Bool
	var fixtureErr atomic.Value
	mux := http.NewServeMux()
	mux.HandleFunc("/api/guest/session", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Origin") != "https://nightcord.de5.net" {
			fixtureErr.Store("wrong guest request")
		}
		if sessions.Add(1) > 1 {
			if cookie, err := r.Cookie("guest"); err == nil && cookie.Value == "fixture-secret" {
				sawCookie.Store(true)
			}
		}
		http.SetCookie(w, &http.Cookie{Name: "guest", Value: "fixture-secret", Path: "/", HttpOnly: true, Expires: time.Now().Add(time.Hour)})
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"guest:local"}`))
	})
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		connections.Add(1)
		if _, err := ws.Request().Cookie("guest"); err != nil {
			fixtureErr.Store("websocket lost guest cookie")
			return
		}
		var hello map[string]any
		if websocket.JSON.Receive(ws, &hello) != nil {
			return
		}
		if hello["name"] != "雪" || hello["isMobile"] != false {
			fixtureErr.Store("wrong handshake")
		}
		user := serverUser{ID: "guest:local", Name: "雪"}
		websocket.JSON.Send(ws, serverEvent{Type: "session", User: user})
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		for {
			var frame map[string]string
			if websocket.JSON.Receive(ws, &frame) != nil {
				return
			}
			if frame["message"] == "reconnect" {
				return
			}
			if frame["message"] == "limited" {
				websocket.JSON.Send(ws, serverEvent{Error: "稍后再试", Code: "rate_limited"})
				continue
			}
			websocket.JSON.Send(ws, serverEvent{User: user, Message: frame["message"], Timestamp: 1234})
		}
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	n, err := newChatClient(server.URL, "https://nightcord.de5.net", "雪", "local", "")
	if err != nil {
		t.Fatal(err)
	}
	n.retryDelay = 5 * time.Millisecond
	n.start()
	defer n.close()
	if err = n.send("early"); err == nil {
		t.Fatal("send before ready accepted")
	}
	awaitEvent(t, n, func(e serverEvent) bool { return e.Ready })
	if err = n.send("limited"); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, n, func(e serverEvent) bool { return e.Code == "rate_limited" })
	if err = n.send("消息 😂"); err != nil {
		t.Fatal(err)
	}
	e := awaitEvent(t, n, func(e serverEvent) bool { return e.Message != "" })
	if e.Message != "消息 😂" || e.User.ID != "guest:local" {
		t.Fatalf("bad echo: %+v", e)
	}
	if err = n.send("reconnect"); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, n, func(e serverEvent) bool { return e.Ready })
	if !sawCookie.Load() || connections.Load() != 2 {
		t.Fatal("reconnect did not preserve guest identity")
	}
	n.close()
	select {
	case <-n.done:
	case <-time.After(time.Second):
		t.Fatal("client did not shut down")
	}
	if err := fixtureErr.Load(); err != nil {
		t.Fatal(err)
	}
}
func TestSessionErrorsAndSendAcknowledgement(t *testing.T) {
	a := newDesktop()
	a.live = true
	a.messages = nil
	a.receive(serverEvent{Type: "session", User: serverUser{ID: "guest:me", Name: "K"}})
	a.receive(serverEvent{Ready: true})
	a.draft = "  你好  "
	a.sending = true
	a.pendingDraft = a.draft
	a.pendingMessage = "你好"
	a.receive(serverEvent{User: serverUser{ID: "guest:other", Name: "K"}, Message: "你好", Timestamp: 100})
	if !a.sending || a.draft == "" {
		t.Fatal("same nickname acknowledged another user's message")
	}
	a.receive(serverEvent{User: serverUser{ID: "guest:me", Name: "K"}, Message: "你好", Timestamp: 101})
	if a.sending || a.draft != "" {
		t.Fatal("server echo did not clear the whitespace-padded draft")
	}
	a.sending = true
	a.draft = "继续"
	a.receive(serverEvent{Error: "发送太快", Code: "rate_limited"})
	if !a.connected || a.sending || a.draft != "继续" {
		t.Fatal("message rejection damaged connection/draft")
	}
	a.sending = true
	a.pendingDraft = "旧草稿"
	a.pendingMessage = "旧草稿"
	a.draft = "编辑后的草稿"
	a.receive(serverEvent{User: serverUser{ID: "guest:me", Name: "K"}, Message: "旧草稿", Timestamp: 102})
	if a.draft != "编辑后的草稿" {
		t.Fatal("late echo erased a newer draft")
	}
	a.receive(serverEvent{Type: "connection-error", Error: "closed"})
	if a.connected {
		t.Fatal("transport closure ignored")
	}
}
func TestMessageLimits(t *testing.T) {
	n, err := newChatClient("http://127.0.0.1:1", "https://nightcord.de5.net", strings.Repeat("😂", 17), "local", "")
	if err == nil {
		n.close()
		t.Fatal("UTF-16 nickname limit not enforced")
	}
	a := newDesktop()
	a.draft = strings.Repeat("😂", 129)
	if a.send(a.draft) || a.draft == "" {
		t.Fatal("oversize draft lost")
	}
}
func TestOAuthRefreshIsSerializedAndRotates(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		if r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "refresh-old" {
			t.Error("incorrect refresh grant")
		}
		calls.Add(1)
		json.NewEncoder(w).Encode(oauthTokens{AccessToken: "access-new", RefreshToken: "refresh-new", ExpiresIn: 3600})
	}))
	defer server.Close()
	s := &oauthSession{base: server.URL, clientID: "local", tokens: oauthTokens{AccessToken: "expired", RefreshToken: "refresh-old"}, http: server.Client()}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			token, err := s.access(context.Background())
			if err != nil || token != "access-new" {
				t.Error("refresh failed")
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 || s.tokens.RefreshToken != "refresh-new" {
		t.Fatal("refresh was duplicated or rotation lost")
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
)

func dmTestSession(server, id string) *passSession {
	return &passSession{server: server, oauth: &oauthSession{http: passHTTP(), expires: time.Now().Add(time.Hour), tokens: oauthTokens{AccessToken: "test"}}, profile: roomProfile{ID: id, DisplayName: id, Authenticated: true}}
}
func TestDMHTTPIdentityRedirectAndErrors(t *testing.T) {
	peer := "sekai:peer"
	id := strings.Repeat("a", 64)
	var mode string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" || r.Header.Get("Origin") != "https://nightcord.de5.net" {
			t.Error("credential/origin missing")
		}
		if mode == "redirect" {
			http.Redirect(w, r, "https://example.invalid", 307)
			return
		}
		if mode == "refused" {
			w.WriteHeader(403)
			json.NewEncoder(w).Encode(map[string]string{"code": "recipient_refused"})
			return
		}
		owner := "sekai:self"
		if mode == "wrong" {
			owner = peer
		}
		json.NewEncoder(w).Encode(dmResponse{Conversation: &dmConversation{ID: id, OwnerID: owner, Peer: roomProfile{ID: peer}}})
	}))
	defer server.Close()
	s := dmTestSession(server.URL, "sekai:self")
	if _, err := dmRequest(context.Background(), s, "https://nightcord.de5.net", "GET", dmPath(id, ""), nil); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"wrong", "redirect", "refused"} {
		mode = value
		if _, err := dmRequest(context.Background(), s, "https://nightcord.de5.net", "GET", dmPath(id, ""), nil); err == nil {
			t.Fatal(value)
		}
	}
}
func TestDMUIIsolationRetryAndLiteralText(t *testing.T) {
	for _, size := range [][2]int{{760, 540}, {1200, 780}} {
		a := newDevDesktop()
		s := dmTestSession("http://127.0.0.1:1", "sekai:self")
		a.pass = s
		id := strings.Repeat("b", 64)
		other := strings.Repeat("c", 64)
		a.dm = dmState{auth: s, ready: true, mode: "on", selected: id, drafts: map[string]*dmDraft{id: {Text: "private", ClientID: "retry-12345678900"}}, conversations: []dmConversation{{ID: id, OwnerID: s.profile.ID, Peer: roomProfile{ID: "sekai:peer", DisplayName: "Peer"}, State: "accepted"}}}
		a.panel = "dm"
		a.draft = "public draft"
		a.dm.messages = []dmMessage{{Seq: 1, SenderID: "sekai:peer", Text: "**literal** <script> 私信", Timestamp: time.Now().UnixMilli()}}
		tt := ui.NewTester(a.view, size[0], size[1])
		tt.Advance(100 * time.Millisecond)
		if !tt.HasText("**literal** <script> 私信") || !tt.HasText("重试发送") {
			t.Fatal("literal private body/retry UI")
		}
		click(t, tt, "复制私信 1")
		if tt.Clipboard() != "**literal** <script> 私信" {
			t.Fatal("private copy")
		}
		a.mergeDM([]dmMessage{{Seq: 2, SenderID: "sekai:peer", ClientID: "retry-12345678900", Text: "private"}})
		if a.dmDraft().Text == "" {
			t.Fatal("peer echo cleared draft")
		}
		a.mergeDM([]dmMessage{{Seq: 3, SenderID: s.profile.ID, ClientID: "retry-12345678900", Text: "private"}})
		if a.dmDraft().Text != "" || a.draft != "public draft" {
			t.Fatal("server confirmation/public isolation")
		}
		a.dmDraft().Text = "keep private"
		a.dm.selected = other
		a.dmDraft().Text = "other private"
		a.dm.selected = id
		if a.dmDraft().Text != "keep private" {
			t.Fatal("cross conversation draft")
		}
		a.dm.conversations[0].Hidden = true
		tt.Frame()
		if tt.HasText("**literal** <script> 私信") || !tt.HasText("会话已隐藏") {
			t.Fatal("hidden conversation exposed body")
		}
		a.closeDM()
		tt.Frame()
		if a.dm.auth != nil || len(a.dm.messages) != 0 || len(a.dm.drafts) != 0 {
			t.Fatal("account reset")
		}
	}
}
func dmLogin(t *testing.T, who string) *passSession {
	t.Helper()
	issuer, base := os.Getenv("NIGHTCORD_PASS_TEST_URL"), os.Getenv("NIGHTCORD_BACKEND_TEST_URL")
	for _, raw := range []string{issuer, base} {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "localhost") {
			t.Fatal("test requires loopback")
		}
	}
	f, err := newOAuthFlow(issuer, "nightcord_desktop", "net.de5.nightcord.desktop:/oauth/callback")
	if err != nil {
		t.Fatal(err)
	}
	defer f.close()
	u, _ := url.Parse(f.authorizeURL())
	form := u.Query()
	form.Set("action", "allow")
	req, _ := http.NewRequest("POST", issuer+"/oauth/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Cookie", "auth_session="+who)
	res, err := passHTTP().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 302 {
		t.Fatal("authorize", res.StatusCode)
	}
	if err := f.acceptURL(res.Header.Get("Location")); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Real authorization-code exchange; the cross-platform fixture keeps its
	// grant in memory. Windows credential persistence has its own native tests.
	callback := <-f.result
	if callback.err != nil {
		t.Fatal(callback.err)
	}
	tokens, err := exchangeToken(ctx, passHTTP(), issuer+"/oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {f.clientID}, "redirect_uri": {f.redirect}, "code": {callback.code}, "code_verifier": {f.verifier},
	})
	if err != nil {
		t.Fatal(err)
	}
	account := &oauthSession{base: issuer, clientID: f.clientID, http: passHTTP(), tokens: tokens, expires: time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second)}
	t.Cleanup(func() { tokens, _ := account.forget(context.Background()); account.revoke(tokens) })
	client, err := newChatClient(base, accountOrigin, "", "native-ui", account.tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	client.refreshToken = account.access
	client.start()
	defer client.close()
	var profile roomProfile
	for profile.ID == "" {
		select {
		case e := <-client.events:
			if e.Error != "" {
				t.Fatal(e.Error)
			}
			if e.Type == "session" {
				profile = roomProfile{ID: e.User.ID, DisplayName: e.User.Name, Authenticated: e.User.Authenticated}
			}
		case <-ctx.Done():
			t.Fatal("account identity timeout")
		}
	}
	s := &passSession{server: base, oauth: account, profile: profile}
	return s
}
func dmCall(t *testing.T, s *passSession, method, path string, body any) dmResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := dmRequest(ctx, s, "https://nightcord.de5.net", method, path, body)
	if err != nil {
		t.Fatal(path, err)
	}
	return r
}
func dmWait(t *testing.T, w *dmWatch, ready bool) {
	t.Helper()
	select {
	case e := <-w.events:
		if e.err != nil {
			t.Fatal(e.err)
		}
		if ready && !e.ready {
			t.Fatal("not ready")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("DM event timeout")
	}
}
func TestDMMiniflare(t *testing.T) {
	if os.Getenv("NIGHTCORD_PASS_TEST_URL") == "" {
		t.Skip("run account-backend-smoke.mjs --dm")
	}
	if os.Getenv("NIGHTCORD_DM_TEST_PHASE") == "reply" {
		b := dmLogin(t, "native-peer-session")
		list := dmCall(t, b, "GET", "/api/dm/conversations", nil)
		if len(list.Conversations) != 1 {
			t.Fatal("native conversation missing")
		}
		dmCall(t, b, "POST", dmPath(list.Conversations[0].ID, "/messages"), map[string]string{"text": "Live peer 私信", "clientMessageId": randomToken()})
		return
	}
	a, b := dmLogin(t, "native-test-session"), dmLogin(t, "native-peer-session")
	origin := "https://nightcord.de5.net"
	phase := os.Getenv("NIGHTCORD_DM_TEST_PHASE")
	if phase == "verify" {
		list := dmCall(t, b, "GET", "/api/dm/conversations", nil)
		if len(list.Conversations) != 1 {
			t.Fatal("native conversation missing")
		}
		r := dmCall(t, b, "GET", dmPath(list.Conversations[0].ID, "/messages"), nil)
		if len(r.Messages) != 3 || r.Messages[1].SenderID != a.profile.ID || r.Messages[1].Text != "Native private 日本語" || r.Conversation.State != "accepted" || r.Messages[2].Text != "Live peer 私信" {
			t.Fatal("native private send/accept missing")
		}
		return
	}

	w := watchDM(a, origin)
	defer func() { w.cancel(); <-w.done }()
	dmWait(t, w, true)
	r := dmCall(t, b, "POST", "/api/dm/conversations", map[string]string{"peerId": a.profile.ID, "sourceRoom": "native-ui"})
	id := r.Conversation.ID
	messageID := randomToken()
	body := map[string]string{"kind": "text", "text": "Desktop DM request", "clientMessageId": messageID}
	sent := dmCall(t, b, "POST", dmPath(id, "/messages"), body)
	if sent.Message.Seq != 1 || sent.Conversation.State != "pending" {
		t.Fatal("first request")
	}
	if phase == "seed" {
		return
	}
	dmWait(t, w, false)
	if _, err := dmRequest(context.Background(), b, origin, "POST", dmPath(id, "/messages"), map[string]string{"text": "blocked", "clientMessageId": randomToken()}); err == nil {
		t.Fatal("pending request allowed second message")
	}
	dmCall(t, a, "POST", dmPath(id, "/accept"), map[string]any{})
	again := dmCall(t, b, "POST", dmPath(id, "/messages"), body)
	if again.Message.Seq != 1 {
		t.Fatal("retry duplicated message")
	}
	dmCall(t, a, "POST", dmPath(id, "/messages"), map[string]any{"kind": "sticker", "text": "knd/你好", "replyTo": 1, "clientMessageId": randomToken()})
	history := dmCall(t, b, "GET", dmPath(id, "/messages?after=1"), nil)
	if len(history.Messages) != 1 || history.Messages[0].Seq != 2 || history.Messages[0].ReplyTo != 1 || history.Messages[0].Kind != "sticker" || history.Messages[0].Text != "knd/你好" {
		t.Fatal("forward history")
	}
	older := dmCall(t, a, "GET", dmPath(id, "/messages?before=2"), nil)
	if len(older.Messages) != 1 || older.Messages[0].Seq != 1 {
		t.Fatal("older history")
	}
	read := dmCall(t, a, "POST", dmPath(id, "/read"), map[string]int{"seq": 2})
	if read.Conversation.Unread != 0 || read.Conversation.ReadSeq != 2 {
		t.Fatal("read marker")
	}
	dmCall(t, a, "POST", dmPath(id, "/hide"), map[string]bool{"hidden": true})
	dmCall(t, a, "POST", dmPath(id, "/refuse"), map[string]bool{"refuseIncoming": true})
	if _, err := dmRequest(context.Background(), b, origin, "POST", dmPath(id, "/messages"), map[string]string{"text": "blocked", "clientMessageId": randomToken()}); err == nil {
		t.Fatal("refusal bypass")
	}
	if r := dmCall(t, b, "POST", dmPath(id, "/messages"), body); r.Message.Seq != 1 {
		t.Fatal("refused idempotent retry")
	}
	third := dmLogin(t, "native-other-session")
	if _, err := dmRequest(context.Background(), third, origin, "GET", dmPath(id, "/messages"), nil); err == nil {
		t.Fatal("third party read")
	}
	list := dmCall(t, a, "GET", "/api/dm/conversations", nil)
	if len(list.Conversations) != 1 || !list.Conversations[0].Hidden || !list.Conversations[0].RefuseIncoming {
		t.Fatal("private preferences")
	}
}

func TestDMPaginationCancellationAndRetry(t *testing.T) {
	id, second := strings.Repeat("d", 64), strings.Repeat("e", 64)
	requests := make(chan map[string]string, 4)
	started := make(chan struct{})
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/dm/conversations" {
			if r.URL.Query().Get("cursor") == "" {
				json.NewEncoder(w).Encode(dmResponse{Conversations: []dmConversation{{ID: id, OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer"}}}, Next: id})
			} else {
				json.NewEncoder(w).Encode(dmResponse{Conversations: []dmConversation{{ID: second, OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:other"}}}})
			}
			return
		}
		if r.Method == "POST" {
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			requests <- body
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(map[string]string{"code": "dm_unavailable"})
			return
		}
		close(started)
		<-r.Context().Done()
		close(canceled)
	}))
	defer server.Close()
	a := newDevDesktop()
	s := dmTestSession(server.URL, "sekai:self")
	a.pass = s
	a.dm = dmState{auth: s, origin: "https://nightcord.de5.net", ready: true, mode: "on", drafts: map[string]*dmDraft{}}
	a.dmDo("refresh", "", "", nil)
	job := a.dm.job
	select {
	case r := <-job.result:
		if r.err != nil || len(r.conversations) != 2 {
			t.Fatal("list pagination", r.err)
		}
		a.dm.conversations = r.conversations
	case <-time.After(time.Second):
		t.Fatal("list timeout")
	}
	job.cancel()
	a.dm.job = nil
	a.dm.selected = id
	a.dm.conversations[0].State = "accepted"
	a.dmDraft().Text = "uncertain 日本語"
	a.dmSend()
	first := a.dm.job
	body := <-requests
	r := <-first.result
	if r.err == nil || a.dmDraft().Text == "" || a.dmDraft().ClientID == "" {
		t.Fatal("failed send lost draft")
	}
	first.cancel()
	a.dm.job = nil
	a.dmSend()
	retry := <-requests
	if body["clientMessageId"] != retry["clientMessageId"] || body["text"] != retry["text"] {
		t.Fatal("retry changed operation")
	}
	<-a.dm.job.result
	a.dm.job.cancel()
	a.dm.job = nil
	a.dmDo("history", id, "", nil)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("history not started")
	}
	old := a.dm.job
	a.closeDM()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("logout did not cancel HTTP")
	}
	select {
	case <-old.result:
	case <-time.After(time.Second):
		t.Fatal("worker did not finish")
	}
	if a.dm.selected != "" || a.dm.auth != nil {
		t.Fatal("late response changed account")
	}
}

func TestDMWatchIdentityAndCancel(t *testing.T) {
	for _, wrong := range []bool{false, true} {
		disconnected := make(chan struct{})
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/api/dm/config" {
				json.NewEncoder(w).Encode(dmResponse{Enabled: true, Mode: "on"})
				return
			}
			websocket.Handler(func(ws *websocket.Conn) {
				defer close(disconnected)
				var hello map[string]string
				if websocket.JSON.Receive(ws, &hello) != nil {
					return
				}
				if hello["type"] != "auth" || hello["accessToken"] != "test" || r.URL.Query().Get("account") != "sekai:self" {
					t.Error("DM auth handshake")
				}
				id := "sekai:self"
				if wrong {
					id = "sekai:other"
				}
				websocket.JSON.Send(ws, map[string]any{"type": "dm:ready", "user": roomProfile{ID: id, Authenticated: true}, "expiresAt": time.Now().Add(5 * time.Minute).UnixMilli(), "mode": "read-only"})
				var ignored any
				websocket.JSON.Receive(ws, &ignored)
			}).ServeHTTP(w, r)
		}))
		s := dmTestSession(server.URL, "sekai:self")
		watch := watchDM(s, "https://nightcord.de5.net")
		select {
		case n := <-watch.events:
			if wrong && n.err == nil {
				t.Error("wrong identity accepted")
			}
			if !wrong && (!n.ready || n.mode != "read-only") {
				t.Error("ready/mode")
			}
		case <-time.After(time.Second):
			t.Fatal("watch missing event")
		}
		watch.cancel()
		select {
		case <-watch.done:
		case <-time.After(time.Second):
			t.Fatal("watch did not cancel")
		}
		select {
		case <-disconnected:
		case <-time.After(time.Second):
			t.Fatal("socket remained open")
		}
		server.Close()
	}
}

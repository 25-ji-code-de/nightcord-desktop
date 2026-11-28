package desktop

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func roomsCall(t *testing.T, s *passSession, method, path string, body any) roomsResponse {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	r, err := roomsRequest(ctx, s, "https://nightcord.de5.net", method, path, body)
	if err != nil {
		t.Fatal(path, err)
	}
	return r
}
func TestRoomsHTTPBoundariesAndPagination(t *testing.T) {
	id := "r_" + strings.Repeat("a", 32)
	other := "r_" + strings.Repeat("b", 32)
	mode := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" || r.Header.Get("Origin") != "https://nightcord.de5.net" {
			t.Error("auth/origin")
		}
		if mode == "redirect" {
			http.Redirect(w, r, "https://example.invalid", 307)
			return
		}
		if mode == "wrong" {
			json.NewEncoder(w).Encode(roomsResponse{Room: &managedRoom{ID: other, OwnerID: "sekai:other"}, Role: "owner"})
			return
		}
		if mode == "sync" {
			w.WriteHeader(202)
			json.NewEncoder(w).Encode(roomsResponse{Room: &managedRoom{ID: id, OwnerID: "sekai:self"}, Role: "owner"})
			return
		}
		if r.URL.Query().Get("cursor") == "" {
			json.NewEncoder(w).Encode(roomsResponse{Rooms: []managedRoom{{ID: id}}, Cursor: id})
		} else {
			json.NewEncoder(w).Encode(roomsResponse{Rooms: []managedRoom{{ID: other}}})
		}
	}))
	defer server.Close()
	s := dmTestSession(server.URL, "sekai:self")
	rows, err := roomPages(context.Background(), s, "https://nightcord.de5.net", "/api/me/rooms")
	if err != nil || len(rows) != 2 {
		t.Fatal("pagination", err)
	}
	mode = "sync"
	r := roomsCall(t, s, "PATCH", managedPath(id, ""), map[string]string{"name": "new"})
	if !r.Syncing {
		t.Fatal("202 reported as fully applied")
	}
	for _, m := range []string{"wrong", "redirect"} {
		mode = m
		if _, err := roomsRequest(context.Background(), s, "https://nightcord.de5.net", "GET", managedPath(id, ""), nil); err == nil {
			t.Fatal(m)
		}
	}
	for _, bad := range []string{"https://example.invalid/api/rooms", "//example.invalid/api/rooms", "/api/room/test", "/api/rooms#secret"} {
		if _, err := roomsRequest(context.Background(), s, "", "GET", bad, nil); err == nil {
			t.Fatal("bad path")
		}
	}
	if validateRoomSettings(roomSettings{Name: "test", Discoverability: "listed", JoinPolicy: "invite"}) == nil {
		t.Fatal("listed invite policy")
	}
	if validateRoomSettings(roomSettings{Name: strings.Repeat("😂", 31), Discoverability: "unlisted", JoinPolicy: "open"}) == nil {
		t.Fatal("UTF16 name bound")
	}
}
func TestRoomsCreateRetryCancelAndAccountIsolation(t *testing.T) {
	calls := make(chan roomCreation, 2)
	started := make(chan struct{})
	canceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "POST" {
			var body roomCreation
			json.NewDecoder(r.Body).Decode(&body)
			calls <- body
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(map[string]string{"code": "service_unavailable"})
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
	a.rooms = roomsState{auth: s, origin: "https://nightcord.de5.net", config: roomsResponse{Mode: "on", Create: true}, form: roomSettings{Name: "retry", Discoverability: "unlisted", JoinPolicy: "open"}}
	a.roomsCreate()
	first := <-calls
	r := <-a.rooms.job.result
	if r.err == nil {
		t.Fatal("failure ignored")
	}
	a.rooms.job.cancel()
	a.rooms.job = nil
	a.rooms.form.Name = "edited behind locked control"
	a.roomsCreate()
	second := <-calls
	<-a.rooms.job.result
	a.rooms.job.cancel()
	a.rooms.job = nil
	if first != second || first.RequestID == "" {
		t.Fatal("creation retry changed identity/payload")
	}
	a.roomsDo("get", "r_"+strings.Repeat("a", 32), nil)
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("request not started")
	}
	job := a.rooms.job
	a.closeRooms()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("HTTP did not cancel")
	}
	select {
	case <-job.result:
	case <-time.After(time.Second):
		t.Fatal("worker still running")
	}
	if a.rooms.auth != nil || a.rooms.creation != nil || a.rooms.generatedSecret != "" {
		t.Fatal("account data retained")
	}
}
func TestRoomsNativeControlsAndSyncState(t *testing.T) {
	id := "r_" + strings.Repeat("c", 32)
	for _, size := range [][2]int{{760, 540}, {1200, 780}} {
		a := newDevDesktop()
		s := dmTestSession("http://127.0.0.1:1", "sekai:self")
		a.pass = s
		a.panel = "rooms"
		a.draft = "public draft"
		a.rooms = roomsState{auth: s, config: roomsResponse{Mode: "on", Create: true, Discovery: true}, screen: "create", form: roomSettings{Name: "原生房间", Discoverability: "unlisted", JoinPolicy: "open"}}
		tt := ui.NewTester(a.view, size[0], size[1])
		click(t, tt, "仅限邀请")
		if a.rooms.form.JoinPolicy != "invite" || a.draft != "public draft" {
			t.Fatal("policy/draft isolation")
		}
		a.rooms.screen = "detail"
		a.rooms.current = &managedRoom{ID: id, Name: "Private room", OwnerID: s.profile.ID, Status: "active"}
		a.rooms.role = "owner"
		a.rooms.syncing = true
		tt.Frame()
		if !tt.HasText("用户房同步中") || !tt.HasText("保存房间资料") {
			t.Fatal("owner/sync UI")
		}
		a.rooms.role = "member"
		tt.Frame()
		if tt.HasText("保存房间资料") || !tt.HasText("退出此房间") {
			t.Fatal("member controls")
		}
		// Permission can be removed after the detail screen was loaded.
		a.rooms.joinID = id + " " + strings.Repeat("f", 64)
		a.rooms.joinSecret = strings.Repeat("f", 64)
		a.rooms.generatedSecret = strings.Repeat("e", 64)
		job := &roomsJob{cancel: func() {}, result: make(chan roomsResult, 1)}
		job.result <- roomsResult{err: &roomsError{Status: 403, Code: "owner_required"}}
		a.rooms.job = job
		tt.Frame()
		if a.rooms.current != nil || a.rooms.joinID != "" || a.rooms.joinSecret != "" || a.rooms.generatedSecret != "" || a.rooms.form.Name != "" || tt.HasText("Private room") {
			t.Fatal("revoked permissions retained private details")
		}
		a.closeRooms()
		a.pass = nil
		tt.Frame()
		if !tt.HasText("登录后管理用户房") || tt.HasText("Private room") {
			t.Fatal("logout details leaked")
		}
	}
}
func TestRoomsMiniflare(t *testing.T) {
	if os.Getenv("NIGHTCORD_PASS_TEST_URL") == "" {
		t.Skip("run account-backend-smoke.mjs --rooms")
	}
	a := dmLogin(t, "native-test-session")
	phase := os.Getenv("NIGHTCORD_ROOMS_TEST_PHASE")
	if phase == "verify" {
		mine := roomsCall(t, a, "GET", "/api/me/rooms", nil)
		if len(mine.Rooms) != 1 {
			t.Fatal("native create missing")
		}
		detail := roomsCall(t, a, "GET", managedPath(mine.Rooms[0].ID, ""), nil)
		if detail.Room.Name != "Native managed edited" || detail.Room.JoinPolicy != "invite" || detail.Role != "owner" {
			t.Fatal("native edit missing")
		}
		invites := roomsCall(t, a, "GET", managedPath(detail.Room.ID, "/invites"), nil)
		if len(invites.Invites) != 1 {
			t.Fatal("native invite missing")
		}
		return
	}
	b := dmLogin(t, "native-peer-session")
	other := dmLogin(t, "native-other-session")
	config := roomsCall(t, a, "GET", "/api/rooms/config", nil)
	if config.Mode != "on" || !config.Create {
		t.Fatal("config")
	}
	request := roomCreation{roomSettings: roomSettings{Name: "Native managed", Description: "source integration", Discoverability: "listed", JoinPolicy: "open"}, RequestID: randomToken()}
	created := roomsCall(t, a, "POST", "/api/rooms", request)
	id := created.Room.ID
	retry := roomsCall(t, a, "POST", "/api/rooms", request)
	if retry.Room.ID != id {
		t.Fatal("duplicate create")
	}
	request.Name = "conflict"
	if _, err := roomsRequest(context.Background(), a, "https://nightcord.de5.net", "POST", "/api/rooms", request); err == nil {
		t.Fatal("request ID conflict accepted")
	}
	listing := roomsCall(t, b, "GET", "/api/rooms", nil)
	if len(listing.Rooms) != 1 {
		t.Fatal("discovery")
	}
	joined := roomsCall(t, b, "POST", managedPath(id, "/join"), map[string]any{})
	if joined.Role != "member" {
		t.Fatal("join")
	}
	if _, err := roomsRequest(context.Background(), b, "https://nightcord.de5.net", "PATCH", managedPath(id, ""), map[string]string{"name": "unauthorized"}); err == nil {
		t.Fatal("member edited room")
	}
	members := roomsCall(t, a, "GET", managedPath(id, "/members"), nil)
	if len(members.Members) != 2 {
		t.Fatal("members")
	}
	roomsCall(t, a, "PATCH", managedPath(id, ""), roomSettings{Name: "Invite room", Discoverability: "unlisted", JoinPolicy: "invite"})
	if _, err := roomsRequest(context.Background(), other, "https://nightcord.de5.net", "GET", managedPath(id, ""), nil); err == nil {
		t.Fatal("private metadata disclosed")
	}
	invitation := roomsCall(t, a, "POST", managedPath(id, "/invites"), map[string]int{"maxUses": 3, "expiresIn": 7200})
	if !roomSecret.MatchString(invitation.Secret) {
		t.Fatal("secret")
	}
	linkID, linkSecret, err := parseRoomInvite(roomInviteLink(id, invitation.Secret))
	if err != nil || linkID != id {
		t.Fatal("generated link cannot be imported")
	}
	roomsCall(t, other, "POST", managedPath(linkID, "/invites/preview"), map[string]string{"secret": linkSecret})
	beforeAccept := roomsCall(t, a, "GET", managedPath(id, "/invites"), nil)
	if len(beforeAccept.Invites) != 1 || beforeAccept.Invites[0].Uses != 0 || beforeAccept.Invites[0].MaxUses != 3 || beforeAccept.Invites[0].ExpiresAt > time.Now().Add(2*time.Hour+time.Minute).UnixMilli() {
		t.Fatal("preview consumed invitation or ignored parameters")
	}
	accepted := roomsCall(t, other, "POST", managedPath(id, "/invites/accept"), map[string]string{"secret": invitation.Secret})
	if accepted.Role != "member" {
		t.Fatal("invite acceptance")
	}
	roomsCall(t, other, "POST", managedPath(id, "/invites/accept"), map[string]string{"secret": invitation.Secret})
	active := roomsCall(t, a, "GET", managedPath(id, "/invites"), nil)
	if active.Invites[0].Uses != 1 {
		t.Fatal("invite replay consumed twice")
	}
	time.Sleep(5100 * time.Millisecond) // Respect the real control rate limiter.
	roomsCall(t, a, "POST", managedPath(id, "/invites/"+invitation.InviteID+"/revoke"), map[string]any{})
	if remaining := roomsCall(t, a, "GET", managedPath(id, "/invites"), nil); len(remaining.Invites) != 0 {
		t.Fatal("revoked invite still active")
	}
	if _, err := roomsRequest(context.Background(), b, "https://nightcord.de5.net", "POST", managedPath(id, "/invites/preview"), map[string]string{"secret": invitation.Secret}); err == nil {
		t.Fatal("revoked invite usable")
	}
	left := roomsCall(t, b, "POST", managedPath(id, "/leave"), map[string]any{})
	if left.Role != "" {
		t.Fatal("leave")
	}
	if _, err := roomsRequest(context.Background(), b, "https://nightcord.de5.net", "GET", managedPath(id, "/members"), nil); err == nil {
		t.Fatal("former member read")
	}
	if len(roomsCall(t, b, "GET", "/api/me/rooms", nil).Rooms) != 0 {
		t.Fatal("member directory stale")
	}
	// Complete the web room-management operations against the actual Worker.
	time.Sleep(5100 * time.Millisecond)
	roomsCall(t, a, "POST", managedPath(id, "/members/"+other.profile.ID+"/ban"), map[string]any{})
	if _, err := roomsRequest(context.Background(), other, accountOrigin, "GET", managedPath(id, ""), nil); err == nil {
		t.Fatal("banned member retained access")
	}
	time.Sleep(5100 * time.Millisecond)
	roomsCall(t, a, "POST", managedPath(id, "/members/"+other.profile.ID+"/unban"), map[string]any{})
	if _, err := roomsRequest(context.Background(), other, accountOrigin, "GET", managedPath(id, ""), nil); err == nil {
		t.Fatal("unban silently restored membership")
	}
	time.Sleep(5100 * time.Millisecond)
	fresh := roomsCall(t, a, "POST", managedPath(id, "/invites"), map[string]int{"maxUses": 1, "expiresIn": 86400})
	roomsCall(t, other, "POST", managedPath(id, "/invites/accept"), map[string]string{"secret": fresh.Secret})
	time.Sleep(5100 * time.Millisecond)
	transferred := roomsCall(t, a, "POST", managedPath(id, "/transfer"), map[string]string{"accountId": other.profile.ID})
	if transferred.Role != "member" || transferred.Room.OwnerID != other.profile.ID {
		t.Fatal("transfer ownership")
	}
	time.Sleep(5100 * time.Millisecond)
	if _, err := roomsRequest(context.Background(), a, accountOrigin, "POST", managedPath(id, "/archive"), map[string]any{}); err == nil {
		t.Fatal("former owner archived room")
	} else if failure, ok := err.(*roomsError); !ok || failure.Code != "owner_required" {
		t.Fatal("expected permission denial", err)
	}
	roomsCall(t, other, "POST", managedPath(id, "/members/"+a.profile.ID+"/remove"), map[string]any{})
	archived := roomsCall(t, other, "POST", managedPath(id, "/archive"), map[string]any{})
	if archived.Room.Status != "archived" {
		t.Fatal("archive did not persist")
	}

}

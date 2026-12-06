package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func socialPeer() roomProfile {
	return roomProfile{ID: "sekai:bob", DisplayName: "遥", Username: "haru", Bio: "慢慢认识，也很好。", Authenticated: true}
}
func waitFriends(t *testing.T, a *desktop) {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for a.friends.job != nil && time.Now().Before(end) {
		a.pollFriends(nil)
		time.Sleep(time.Millisecond)
	}
	if a.friends.job != nil {
		t.Fatal("friend job did not complete")
	}
}
func TestFriendsHTTPPublicErrorsAndCancellation(t *testing.T) {
	for _, status := range []int{200, 401, 429, 500, 307} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "" {
					t.Error("public profile sent credentials")
				}
				if r.Header.Get("Cache-Control") != "no-store" || r.Header.Get("Origin") != accountOrigin {
					t.Error("missing request policy")
				}
				w.Header().Set("Location", "https://example.invalid")
				w.WriteHeader(status)
				if status == 200 {
					json.NewEncoder(w).Encode(friendsResponse{Profile: ptrProfile(socialPeer())})
				} else {
					json.NewEncoder(w).Encode(map[string]string{"code": "rate_limited"})
				}
			}))
			defer server.Close()
			_, err := friendsRequest(context.Background(), nil, server.URL, "/api/social/profile?id=sekai%3Abob", nil, true)
			if (err == nil) != (status == 200) {
				t.Fatal(status, err)
			}
			if status == 401 && !errors.Is(err, errLoginExpired) {
				t.Fatal(err)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := friendsRequest(ctx, dmTestSession("http://127.0.0.1:1", "sekai:self"), "http://127.0.0.1:1", "/api/social/friends", nil, false)
	if !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation not preserved", err)
	}
}
func ptrProfile(p roomProfile) *roomProfile { return &p }
func TestFriendsWorkflowPaginationActionsAndSharedProfile(t *testing.T) {
	var registered, lists, actions atomic.Int32
	state := "incoming"
	requestID := "request-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/social/profile" && r.Header.Get("Authorization") != "Bearer test" {
			t.Error("authenticated request missing token")
		}
		p := friendPerson{Profile: socialPeer(), State: state, RequestID: requestID}
		out := friendsResponse{}
		switch r.URL.Path {
		case "/api/social/me":
			registered.Add(1)
			if r.Method != "POST" {
				t.Error("registration method")
			}
		case "/api/social/friends":
			if r.Method == "GET" {
				lists.Add(1)
				if r.URL.Query().Get("cursor") == "" {
					out.People = []friendPerson{p}
					out.Next = "sekai:bob"
				}
			} else {
				var body map[string]string
				json.NewDecoder(r.Body).Decode(&body)
				if body["peerId"] != p.Profile.ID || body["requestId"] != requestID {
					t.Error("request identity missing")
				}
				switch body["action"] {
				case "accept":
					state = "friends"
				case "decline", "cancel", "remove":
					state = "none"
				case "request":
					state = "outgoing"
				default:
					t.Error("unknown action")
				}
				actions.Add(1)
				out.State = state
				out.RequestID = requestID
			}
		case "/api/social/search":
			if r.URL.Query().Get("q") != "@HARU" {
				t.Error("query changed")
			}
			out.People = []friendPerson{p}
			out.More = true
		case "/api/social/profile":
			out.Profile = &p.Profile
		case "/api/social/relationship":
			out.State = state
			out.RequestID = requestID
		default:
			t.Error("unexpected path", r.URL.Path)
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer server.Close()
	a := navigationFixture()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.openFriends()
	waitFriends(t, a)
	if registered.Load() != 1 || lists.Load() != 2 || len(a.friends.people) != 1 {
		t.Fatal("registration/pagination", registered.Load(), lists.Load(), a.friends)
	}
	p := a.friends.people[0]
	for _, action := range []string{"accept", "remove", "request", "cancel", "request", "decline"} {
		a.friendsDo("action", p, action)
		waitFriends(t, a)
		if a.friends.status != "" {
			t.Fatal(a.friends.status)
		}
	}
	if actions.Load() != 6 || len(a.friends.people) != 0 {
		t.Fatal("actions not reconciled")
	}
	a.friends.query = "  @HARU  "
	a.searchFriends()
	waitFriends(t, a)
	if len(a.friends.results) != 1 || !strings.Contains(a.friends.status, "20") {
		t.Fatal("search", a.friends)
	}
	a.friends.query = profileCardLink(socialPeer())
	a.searchFriends()
	waitFriends(t, a)
	waitFriends(t, a)
	if !a.profileOpen || a.profile.name != "遥" || !a.friends.resolved {
		t.Fatal("shared profile not resolved")
	}
	if registered.Load() != 1 {
		t.Fatal("repeated registration")
	}
}
func TestFriendsStaleJobsAndAccountIsolation(t *testing.T) {
	a := navigationFixture()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.serverURL = a.pass.server
	a.ensureFriends()
	ctx, cancel := context.WithCancel(context.Background())
	old := &friendsJob{kind: "list", cancel: cancel, result: make(chan friendsResult, 1)}
	a.friends.job = old
	a.friends.people = []friendPerson{{Profile: socialPeer(), State: "incoming"}}
	a.friends.query = "secret"
	a.profileCard.open = true
	a.closeAccountFeatures()
	old.result <- friendsResult{value: friendsResponse{People: []friendPerson{{Profile: socialPeer(), State: "friends"}}}}
	a.pollFriends(nil)
	if ctx.Err() == nil || len(a.friends.people) != 0 || a.friends.query != "" || a.profileCard.open {
		t.Fatal("account retained private state")
	}
	a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
	a.ensureFriends()
	a.friends.query = "new"
	a.friends.job = &friendsJob{kind: "search", query: "old", cancel: func() {}, result: make(chan friendsResult, 1)}
	a.friends.job.result <- friendsResult{value: friendsResponse{People: []friendPerson{{Profile: socialPeer(), State: "none"}}}}
	a.pollFriends(nil)
	if len(a.friends.results) != 0 {
		t.Fatal("stale query applied")
	}
}

func TestFriendProfileRelationshipFailureAndRetry(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		t.Run(fmt.Sprintf("malformed=%v", malformed), func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/social/relationship" {
					t.Errorf("unexpected request: %s", r.URL.Path)
				}
				if calls.Add(1) == 1 {
					if !malformed {
						w.WriteHeader(http.StatusServiceUnavailable)
					}
					json.NewEncoder(w).Encode(friendsResponse{State: "unknown"})
					return
				}
				json.NewEncoder(w).Encode(friendsResponse{State: "incoming", RequestID: "request-retry"})
			}))
			defer server.Close()
			a := friendsFixture("friends")
			defer a.closeAccountFeatures()
			a.serverURL = server.URL
			a.pass = dmTestSession(server.URL, "sekai:alice")
			a.ensureFriends()
			a.friends.registered = true
			a.showSocialProfile(socialPeer())
			if validFriendState(a.friends.profile.State) {
				t.Fatal("unconfirmed relationship presented as known")
			}
			waitFriends(t, a)
			tt := ui.NewTesterWith(a.view, 760, 1600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			if a.friends.status == "" {
				t.Fatal("relationship failure was hidden")
			}
			// Render just the profile actions to distinguish the page's search tab
			// (also named 添加好友) from a command that would send a friend request.
			actions := ui.NewTester(func(c *ui.Context) { a.friendControls(c, *a.friends.profile) }, 600, 400)
			if _, ok := actions.Find("添加好友"); ok {
				t.Fatal("failed relationship lookup enabled a friend request")
			}
			click(t, tt, "重试获取好友状态")
			waitFriends(t, a)
			tt.Frame()
			if calls.Load() != 2 || a.friends.profile.State != "incoming" || a.friends.profile.RequestID != "request-retry" || a.friends.status != "" {
				t.Fatal("retry did not restore the confirmed relationship", calls.Load())
			}
			if _, ok := tt.Find("接受"); !ok {
				t.Fatal("confirmed incoming request has no accept action")
			}
		})
	}
}

func friendsFixture(state string) *desktop {
	a := navigationFixture()
	a.panel = "friends"
	a.showMembers = true
	if state != "guest" {
		a.pass = dmTestSession("http://127.0.0.1:1", "sekai:alice")
		a.pass.profile = roomProfile{ID: "sekai:alice", DisplayName: "小夜", Username: "sayo", Bio: "在 25 点，分享喜欢的音乐。", Authenticated: true}
	}
	a.ensureFriends()
	a.dmConfig = dmConfigState{server: a.serverURL, mode: "on"}
	a.messages = nil
	a.friends.registered = true
	a.friends.tab = "friends"
	p := friendPerson{Profile: socialPeer(), State: "friends", RequestID: "request-1"}
	switch state {
	case "search":
		a.friends.tab = "search"
		p.State = "none"
		a.friends.query = "@HARU"
		a.friends.results = []friendPerson{p}
		a.friends.status = "找到 1 位用户"
	case "requests":
		a.friends.tab = "requests"
		p.State = "incoming"
	}
	if state != "empty" && state != "guest" {
		a.friends.people = []friendPerson{p}
	}
	return a
}
func TestFriendsNativeNavigationAndCapture(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"friends", "requests", "search", "guest", "empty"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := friendsFixture(state)
				defer a.closeAccountFeatures()
				a.draft = "保留草稿"
				tt := ui.NewTesterWith(a.view, width, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				if !tt.HasText("好友页面") || tt.HasText("成员 Amia") {
					t.Fatal("navigation panel")
				}
				if state == "requests" && (!tt.HasText("接受") || !tt.HasText("拒绝")) {
					t.Fatal("request controls")
				}
				if state == "guest" && !tt.HasText("使用 SEKAI Pass 登录") {
					t.Fatal("guest login")
				}
				if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
					os.MkdirAll(dir, 0755)
					if err := writeSnapshot(filepath.Join(dir, fmt.Sprintf("friends-%s-%d.png", state, width)), a, width, 800); err != nil {
						t.Fatal(err)
					}
				}
				tt.Key(0, ui.KeyEscape)
				if a.panel != "chat" || a.draft != "保留草稿" {
					t.Fatal("Escape lost chat draft")
				}
			})
		}
	}
}
func TestProfileCardPNGLinkCopyAndSave(t *testing.T) {
	a := friendsFixture("friends")
	defer a.closeAccountFeatures()
	a.openProfileCard()
	tt := ui.NewTesterWith(a.view, 760, 1600, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if len(a.profileCard.png) == 0 {
		t.Fatal("card not generated")
	}
	path := filepath.Join(t.TempDir(), "card.png")
	a.fileSaves.picker = func(name string) (string, error) {
		if name != "Nightcord-个人资料卡.png" {
			t.Error(name)
		}
		return path, nil
	}
	// The bottom actions may be below the viewport; exercise the same callback with a taller window.
	tt.Frame()
	click(t, tt, "复制链接")
	if sharedProfileID(tt.Clipboard()) != "sekai:alice" {
		t.Fatal("share link", tt.Clipboard())
	}
	click(t, tt, "保存图片")
	until := time.Now().Add(3 * time.Second)
	for a.profileCard.choosing && time.Now().Before(until) {
		a.drainUpdates()
		time.Sleep(time.Millisecond)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	cfg, err := png.DecodeConfig(file)
	if err != nil || cfg.Width != 960 || cfg.Height != 1170 {
		t.Fatal(cfg, err)
	}
	if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
		os.WriteFile(filepath.Join(dir, "profile-card.png"), a.profileCard.png, 0600)
		writeSnapshot(filepath.Join(dir, "profile-card-760.png"), a, 760, 1000)
	}
	for _, invalid := range []string{"https://evil.example/?profile=sekai:alice", "https://nightcord.de5.net/?profile=guest:alice", "https://user@nightcord.de5.net/?profile=sekai:alice"} {
		if sharedProfileID(invalid) != "" {
			t.Fatal("untrusted link accepted")
		}
	}
}

func TestFriendsAcceptanceCannotBeUndoneByLateList(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "GET" {
			close(entered)
			<-release
			json.NewEncoder(w).Encode(friendsResponse{People: []friendPerson{{Profile: socialPeer(), State: "incoming", RequestID: "request-1"}}})
			return
		}
		json.NewEncoder(w).Encode(friendsResponse{State: "friends", RequestID: "request-1"})
	}))
	defer server.Close()
	a := friendsFixture("friends")
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.ensureFriends()
	a.friends.registered = true
	p := friendPerson{Profile: socialPeer(), State: "incoming", RequestID: "request-1"}
	a.friends.people = []friendPerson{p}
	a.friendsDo("list", friendPerson{}, "")
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("list not started")
	}
	old := a.friends.job
	a.friendsDo("action", p, "accept")
	waitFriends(t, a)
	close(release)
	select {
	case <-old.result:
	case <-time.After(time.Second):
		t.Fatal("old request not canceled")
	}
	a.pollFriends(nil)
	if len(a.friends.people) != 1 || a.friends.people[0].State != "friends" {
		t.Fatal("old list undid acceptance")
	}
}
func TestFriendsCrossRoomDMUsesFriendSource(t *testing.T) {
	got := make(chan map[string]string, 1)
	id := strings.Repeat("a", 64)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/dm/conversations" && r.Method == "POST" {
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			got <- body
			json.NewEncoder(w).Encode(dmResponse{Conversation: &dmConversation{ID: id, OwnerID: "sekai:alice", Peer: socialPeer(), State: "accepted"}})
			return
		}
		json.NewEncoder(w).Encode(dmResponse{Mode: "on"})
	}))
	defer server.Close()
	a := friendsFixture("friends")
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.pass = dmTestSession(server.URL, "sekai:alice")
	a.dm = dmState{auth: a.pass, origin: accountOrigin, mode: "on", ready: true}
	a.friends.auth = a.pass
	a.friends.server = server.URL
	a.roomName = "unrelated-room"
	a.draft = "public draft"
	tt := ui.NewTester(a.view, 1200, 800)
	click(t, tt, "发送私信")
	select {
	case body := <-got:
		if body["sourceType"] != "friend" || body["sourceRoom"] != "" || body["peerId"] != "sekai:bob" {
			t.Fatal(body)
		}
	case <-time.After(time.Second):
		t.Fatal("friend DM not created")
	}
	if a.panel != "dm" || a.draft != "public draft" {
		t.Fatal("friend DM lost public context")
	}
}
func TestProfileCardLatePickerAndAccountChange(t *testing.T) {
	a := friendsFixture("friends")
	defer a.closeAccountFeatures()
	a.openProfileCard()
	tt := ui.NewTester(a.view, 760, 1600)
	entered, release, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	target := filepath.Join(t.TempDir(), "untouched.png")
	os.WriteFile(target, []byte("keep"), 0600)
	a.fileSaves.picker = func(string) (string, error) { close(entered); <-release; close(returned); return target, nil }
	click(t, tt, "保存图片")
	<-entered
	a.closeAccountFeatures()
	close(release)
	<-returned
	until := time.Now().Add(time.Second)
	for len(a.updates) == 0 && time.Now().Before(until) {
		time.Sleep(time.Millisecond)
	}
	a.drainUpdates()
	data, _ := os.ReadFile(target)
	if string(data) != "keep" {
		t.Fatal("late save crossed account")
	}
}

func TestProfileCardNativeCapture(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := friendsFixture("friends")
			defer a.closeAccountFeatures()
			a.openProfileCard()
			tt := ui.NewTesterWith(a.view, width, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			r, ok := tt.Find("我的个人资料卡")
			if !ok || r.X < 0 || r.X+r.W > float32(width) || r.Y < 0 || r.Y+r.H > 800 {
				t.Fatal("card outside viewport", r)
			}
			if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
				os.MkdirAll(dir, 0755)
				if err := writeSnapshot(filepath.Join(dir, fmt.Sprintf("profile-card-%d.png", width)), a, width, 800); err != nil {
					t.Fatal(err)
				}
			}
			tt.Key(0, ui.KeyEscape)
			if a.profileCard.open || a.panel != "friends" {
				t.Fatal("Escape did not close only card")
			}
		})
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestNativeRoomLinksAndProtocolArguments(t *testing.T) {
	id, secret := "r_"+strings.Repeat("a", 32), strings.Repeat("b", 64)
	link := roomInviteLink(id, secret)
	for _, mode := range []string{"inline", "card", "arguments"} {
		t.Run(mode, func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			a.draft = "保留草稿和光标"
			browser := &recordingBrowser{}
			a.browser = browser
			if mode == "arguments" {
				a.protocolArguments([]string{"nightcord-desktop.exe", "--demo", "https://example.invalid", link})
			} else {
				body, label := link, "打开网页 "+link
				if mode == "card" {
					body, label = "<$SEKAI:Embed:title=房间邀请:"+link+">", "打开链接 房间邀请"
				}
				tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, body) }, 760, 400)
				click(t, tt, label)
				if len(tt.OpenedURLs()) != 0 {
					t.Fatal("native link opened a system browser")
				}
			}
			if len(browser.urls) != 0 || a.panel != "rooms" || a.roomDestination == nil || a.roomDestination.id != id || a.roomDestination.secret != secret || a.rooms.job != nil || a.draft != "保留草稿和光标" {
				t.Fatal("room link lost destination, opened browser, or joined before login")
			}
			tt := ui.NewTester(a.view, 760, 640)
			if !tt.HasText("登录后使用房间功能") {
				t.Fatal("native login return page absent")
			}
			capturePrivateRound(t, tt, "native-link-room-"+mode)
		})
	}
}

func TestNativeLinksValidationAndServerIsolation(t *testing.T) {
	id := "r_" + strings.Repeat("a", 32)
	profile := profileCardLink(socialPeer())
	for _, raw := range []string{
		profile + "&profile=sekai%3Aother", profile + "&room=" + id,
		profile + "&tracking=1", profile + "#invite=" + strings.Repeat("b", 64),
		profile + "&broken=%zz", "https://nightcord.de5.net/other?profile=sekai%3Abob",
		"https://user@nightcord.de5.net/?profile=sekai%3Abob", "https://nightcord.de5.net:444/?profile=sekai%3Abob",
		"https://nightcord.de5.net.evil.invalid/?room=" + id, "http://nightcord.de5.net/?room=" + id,
		accountOrigin + "/?room=" + id + "&invite=" + strings.Repeat("b", 64),
		accountOrigin + "/?room=" + id + "&room=" + id,
		"javascript:alert(1)", id, "https://example.invalid/?profile=sekai%3Abob",
	} {
		a := newDesktop()
		if a.openNativeLink(raw) || a.panel != "chat" || a.friends.job != nil || a.roomDestination != nil {
			t.Fatalf("ambiguous/non-Nightcord URL routed natively: %q", raw)
		}
	}
	for _, server := range []string{"http://127.0.0.1:1", "https://other.invalid", defaultServerURL + "/other"} {
		a := newDesktop()
		a.serverURL = server
		if a.openNativeLink(roomInviteLink(id, strings.Repeat("b", 64))) || a.openNativeLink(profile) || a.roomDestination != nil || a.friends.job != nil {
			t.Fatal("official link crossed server scope")
		}
	}
	for _, raw := range []string{profile, strings.Replace(profile, "/?", "?", 1)} {
		if sharedProfileID(raw) != socialPeer().ID {
			t.Fatal("canonical profile URL rejected")
		}
	}
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.protocolArguments([]string{profile})
	if a.panel != "friends" || a.friends.sharedID != socialPeer().ID || a.friends.job == nil || a.friends.job.kind != "shared" {
		t.Fatal("profile activation did not start a public lookup")
	}
	waitFriends(t, a) // The test transport rejects public network access.
}

func TestNativeLinksGuardUnsavedRoom(t *testing.T) {
	for _, link := range []string{profileCardLink(socialPeer()), accountOrigin + "/?room=r_" + strings.Repeat("a", 32)} {
		a := roomAdminFixture()
		a.serverURL = defaultServerURL
		a.roomAdminPage("settings")
		a.rooms.form.Name = "未保存的房间名称"
		tt := ui.NewTester(a.view, 1200, 640)
		if !a.openNativeLink(link) || a.panel != "rooms" || a.rooms.admin.leave == nil || a.friends.job != nil || a.roomDestination != nil {
			t.Fatal("link bypassed dirty form guard")
		}
		tt.Frame()
		click(t, tt, "取消")
		if a.rooms.admin.leave != nil || a.rooms.form.Name != "未保存的房间名称" {
			t.Fatal("cancel lost edit or retained navigation")
		}
		a.openNativeLink(link)
		tt.Frame()
		click(t, tt, "放弃修改")
		if a.rooms.admin.leave != nil || a.roomFormDirty() || a.panel == "rooms" && a.rooms.screen != "entry" {
			t.Fatal("confirmed link did not navigate")
		}
		a.closeAccountFeatures()

		a = roomAdminFixture()
		a.serverURL = defaultServerURL
		a.roomAdminPage("settings")
		a.rooms.form.Name = "另一项修改"
		a.openNativeLink(link)
		a.closeAccountFeatures()
		if a.rooms.admin.leave != nil {
			t.Fatal("logout retained deferred link")
		}
	}
}

func TestSharedProfileDestinationRetryAndNavigation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/social/profile" || r.URL.Query().Get("id") != socialPeer().ID || r.Header.Get("Authorization") != "" {
			t.Error("unexpected public profile request", r.Method, r.URL.Path)
		}
		if requests.Add(1) == 1 {
			w.WriteHeader(503)
			fmt.Fprint(w, `{}`)
			return
		}
		json.NewEncoder(w).Encode(friendsResponse{Profile: ptrProfile(socialPeer())})
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.draft = "保持当前聊天草稿"
	a.openSharedProfileDestination(socialPeer().ID)
	tt := ui.NewTester(a.view, 760, 640)
	waitFriends(t, a)
	tt.Frame()
	if a.profileOpen || a.friends.status == "" || a.friends.query != profileCardLink(socialPeer()) {
		t.Fatal("failed lookup has no retryable state")
	}
	capturePrivateRound(t, tt, "native-link-profile-error")
	click(t, tt, "搜索")
	waitFriends(t, a)
	tt.Frame()
	if !a.profileOpen || a.profile.id != socialPeer().ID || !a.friends.resolved || a.draft != "保持当前聊天草稿" || requests.Load() != 2 {
		t.Fatal("retry did not open the native profile or changed draft")
	}
	capturePrivateRound(t, tt, "native-link-profile-open")
	// A response queued before navigation must not reopen a profile afterwards.
	a.profileOpen, a.friends.resolved = false, false
	ctx, cancel := context.WithCancel(context.Background())
	job := &friendsJob{kind: "shared", person: friendPerson{Profile: socialPeer()}, cancel: cancel, result: make(chan friendsResult, 1)}
	a.friends.job = job
	job.result <- friendsResult{value: friendsResponse{Profile: ptrProfile(socialPeer())}}
	a.goChat(false)
	a.pollFriends(nil)
	if ctx.Err() == nil || a.profileOpen || a.friends.job != nil || a.friends.sharedID != "" {
		t.Fatal("late profile response survived navigation")
	}
}

func TestSharedProfileDestinationRejectsMissingOrWrongProfile(t *testing.T) {
	for _, profile := range []*roomProfile{nil, {ID: "sekai:other", Authenticated: true}} {
		a := newDesktop()
		a.panel = "friends"
		a.ensureFriends()
		a.friends.sharedID = socialPeer().ID
		a.friends.job = &friendsJob{kind: "shared", person: friendPerson{Profile: socialPeer()}, cancel: func() {}, result: make(chan friendsResult, 1)}
		a.friends.job.result <- friendsResult{value: friendsResponse{Profile: profile}}
		a.pollFriends(nil)
		if a.profileOpen || a.friends.status == "" {
			t.Fatal("invalid profile was displayed or silently ignored")
		}
	}
}

func TestSharedProfileDestinationLoginRestoration(t *testing.T) {
	var profiles atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/social/profile":
			profiles.Add(1)
			json.NewEncoder(w).Encode(friendsResponse{Profile: ptrProfile(socialPeer())})
		case "/api/social/me":
			fmt.Fprint(w, `{}`)
		case "/api/social/relationship":
			fmt.Fprint(w, `{"state":"incoming","requestId":"request-1"}`)
		case "/api/dm/config":
			fmt.Fprint(w, `{"mode":"off"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.openSharedProfileDestination(socialPeer().ID)
	waitFriends(t, a)
	if !a.profileOpen {
		t.Fatal("anonymous shared profile missing")
	}
	s := dmTestSession(server.URL, "sekai:self")
	a.oauth = s.oauth
	a.receive(serverEvent{Type: "session", User: serverUser{ID: "sekai:self", Name: "K", Authenticated: true}})
	waitFriends(t, a)
	if a.friends.job != nil {
		waitFriends(t, a)
	}
	if !a.profileOpen || a.profile.id != socialPeer().ID || a.friends.profile == nil || a.friends.profile.State != "incoming" || profiles.Load() != 2 {
		t.Fatal("account restoration lost shared profile or relationship")
	}
	a.closeAccountFeatures()
	if a.friends.sharedID != "" || a.profileOpen {
		t.Fatal("logout retained shared profile")
	}
}

func TestSharedProfileDestinationCancelRequest(t *testing.T) {
	arrived, cancelled := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(arrived)
		<-r.Context().Done()
		close(cancelled)
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.openSharedProfileDestination(socialPeer().ID)
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("profile request absent")
	}
	a.closeFriendsPanel()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("leaving did not cancel profile request")
	}
	if a.panel != "chat" || a.friends.sharedID != "" {
		t.Fatal("leaving retained profile destination")
	}
}

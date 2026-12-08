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
	if a.panel != "chat" || !a.profileOpen || a.friends.sharedID != socialPeer().ID || a.friends.job == nil || a.friends.job.kind != "shared" {
		t.Fatal("profile activation did not start a public lookup")
	}
	waitFriends(t, a) // The test transport rejects public network access.
}

func TestNativeLinksGuardUnsavedRoom(t *testing.T) {
	for _, link := range []string{accountOrigin + "/?room=r_" + strings.Repeat("a", 32)} {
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
	if !a.profileOpen || a.friends.resolved || a.friends.status == "" || a.panel != "chat" || !tt.HasText("重试加载资料") {
		t.Fatal("failed lookup has no retryable state")
	}
	capturePrivateRound(t, tt, "native-link-profile-error")
	click(t, tt, "重试加载资料")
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
	a.panel = "help"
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
	for _, state := range []string{"ready", "pending", "error", "login", "closed", "closed-error"} {
		t.Run(state, func(t *testing.T) {
			var profiles atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/api/social/profile":
					call := profiles.Add(1)
					if strings.Contains(state, "error") && call == 1 {
						w.WriteHeader(503)
						fmt.Fprint(w, `{}`)
						return
					}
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
			if state != "pending" {
				waitFriends(t, a)
			}
			if state == "login" {
				a.profileOpen, a.loginOpen = false, true
			}
			if strings.HasPrefix(state, "closed") {
				a.profileOpen = false
			} // no intervening poll
			session := dmTestSession(server.URL, "sekai:self")
			a.oauth = session.oauth
			a.receive(serverEvent{Type: "session", User: serverUser{ID: "sekai:self", Name: "K", Authenticated: true}})
			waitFriends(t, a)
			if strings.HasPrefix(state, "closed") {
				if a.profileOpen || a.friends.sharedID != "" || profiles.Load() != 1 {
					t.Fatal("login resurrected dismissed profile")
				}
			} else if !a.profileOpen || a.profile.id != socialPeer().ID || a.friends.profile == nil || a.friends.profile.State != "incoming" || a.panel != "chat" {
				t.Fatal("account restoration lost in-place profile or relationship")
			}
			a.closeAccountFeatures()
			if a.friends.sharedID != "" || a.profileOpen {
				t.Fatal("logout retained shared profile")
			}
		})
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
	tt := ui.NewTester(a.view, 760, 640)
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("leaving did not cancel profile request")
	}
	if a.panel != "chat" || a.friends.sharedID != "" {
		t.Fatal("leaving retained profile destination")
	}
}

func TestSharedProfileOverlayKeepsPageAndFocus(t *testing.T) {
	for _, width := range []int{360, 760, 1200} {
		for _, panel := range []string{"chat", "friends", "rooms", "dm", "help"} {
			t.Run(fmt.Sprintf("%s-%d", panel, width), func(t *testing.T) {
				a := newDesktop()
				defer a.closeAccountFeatures()
				a.panel, a.draft = panel, "保留草稿 👨‍👩‍👧‍👦"
				a.ensureFriends()
				a.friends.query, a.friends.tab = "保留搜索", "requests"
				var opener ui.Handle
				// Exercise the real modal and its opener without allowing unrelated page
				// initializers to replace the synthetic page's conversation state.
				tt := ui.NewTesterWith(func(c *ui.Context) {
					c.SetTheme(a.theme)
					a.pollFriends(c)
					ui.Button(c, "查看分享资料").Bind(&opener).OnClick(func() { a.openSharedProfileDestination(socialPeer().ID) })
					a.profileDialog(c)
				}, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Key(0, ui.KeyTab)
				tt.Key(0, ui.KeyEnter)
				waitFriends(t, a) // public network blocked: replace failure with a queued local result below
				tt.Frame()
				if a.panel != panel || a.friends.query != "保留搜索" || a.friends.tab != "requests" || !tt.HasText("重试加载资料") {
					t.Fatal("lookup replaced page/search state or lost retry")
				}
				ctx, cancel := context.WithCancel(context.Background())
				job := &friendsJob{kind: "shared", person: friendPerson{Profile: socialPeer()}, cancel: cancel, result: make(chan friendsResult, 1)}
				a.friends.job = job
				tt.Frame()
				if !tt.HasText("正在加载个人资料……") || tt.HasText("个性签名") {
					t.Fatal("loading displayed a stale profile")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("shared-profile-loading-%s-%d", panel, width))
				job.result <- friendsResult{value: friendsResponse{Profile: ptrProfile(socialPeer())}}
				tt.Frame()
				if !a.profileOpen || !tt.HasText("遥") || a.panel != panel || a.draft != "保留草稿 👨‍👩‍👧‍👦" {
					t.Fatal("resolved profile changed page or draft")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("shared-profile-ready-%s-%d", panel, width))
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.profileOpen || a.friends.sharedID != "" || !tt.Focused("查看分享资料") || ctx.Err() == nil {
					t.Fatal("close did not restore opener or consume destination")
				}
			})
		}
	}
}

func TestSharedProfileOverlayKeepsUnsavedRoom(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.serverURL = defaultServerURL
	a.roomAdminPage("settings")
	a.rooms.form.Name = "尚未保存"
	a.openSharedProfileDestination(socialPeer().ID)
	if a.rooms.admin.leave != nil || a.panel != "rooms" || !a.roomFormDirty() || a.rooms.form.Name != "尚未保存" {
		t.Fatal("in-place profile discarded or guarded background form")
	}
	tt := ui.NewTester(a.view, 760, 640)
	waitFriends(t, a)
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.profileOpen || a.rooms.form.Name != "尚未保存" || !a.roomFormDirty() || a.rooms.screen != "settings" {
		t.Fatal("closing profile changed unsaved editor")
	}
}

func TestSharedProfileOverlayDropsSupersededResults(t *testing.T) {
	for _, change := range []string{"close", "page", "same-page", "room", "dm", "profile", "same-profile", "server", "logout", "replacement"} {
		t.Run(change, func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			a.openSharedProfileDestination(socialPeer().ID)
			old := a.friends.job
			old.cancel()
			ctx, cancel := context.WithCancel(context.Background())
			old = &friendsJob{kind: "shared", person: friendPerson{Profile: socialPeer()}, cancel: cancel, result: make(chan friendsResult, 1)}
			a.friends.job = old
			old.result <- friendsResult{value: friendsResponse{Profile: ptrProfile(socialPeer())}}
			switch change {
			case "close":
				a.profileOpen = false
			case "same-page":
				a.goCurrentChat(false)
			case "page":
				a.panel = "help"
			case "room":
				a.roomName = "another-room"
			case "dm":
				a.dm.selected = "another-conversation"
			case "profile":
				a.showProfile(memberFor(serverUser{ID: "guest:other", Name: "另一个成员"}), false)
			case "same-profile":
				a.showProfile(memberFor(socialPeer().serverUser()), false)
			case "server":
				a.serverURL = "http://127.0.0.1:1"
			case "logout":
				a.closeAccountFeatures()
			case "replacement":
				a.openSharedProfileDestination("sekai:other")
			}
			a.pollFriends(nil)
			if ctx.Err() == nil || change != "same-profile" && a.profileOpen && a.profile.id == socialPeer().ID || a.friends.sharedID == socialPeer().ID {
				t.Fatal("stale lookup reopened the old profile")
			}
		})
	}
}

func TestSharedProfilePublicFailureKeepsAccount(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(defaultServerURL, "sekai:self")
	a.openSharedProfileDestination(socialPeer().ID)
	a.friends.job.cancel()
	a.friends.job = &friendsJob{kind: "shared", cancel: func() {}, result: make(chan friendsResult, 1)}
	a.friends.job.result <- friendsResult{err: errLoginExpired}
	a.pollFriends(nil)
	if a.pass == nil || a.loginOpen || !a.profileOpen || a.friends.status == "" {
		t.Fatal("public profile failure invalidated account")
	}
}

func TestSharedProfileOverlayNativeLayout(t *testing.T) {
	for _, size := range [][2]int{{360, 640}, {760, 640}, {1200, 640}, {360, 240}} {
		for _, state := range []string{"loading", "error", "ready"} {
			t.Run(fmt.Sprintf("%s-%dx%d", state, size[0], size[1]), func(t *testing.T) {
				a := navigationFixture()
				defer a.closeAccountFeatures()
				a.draft = "尚未发送的文字"
				a.openSharedProfileDestination(socialPeer().ID)
				a.friends.job.cancel()
				a.friends.job = &friendsJob{kind: "shared", person: friendPerson{Profile: socialPeer()}, cancel: func() {}, result: make(chan friendsResult, 1)}
				switch state {
				case "error":
					a.friends.job.result <- friendsResult{err: friendError("not_found")}
				case "ready":
					a.friends.job.result <- friendsResult{value: friendsResponse{Profile: ptrProfile(socialPeer())}}
				}
				tt := ui.NewTesterWith(a.view, size[0], size[1], ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				rect, ok := tt.Find("个人资料卡")
				if !ok || rect.X < 15 || rect.Y < 15 || rect.X+rect.W > float32(size[0]-15) || rect.Y+rect.H > float32(size[1]-15) {
					t.Fatal("profile escaped viewport", rect)
				}
				if a.panel != "chat" || a.draft != "尚未发送的文字" {
					t.Fatal("profile lost chat state")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("shared-profile-native-%s-%dx%d", state, size[0], size[1]))
				click(t, tt, "关闭个人资料")
				tt.Frame()
				if a.profileOpen || a.panel != "chat" || a.friends.sharedID != "" {
					t.Fatal("close failed to restore chat")
				}
			})
		}
	}
}

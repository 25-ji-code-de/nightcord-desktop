package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func profileFixture(state string) *desktop {
	a := navigationFixture()
	a.members[0] = memberFor(serverUser{ID: "k", Name: "K", Authenticated: state == "self"})
	a.members[1] = memberFor(serverUser{ID: "yuki", Name: "雪", Username: "yuki", Bio: "正在听新曲。\n一起完成今晚的作品。", Authenticated: true})
	switch state {
	case "self":
		a.members[0].profile.Bio = "在 25 时，继续把想传达的心情写成曲子。"
		a.showProfile(a.members[0], false)
	case "guest":
		a.showProfile(a.members[0], false)
	case "long":
		a.members[1] = memberFor(serverUser{ID: "sekai:" + strings.Repeat("identity-", 8), Name: strings.Repeat("新しい作品", 8), Username: strings.Repeat("name", 12), Bio: strings.Repeat("签名需要自然换行。", 20), Authenticated: true})
		a.showProfile(a.members[1], false)
	case "known":
		a.knownMembers = []member{a.members[1]}
		a.members = a.members[:1]
		a.showProfile(memberFor(serverUser{ID: "yuki", Name: "发送时旧昵称"}), true)
	default:
		a.showProfile(a.members[1], false)
	}
	return a
}
func TestProfileMainLayoutAndIdentity(t *testing.T) {
	for _, width := range []int{320, 360, 480, 481, 760, 1200} {
		for _, state := range []string{"peer", "self", "guest", "known"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := profileFixture(state)
				tt := ui.NewTesterWith(a.view, width, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				r, ok := tt.Find("个人资料卡")
				if !ok || r.W != float32(min(400, width-32)) || r.Y < 15 || (r.Y+r.H) > 785 {
					t.Fatal("profile frame", r)
				}
				if !tt.HasText("个性签名") || tt.HasText("关于我") || tt.HasText("离线 · 在 # ") {
					t.Fatal("old profile layout")
				}
				identity := "账号信息"
				if state == "guest" {
					identity = "访客身份"
				}
				if _, ok := tt.Find("资料账号 ID"); ok {
					t.Fatal("identity initially expanded")
				}
				click(t, tt, identity)
				_, visible := tt.Find("资料账号 ID")
				if !visible || !a.profileView.identity {
					t.Fatal("identity disclosure missing")
				}
				if state == "peer" || state == "known" {
					if !tt.HasText("上线时提醒我") || !tt.HasText("资料卡提及") {
						t.Fatal("peer actions missing")
					}
				} else {
					if !tt.HasText("外观设置") {
						t.Fatal("native appearance shortcut lost")
					}
				}
				if state == "self" && !tt.HasText("编辑 SEKAI Pass 资料") {
					t.Fatal("own actions missing")
				}
				if state == "known" && (!tt.HasText("最后已知资料") || !tt.HasText("发送时昵称：发送时旧昵称")) {
					t.Fatal("historical context missing")
				}
				click(t, tt, identity)
				if a.profileView.identity {
					t.Fatal("failed collapse")
				}
				tt.Key(0, ui.KeySpace)
				if !a.profileView.identity {
					t.Fatal("Space disclosure failed")
				}
				tt.Key(0, ui.KeyEscape)
				if a.profileOpen {
					t.Fatal("Escape did not close")
				}
			})
		}
	}
}
func TestProfileSnapshotsAndManagedIsolation(t *testing.T) {
	a := profileFixture("peer")
	a.showProfile(memberFor(serverUser{ID: "yuki", Name: "旧名"}), true)
	if a.profile.name != "雪" || a.profileView.snapshot != "发送时昵称：旧名" {
		t.Fatal(a.profile, a.profileView)
	}
	a.showProfile(memberFor(serverUser{ID: "missing", Name: "未知"}), true)
	if a.profileView.snapshot != "发送时昵称" || a.profile.profile.Authenticated {
		t.Fatal("snapshot trusted unrelated identity")
	}
	a.showProfile(memberFor(serverUser{ID: "", Name: "访客"}), false)
	if a.ownProfile(a.profile) {
		t.Fatal("empty ID considered own")
	}
	a.members = nil
	ui.NewTester(a.view, 320, 480).Frame()
	b := mainManagedFixture()
	defer b.closeAccountFeatures()
	b.knownMembers = []member{memberFor(serverUser{ID: "sekai:peer", Name: "公共旧资料"})}
	b.managedChat.members[1].Bio = "房内签名"
	b.showProfile(memberFor(serverUser{ID: "sekai:peer", Name: "旧昵称"}), true)
	if b.profile.name != "雪" || b.profile.profile.Bio != "房内签名" || b.profileView.scope != b.currentAlertScope() {
		t.Fatal("managed resolution", b.profile)
	}
	tt := ui.NewTesterWith(b.view, 760, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	scope := b.currentAlertScope()
	click(t, tt, "上线时提醒我")
	if !b.alertsFor(scope).Followed["sekai:peer"].Online || len(b.alertsFor(b.alertScopeFor("chat", b.roomName)).Followed) != 0 {
		t.Fatal("follow wrote public scope")
	}
	b.managedChat.room.ID = "r_" + strings.Repeat("c", 32)
	tt.Frame()
	if b.profileOpen {
		t.Fatal("stale room profile stayed open")
	}
	if b.alertsFor(scope).Followed["sekai:peer"].Offline {
		t.Fatal("stale profile wrote preferences", scope, b.profileView.scope, b.currentAlertScope(), b.managedChat.room.ID, b.alertsFor(scope).Followed)
	}
}
func TestProfileFollowPersistenceAndFailure(t *testing.T) {
	a := profileFixture("peer")
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	p := a.alertsFor(a.currentAlertScope())
	p.Presence = "off"
	tt := ui.NewTesterWith(a.view, 760, 800, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "上线时提醒我")
	if !strings.Contains(a.profileView.status, "已关闭成员动态") {
		t.Fatal(a.profileView.status)
	}
	click(t, tt, "下线时提醒我")
	if f := p.Followed["yuki"]; !f.Online || !f.Offline || f.Name != "雪" {
		t.Fatal(f)
	}
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if !b.alertsFor(a.currentAlertScope()).Followed["yuki"].Offline {
		t.Fatal("not persisted")
	}
	click(t, tt, "上线时提醒我")
	click(t, tt, "下线时提醒我")
	if len(p.Followed) != 0 {
		t.Fatal("empty follow retained")
	}
	parent := filepath.Join(t.TempDir(), "file")
	os.WriteFile(parent, []byte("x"), 0600)
	a.storagePath = filepath.Join(parent, "state")
	click(t, tt, "上线时提醒我")
	if !p.Followed["yuki"].Online || !strings.Contains(a.profileView.status, "无法保存") {
		t.Fatal("failed save concealed", a.profileView.status)
	}
}
func TestGuestProfileNameCancelValidationAndOwner(t *testing.T) {
	a := profileFixture("guest")
	tt := ui.NewTesterWith(a.view, 360, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "修改访客昵称")
	if a.profileOpen || !a.profileView.nameOpen || !tt.Focused("新访客昵称") {
		t.Fatal("name opening")
	}
	a.profileView.name = " "
	tt.Frame()
	click(t, tt, "确认修改")
	if a.profileView.nameError != "请输入昵称" || !a.profileView.nameOpen {
		t.Fatal("blank validation")
	}
	a.profileView.name = strings.Repeat("😀", 17)
	tt.Frame()
	click(t, tt, "确认修改")
	if !strings.Contains(a.profileView.nameError, "32") {
		t.Fatal("UTF16 budget")
	}
	click(t, tt, "取消修改")
	if a.profileView.nameOpen || a.nickname != "K" {
		t.Fatal("cancel changed identity")
	}
	a.showProfile(a.members[0], false)
	tt.Frame()
	click(t, tt, "修改访客昵称")
	a.profileView.name = "新昵称"
	a.serverURL = "http://127.0.0.1:1"
	a.saveGuestName()
	if a.profileView.nameError == "" || a.nickname != "K" {
		t.Fatal("old server rename")
	}
	a.serverURL = a.profileView.nameServer
	tt.Key(0, ui.KeyEscape)
	if a.profileView.nameOpen {
		t.Fatal("Escape")
	}
	a.openGuestName()
	a.profileView.name = " 新昵称 "
	a.saveGuestName()
	if a.nickname != "新昵称" || a.members[0].name != "新昵称" || a.members[0].id != "k" {
		t.Fatal("rename identity")
	}
}
func TestProfileRefreshPublicSocket(t *testing.T) {
	frames := make(chan map[string]string, 2)
	server := httptest.NewServer(websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		var init map[string]any
		if websocket.JSON.Receive(ws, &init) != nil {
			return
		}
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		for {
			var f map[string]string
			if websocket.JSON.Receive(ws, &f) != nil {
				return
			}
			frames <- f
			websocket.JSON.Send(ws, serverEvent{Type: "session", User: serverUser{ID: "sekai:self", Name: "新资料", Bio: "已同步", Authenticated: true}})
		}
	}))
	defer server.Close()
	n, err := newChatClient(server.URL, accountOrigin, "", "local", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	n.refreshToken = func(context.Context) (string, error) { return "fixture", nil }
	n.start()
	defer n.close()
	awaitEvent(t, n, func(e serverEvent) bool { return e.Ready })
	a := newDesktop()
	a.client = n
	a.connected = true
	a.refreshProfile()
	select {
	case f := <-frames:
		if f["type"] != "auth" || f["accessToken"] != "fixture" {
			t.Fatal(f)
		}
	case <-time.After(time.Second):
		t.Fatal("refresh not sent")
	}
	got := awaitEvent(t, n, func(e serverEvent) bool { return e.Type == "session" })
	if got.User.Bio != "已同步" {
		t.Fatal("profile lost")
	}
	n.refreshNow <- &websocket.Conn{}
	select {
	case <-frames:
		t.Fatal("stale connection refreshed")
	case <-time.After(30 * time.Millisecond):
	}
}
func TestProfileRefreshManagedSocket(t *testing.T) {
	id := "r_" + strings.Repeat("a", 32)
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
				if auth["type"] != "auth" {
					t.Error("unexpected command", auth)
				}
				websocket.JSON.Send(ws, managedFrame{Type: "ready", RequestID: auth["requestId"], Room: &managedRoom{ID: id, OwnerID: "sekai:self"}, Role: "owner", User: roomProfile{ID: "sekai:self", DisplayName: fmt.Sprintf("同步%d", i), Bio: "真实资料", Authenticated: true}, AuthExpiresAt: time.Now().Add(time.Hour).UnixMilli()})
			}
		}).ServeHTTP(w, r)
	}))
	defer server.Close()
	s := dmTestSession(server.URL, "sekai:self")
	conn := connectManaged(s, accountOrigin, id)
	defer stopManaged(t, conn)
	managedWait(t, conn, func(f managedFrame) bool { return f.Type == "ready" })
	a := newDesktop()
	a.pass = s
	a.managedChat = managedChatState{auth: s, ready: true, conn: conn}
	a.refreshProfile()
	f := managedWait(t, conn, func(f managedFrame) bool { return f.Type == "ready" })
	if f.User.DisplayName != "同步1" || f.User.Bio != "真实资料" {
		t.Fatal(f.User)
	}
}
func TestProfileCaptureAndShortWindow(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"peer", "self", "guest", "known", "long"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := profileFixture(state)
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				capturePrivateRound(t, tt, fmt.Sprintf("profile-%s-%d", state, width))
				if state == "peer" {
					click(t, tt, "账号信息")
					capturePrivateRound(t, tt, fmt.Sprintf("profile-expanded-%d", width))
				}
				tt.SetSize(width, 300)
				tt.Frame()
				r, ok := tt.Find("个人资料卡")
				if !ok || r.Y < 15 || (r.Y+r.H) > 285 {
					t.Fatal("short window clipped", r)
				}
				for i := 0; i < 30 && !tt.Focused("账号信息") && !tt.Focused("访客身份"); i++ {
					tt.Key(0, ui.KeyTab)
				}
				if !tt.Focused("账号信息") && !tt.Focused("访客身份") {
					t.Fatal("identity inaccessible in short window")
				}
				tt.Key(0, ui.KeyEscape)
				if a.profileOpen {
					t.Fatal("short Escape")
				}
			})
		}
	}
}

func TestGuestProfileRenameKeepsSignedIdentityDraftAndHistory(t *testing.T) {
	frames := make(chan map[string]any, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/guest/session", func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie("guest")
		if err != nil || cookie.Value != "signed-fixture" || r.Header.Get("Authorization") != "" {
			t.Error("guest identity not retained", err)
		}
		w.WriteHeader(200)
	})
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		var init map[string]any
		if websocket.JSON.Receive(ws, &init) != nil {
			return
		}
		frames <- init
		websocket.JSON.Send(ws, serverEvent{Type: "session", User: serverUser{ID: "guest:stable", Name: init["name"].(string)}})
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		var msg any
		websocket.JSON.Receive(ws, &msg)
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	a := newDesktop()
	a.live = true
	a.serverURL = server.URL
	a.roomName = "local"
	a.members = []member{memberFor(serverUser{ID: "guest:stable", Name: "旧昵称"})}
	a.nickname = "旧昵称"
	a.activeScope = scopeKey(server.URL, "local", "guest:stable")
	a.draft = "未发送的草稿"
	a.messages = []message{{id: 1, body: "保留的历史", author: a.members[0]}}
	a.readMessages[1] = true
	a.guestSessions[server.URL] = savedGuest{Nickname: "旧昵称", Cookies: []*http.Cookie{{Name: "guest", Value: "signed-fixture", Path: "/"}}}
	a.alertsFor(a.currentAlertScope()).Effects = false
	a.showProfile(a.members[0], false)
	a.openGuestName()
	a.profileView.name = " 新昵称 "
	a.saveGuestName()
	defer a.shutdown()
	select {
	case init := <-frames:
		if init["name"] != "新昵称" || init["accessToken"] != nil {
			t.Fatal(init)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("guest reconnect not sent")
	}
	tt := ui.NewTester(a.view, 760, 640)
	awaitPrivateUI(t, tt, func() bool { return a.connected })
	if a.nickname != "新昵称" || a.members[0].id != "guest:stable" || a.draft != "未发送的草稿" || !a.readMessages[1] || a.messages[0].body != "保留的历史" || a.activeScope != scopeKey(server.URL, "local", "guest:stable") {
		t.Fatal("rename lost existing identity state", a.nickname, a.members, a.draft, a.activeScope)
	}
	if a.guestSessions[server.URL].Nickname != "新昵称" {
		t.Fatal("nickname preference not updated")
	}
}

func TestProfileRefreshedPresentationKeepsProtocolBinding(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	owner := a.pass
	a.accountProfile = serverUser{ID: owner.profile.ID, Name: "同步后的名字", Username: "new-handle", Bio: "新的签名", Authenticated: true}
	a.showProfile(memberFor(owner.profile.serverUser()), false)
	if a.profile.name != "同步后的名字" || a.profile.profile.Bio != "新的签名" || a.accountMember().name != "同步后的名字" || a.pass != owner || owner.profile.DisplayName != "K" {
		t.Fatal("refresh mutated protocol binding or kept stale display")
	}
	a.accountProfile.ID = "sekai:other"
	if a.accountMember().name != "K" {
		t.Fatal("unrelated refreshed identity substituted")
	}
	a.closeAccountFeatures()
	if a.accountProfile.ID != "" {
		t.Fatal("account cache retained after logout")
	}
}

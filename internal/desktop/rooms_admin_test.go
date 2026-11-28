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

func TestRoomAdminLoadingMayLeaveButSavingMustWait(t *testing.T) {
	for _, action := range []string{"members", "members-more", "invites", "update", "invite"} {
		t.Run(action, func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			a.roomAdminPage("members")
			ctx, cancel := context.WithCancel(context.Background())
			job := &roomsJob{action: action, cancel: cancel, result: make(chan roomsResult, 1)}
			a.rooms.job = job
			tt := ui.NewTester(a.view, 760, 640)
			tt.Frame()
			a.roomAdminBack()
			if action == "update" || action == "invite" {
				if a.rooms.screen != "members" || ctx.Err() != nil || a.rooms.notice == "" {
					t.Fatal("mutation did not protect navigation")
				}
				return
			}
			if a.rooms.screen != "detail" || a.rooms.job != nil || ctx.Err() == nil {
				t.Fatal("read request blocked navigation or was not canceled")
			}
			job.result <- roomsResult{members: []managedMember{{roomProfile: roomProfile{ID: "stale"}}}}
			tt.Frame()
			if a.rooms.screen != "detail" || len(a.rooms.members) != 0 {
				t.Fatal("late load restored old page")
			}
		})
	}
}

func TestRoomAdminCreationWithoutMembershipDoesNotEnterOldRoom(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.rooms.screen = "create"
	a.rooms.creation = &roomCreation{roomSettings: a.rooms.form, RequestID: "fixture"}
	job := &roomsJob{action: "create", cancel: func() {}, result: make(chan roomsResult, 1)}
	job.result <- roomsResult{response: roomsResponse{RoomID: "r_22222222222222222222222222222222"}}
	a.rooms.job = job
	tt := ui.NewTester(a.view, 760, 640)
	tt.Frame()
	if a.panel != "rooms" || a.rooms.screen != "list" || a.rooms.current != nil || a.rooms.role != "" || a.rooms.creation != nil {
		t.Fatal("idempotent creation result reused old room membership")
	}
}

func TestRoomAdminInvitePermissionRevocation(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.roomAdminPage("invites")
	a.rooms.generatedSecret = strings.Repeat("a", 64)
	tt := ui.NewTester(a.view, 360, 640)
	tt.Frame()
	room := *a.rooms.current
	room.OwnerID = "sekai:new-owner"
	room.Revision++
	a.acceptRoomMetadata(room)
	tt.Frame()
	if a.rooms.screen != "detail" || a.rooms.generatedSecret != "" || tt.HasText("有效期（小时）") {
		t.Fatal("revoked owner retained invite editor or secret")
	}
}

func roomAdminFixture() *desktop {
	a := mainManagedFixture()
	a.managedChat.room.Discoverability = "unlisted"
	a.managedChat.room.JoinPolicy = "invite"
	a.openRooms()
	a.rooms.config = roomsResponse{Mode: "on", Create: true}
	return a
}

func TestRoomAdminMenuBoundsAndLongConfirmation(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {760, 320}, {1200, 640}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			a.roomAdminPage("members")
			a.rooms.members = []managedMember{{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, Status: "active"}}
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			a.rooms.scroll.Y = 10000
			tt.Frame()
			click(t, tt, "雪 的成员操作")
			tt.Frame()
			menu, ok := tt.Find("成员操作菜单")
			if !ok || menu.X < 0 || menu.Y < chatHeaderHeightForTest(size[0], size[1]) || menu.X+menu.W > float32(size[0])+1 || menu.Y+menu.H > float32(size[1])+1 {
				t.Fatal("member menu outside content viewport", menu)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			a.askRoomAction("ban", "sekai:peer", strings.Repeat("很长的昵称", 12), "禁止加入")
			tt.Frame()
			if !tt.Focused("取消操作") {
				t.Fatal("confirmation initial focus")
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			button, ok := tt.Find("确认禁止加入")
			if !ok || button.Y < 0 || button.Y+button.H > float32(size[1])+1 {
				t.Fatal("confirmation cannot expose keyboard action", button)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-long-confirm-%dx%d", size[0], size[1]))
		})
	}
}

func TestRoomAdminMemberCancelRestoresMenuFocus(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.roomAdminPage("members")
	a.rooms.members = []managedMember{{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, Status: "active"}}
	tt := ui.NewTester(a.view, 760, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click(t, tt, "雪 的成员操作")
	click(t, tt, "雪：禁止加入")
	if !tt.HasText("确认禁止加入") {
		t.Fatal("menu did not open action confirmation")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.rooms.confirm != nil || !tt.Focused("雪 的成员操作") {
		t.Fatal("cancel did not restore member menu trigger")
	}
}

func TestRoomAdminDiscardNavigatesToSearchWithFocus(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.roomAdminPage("settings")
	a.rooms.form.Name = "未保存的名称"
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyK)
	tt.Frame()
	click(t, tt, "放弃修改")
	tt.Frame()
	if a.panel != "search" || !tt.Focused("搜索关键词") || a.rooms.admin.leave != nil {
		t.Fatal("deferred search did not restore its input focus")
	}
}

func TestRoomAdminModalsKeepNativeWindowControls(t *testing.T) {
	for _, width := range []int{320, 1200} {
		for _, discard := range []bool{false, true} {
			t.Run(fmt.Sprintf("%d-discard-%t", width, discard), func(t *testing.T) {
				a := roomAdminFixture()
				defer a.closeAccountFeatures()
				w := &testWindow{}
				a.window = w
				a.roomAdminPage("settings")
				a.managedDraft().Text = "保留聊天草稿"
				if discard {
					a.rooms.form.Name = "未保存的名称"
					a.roomAdminBack()
				} else {
					a.askRoomAction("archive", "", a.rooms.current.Name, "归档房间")
				}
				tt := ui.NewTester(a.view, width, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				click(t, tt, "最小化窗口")
				click(t, tt, "最大化窗口")
				click(t, tt, "还原窗口")
				click(t, tt, "关闭窗口")
				if w.minimized != 1 || w.toggles != 2 || w.closed != 1 || a.managedDraft().Text != "保留聊天草稿" || a.windowDialog() == "" {
					t.Fatal("management dialog intercepted native window controls or lost draft")
				}
			})
		}
	}
}

func chatHeaderHeightForTest(w, h int) float32 {
	if w <= 768 && w > h {
		return 41
	}
	return headerHeight
}
func TestRoomAdminPagesGuardAndConnection(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			conn := a.managedChat.conn
			a.managedDraft().Text = "未发送的聊天草稿"
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			if tt.HasText("用户房名称") || !tt.HasText("房间设置") || !tt.HasText("成员管理") {
				t.Fatal("detail mixed with editor")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-details-%d", width))
			a.roomAdminPage("settings")
			tt.Frame()
			if !tt.HasText("尚未修改") || !tt.HasText("房间保存栏") {
				t.Fatal("missing pristine save state")
			}
			click(t, tt, "用户房名称")
			tt.Type(" · 修改")
			if !a.roomFormDirty() {
				t.Fatal("edit not dirty")
			}
			a.roomAdminBack()
			tt.Frame()
			if a.rooms.admin.leave == nil || !tt.HasText("放弃未保存的修改？") || a.rooms.screen != "settings" {
				t.Fatal("unguarded back")
			}
			if !tt.Focused("取消") {
				t.Fatal("discard dialog should focus cancel")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-discard-%d", width))
			click(t, tt, "取消")
			tt.Frame()
			if a.rooms.admin.leave != nil || !a.roomFormDirty() || a.rooms.screen != "settings" || a.managedChat.conn != conn {
				t.Fatal("clicked cancellation failed or lost edits/connection")
			}
			a.roomAdminBack()
			tt.Frame()
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.rooms.admin.leave != nil || !a.roomFormDirty() || a.rooms.screen != "settings" {
				t.Fatal("Escape lost edits")
			}
			a.roomAdminBack()
			tt.Frame()
			click(t, tt, "放弃修改")
			tt.Frame()
			if a.rooms.screen != "detail" || a.roomFormDirty() || a.managedChat.conn != conn || a.managedDraft().Text != "未发送的聊天草稿" {
				t.Fatal("discard damaged room state")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.panel != "room-chat" || a.managedChat.conn != conn {
				t.Fatal("details Escape lost connection")
			}
		})
	}
}
func TestRoomAdminSavebarBoundsAndReadonly(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			a.roomAdminPage("settings")
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			if size[1] > 500 {
				bar, ok := tt.Find("房间保存栏")
				button, bok := tt.Find("保存设置")
				if !ok || !bok || bar.Y < 49 || bar.Y+bar.H > float32(size[1])+1 || button.Y+button.H > float32(size[1])+1 {
					t.Fatal("savebar outside viewport", bar, button)
				}
			}
			a.rooms.form.Description = "保留尚未保存的说明"
			tt.Frame()
			if size[1] == 640 {
				capturePrivateRound(t, tt, fmt.Sprintf("room-admin-settings-%d", size[0]))
			}
			a.rooms.config.Mode = "read-only"
			tt.Frame()
			before := a.rooms.form
			click(t, tt, "用户房名称")
			tt.Type("不可修改")
			if a.rooms.form != before || !a.roomFormDirty() {
				t.Fatal("read-only mutated/cleared form")
			}
		})
	}
}
func TestRoomAdminGuardNavigationScope(t *testing.T) {
	for _, destination := range []string{"chat", "dm", "lobby", "search"} {
		t.Run(destination, func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			a.roomAdminPage("settings")
			a.rooms.form.Name = "修改"
			tt := ui.NewTester(a.view, 1200, 640)
			tt.Frame()
			switch destination {
			case "chat":
				a.goCurrentChat(false)
			case "dm":
				a.openDM()
			case "lobby":
				a.openRoomLobby()
			case "search":
				tt.Key(ui.Cmd, ui.KeyK)
			}
			tt.Frame()
			if a.panel != "rooms" || a.rooms.admin.leave == nil || a.managedChat.conn == nil {
				t.Fatal("navigation escaped guard", destination)
			}
			a.closeAccountFeatures()
			tt.Frame()
			if a.rooms.admin.leave != nil || tt.HasText("放弃修改") {
				t.Fatal("account closure retained callback")
			}
		})
	}
}

func TestRoomAdminSaveFailureSuccessAndBroadcast(t *testing.T) {
	calls := make(chan roomSettings, 4)
	var attempts atomic.Int32
	var base managedRoom
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PATCH" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
			return
		}
		var body roomSettings
		json.NewDecoder(r.Body).Decode(&body)
		calls <- body
		if attempts.Add(1) == 1 {
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(map[string]string{"code": "service_unavailable"})
			return
		}
		room := base
		room.Name = body.Name
		room.Description = body.Description
		room.Revision = 3
		json.NewEncoder(w).Encode(roomsResponse{Room: &room, Role: "owner"})
	}))
	defer server.Close()
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	base = *a.rooms.current
	auth := dmTestSession(server.URL, a.pass.profile.ID)
	a.pass = auth
	a.rooms.auth = auth
	a.managedChat.auth = auth
	a.roomAdminPage("settings")
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a.rooms.form.Name = "修改后的房间"
	tt.Frame()
	click(t, tt, "保存设置")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.screen != "settings" || !a.roomFormDirty() || a.rooms.problem == "" || a.rooms.form.Name != "修改后的房间" {
		t.Fatal("save failure erased draft")
	}
	<-calls
	click(t, tt, "保存设置")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.screen != "settings" || a.roomFormDirty() || !tt.HasText("所有修改已保存") || a.managedChat.room.Name != "修改后的房间" {
		t.Fatal("save success did not retain form/update shared metadata", a.rooms.screen, a.rooms.notice)
	}
	<-calls
	// A broadcast updates pristine data; it must not replace an actively edited form.
	updated := *a.rooms.current
	updated.Revision++
	updated.VisibilityPolicy = "offline"
	a.acceptRoomMetadata(updated)
	tt.Frame()
	if a.roomFormDirty() || a.rooms.form.VisibilityPolicy != "offline" {
		t.Fatal("pristine visibility update looks dirty")
	}
	a.rooms.form.Description = "本地尚未保存"
	updated.Revision++
	updated.Description = "其他客户端的说明"
	a.acceptRoomMetadata(updated)
	tt.Frame()
	if a.rooms.form.Description != "本地尚未保存" || !a.roomFormDirty() {
		t.Fatal("broadcast erased edit")
	}
	// Ownership loss revokes edit/confirmation immediately; no stale callback may run.
	a.roomAdminBack()
	updated.Revision++
	updated.OwnerID = "sekai:peer"
	a.acceptRoomMetadata(updated)
	tt.Frame()
	if a.rooms.screen != "detail" || a.rooms.admin.leave != nil || tt.HasText("保存设置") {
		t.Fatal("lost ownership left editor alive")
	}
}

func TestRoomAdminConfirmationBlocksReadonlyAndRestoresFocus(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.roomAdminPage("settings")
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a.askRoomAction("archive", "", a.rooms.current.Name, "归档房间")
	tt.Frame()
	if !tt.HasText("确认归档房间") {
		t.Fatal("missing action dialog")
	}
	a.rooms.config.Mode = "read-only"
	click(t, tt, "确认归档房间")
	if a.rooms.job != nil {
		t.Fatal("readonly mutation")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.rooms.confirm != nil || a.rooms.screen != "settings" {
		t.Fatal("dialog Escape navigated away")
	}
}

func TestRoomAdminMembersSearchMenuAndInvites(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := roomAdminFixture()
			defer a.closeAccountFeatures()
			a.roomAdminPage("members")
			a.rooms.members = []managedMember{
				{roomProfile: roomProfile{ID: a.pass.profile.ID, DisplayName: "K"}, Status: "active"},
				{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪", Username: "yuki"}, Status: "active"},
				{roomProfile: roomProfile{ID: "sekai:banned", DisplayName: "禁止成员"}, Status: "banned"},
			}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			if !tt.HasText("共 2 位成员") || tt.HasText("查看 禁止成员 的资料") {
				t.Fatal("initial member filter")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-members-%d", width))
			click(t, tt, "雪 的成员操作")
			tt.Move(float32(width-1), 639)
			tt.Advance(200 * time.Millisecond)
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-member-menu-%d", width))
			click(t, tt, "雪：禁止加入")
			tt.Move(float32(width-1), 639)
			tt.Frame()
			if !tt.Focused("取消操作") {
				t.Fatal("dangerous confirmation did not focus cancellation")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-ban-confirm-%d", width))
			click(t, tt, "取消操作")
			tt.Frame()
			if !tt.Focused("雪 的成员操作") || a.rooms.confirm != nil || a.rooms.job != nil {
				t.Fatal("canceled moderation lost trigger focus or started mutation")
			}
			click(t, tt, "搜索成员")
			tt.Type("yuki")
			tt.Frame()
			if !tt.HasText("共 1 位成员") || tt.HasText("查看 K 的资料") {
				t.Fatal("username search")
			}
			click(t, tt, "雪 的成员操作")
			tt.Frame()
			if !tt.HasText("移出房间") || !tt.HasText("转让房主") {
				t.Fatal("owner menu")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.rooms.admin.memberMenu != "" || a.rooms.screen != "members" {
				t.Fatal("menu Escape left page")
			}
			a.rooms.admin.memberQuery = ""
			click(t, tt, "禁止加入")
			tt.Frame()
			if !tt.HasText("共 1 位禁止加入的用户") || tt.HasText("查看 雪 的资料") {
				t.Fatal("banned filter")
			}
			tt.Move(float32(width-1), 639)
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-banned-%d", width))
			a.roomAdminPage("invites")
			tt.Frame()
			for _, name := range []string{"有效期（小时）", "使用次数", "生成邀请"} {
				b, ok := tt.Find(name)
				if !ok || b.X < 0 || b.X+b.W > float32(width)+1 {
					t.Fatal("invite field bounds", name, b)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-admin-invites-%d", width))
			a.rooms.generatedSecret = strings.Repeat("a", 64)
			tt.Frame()
			a.goCurrentChat(false)
			if a.rooms.generatedSecret != "" {
				t.Fatal("full invite secret survived leaving admin")
			}
		})
	}
}

func TestRoomAdminMembersPagedRetryAndDeduplication(t *testing.T) {
	requests := make(chan string, 8)
	var retries atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cursor := r.URL.Query().Get("cursor")
		requests <- cursor
		if cursor == "next" && retries.Add(1) == 1 {
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(map[string]string{"code": "service_unavailable"})
			return
		}
		if cursor == "" {
			json.NewEncoder(w).Encode(roomsResponse{Members: []managedMember{{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, Status: "active"}}, Cursor: "next"})
		} else {
			json.NewEncoder(w).Encode(roomsResponse{Members: []managedMember{{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪 新昵称"}, Status: "active"}, {roomProfile: roomProfile{ID: "sekai:third", DisplayName: "奏"}, Status: "active"}}})
		}
	}))
	defer server.Close()
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	auth := dmTestSession(server.URL, a.pass.profile.ID)
	a.pass = auth
	a.rooms.auth = auth
	a.managedChat.auth = auth
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "成员管理")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.screen != "members" || a.rooms.memberCursor != "next" || len(a.rooms.members) != 1 || !tt.HasText("加载更多成员") {
		t.Fatal("first page state")
	}
	if <-requests != "" || len(requests) != 0 {
		t.Fatal("eagerly loaded all pages")
	}
	click(t, tt, "加载更多成员")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.memberCursor != "next" || len(a.rooms.members) != 1 || !tt.HasText("重新加载") {
		t.Fatal("failure lost page or cursor")
	}
	<-requests
	click(t, tt, "重新加载")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if <-requests != "next" || a.rooms.memberCursor != "" || len(a.rooms.members) != 2 || a.rooms.members[0].DisplayName != "雪 新昵称" {
		t.Fatal("retry duplicated/omitted members")
	}
}

func TestRoomAdminInviteGenerateRevokeAndRetry(t *testing.T) {
	var generated, revoked atomic.Int32
	calls := make(chan string, 16)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.Method + " " + r.URL.Path
		switch {
		case r.Method == "GET":
			invites := []roomInvite{}
			if generated.Load() > 0 && revoked.Load() < 2 {
				invites = append(invites, roomInvite{ID: "invite-one", Uses: 0, MaxUses: 1, ExpiresAt: 1795910400000})
			}
			json.NewEncoder(w).Encode(roomsResponse{Invites: invites})
		case strings.HasSuffix(r.URL.Path, "/revoke"):
			if revoked.Add(1) == 1 {
				w.WriteHeader(503)
				json.NewEncoder(w).Encode(map[string]string{"code": "service_unavailable"})
			} else {
				json.NewEncoder(w).Encode(roomsResponse{})
			}
		default:
			var params map[string]int
			json.NewDecoder(r.Body).Decode(&params)
			if params["expiresIn"] != 24*3600 || params["maxUses"] != 1 {
				t.Error("invite parameters changed", params)
			}
			generated.Add(1)
			json.NewEncoder(w).Encode(roomsResponse{Secret: strings.Repeat("a", 64), InviteID: "invite-one"})
		}
	}))
	defer server.Close()
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	auth := dmTestSession(server.URL, a.pass.profile.ID)
	a.pass = auth
	a.rooms.auth = auth
	a.managedChat.auth = auth
	a.roomAdminPage("invites")
	tt := ui.NewTester(a.view, 1200, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click(t, tt, "生成邀请链接")
	// A local response may finish during Click's layout frames. Both an
	// outstanding request and an already generated invitation mean it started.
	if a.rooms.job == nil && generated.Load() == 0 {
		t.Fatalf("invite did not start: %s; room=%+v config=%+v", a.rooms.problem, a.rooms.current, a.rooms.config)
	}
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("invite end: generated=%d screen=%s problem=%s invites=%d", generated.Load(), a.rooms.screen, a.rooms.problem, len(a.rooms.invites))
		}
	})
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && len(a.rooms.invites) == 1 })
	if a.rooms.screen != "invites" || !tt.HasText("邀请已生成") || a.rooms.generatedSecret == "" {
		t.Fatal("generated link lost on refresh")
	}
	if !tt.Focused("房间链接") {
		t.Fatal("generated link did not receive keyboard focus")
	}
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != roomInviteLink(a.rooms.current.ID, a.rooms.generatedSecret) {
		t.Fatal("generated link was not selected for copying")
	}
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "撤销邀请 invite-one")
	tt.Frame()
	if revoked.Load() != 0 || !tt.HasText("确认撤销邀请") {
		t.Fatal("revoke skipped confirmation")
	}
	click(t, tt, "确认撤销邀请")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.confirm == nil || a.rooms.problem == "" || a.rooms.generatedSecret == "" {
		t.Fatal("failed revoke closed dialog/erased link")
	}
	click(t, tt, "确认撤销邀请")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && a.rooms.confirm == nil })
	if len(a.rooms.invites) != 0 || a.rooms.generatedSecret != "" || a.rooms.screen != "invites" {
		t.Fatal("successful revoke did not update page")
	}
	if a.rooms.notice != "邀请已撤销。" || !tt.Focused("房间管理标题") {
		t.Fatal("successful revoke lost feedback or heading focus")
	}
}

func TestRoomAdminUnconfirmedSavePreservesDirtyForm(t *testing.T) {
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.roomAdminPage("settings")
	a.rooms.form.Name = "等待服务端确认"
	job := &roomsJob{action: "update", id: a.rooms.current.ID, cancel: func() {}, result: make(chan roomsResult, 1)}
	a.rooms.job = job
	job.result <- roomsResult{response: roomsResponse{Syncing: true}}
	tt := ui.NewTester(a.view, 1200, 640)
	tt.Frame()
	if !a.roomFormDirty() || a.rooms.problem == "" || a.rooms.admin.savedNotice || a.rooms.screen != "settings" {
		t.Fatal("unconfirmed response marked form saved")
	}
}

func TestRoomAdminRevokeKeepsOtherGeneratedInvitation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || !strings.HasSuffix(r.URL.Path, "/invites") {
			t.Error("unexpected request", r.Method, r.URL.Path)
		}
		json.NewEncoder(w).Encode(roomsResponse{Invites: []roomInvite{{ID: "new-invite", MaxUses: 1, ExpiresAt: 1795910400000}}})
	}))
	defer server.Close()
	a := roomAdminFixture()
	defer a.closeAccountFeatures()
	a.pass.server = server.URL
	a.roomAdminPage("invites")
	a.rooms.generatedSecret = strings.Repeat("a", 64)
	a.rooms.generatedInviteID = "new-invite"
	job := &roomsJob{action: "invites/old-invite/revoke", id: a.rooms.current.ID, cancel: func() {}, result: make(chan roomsResult, 1)}
	job.result <- roomsResult{}
	a.rooms.job = job
	tt := ui.NewTester(a.view, 760, 640)
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.generatedSecret != strings.Repeat("a", 64) || a.rooms.generatedInviteID != "new-invite" || !tt.HasText("邀请已生成") {
		t.Fatal("revoking an older invitation erased the new link")
	}
	if a.rooms.notice != "邀请已撤销。" || !tt.Focused("房间管理标题") {
		t.Fatal("revoke completion lost feedback/focus")
	}
	a.roomAdminPage("detail")
	if a.rooms.generatedSecret != "" || a.rooms.generatedInviteID != "" {
		t.Fatal("leaving invitation page retained link identity")
	}
}

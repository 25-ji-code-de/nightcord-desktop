package desktop

import (
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Real Workers run only through the local smoke harness. dmLogin verifies that
// both OAuth and chat URLs are loopback before sending any fixture identity.
func TestMainRoomAdminMiniflare(t *testing.T) {
	if os.Getenv("NIGHTCORD_PASS_TEST_URL") == "" {
		t.Skip("run account-backend-smoke.mjs --room-admin")
	}
	auth := dmLogin(t, "native-test-session")
	a := newDesktop()
	a.pass = auth
	a.serverURL = auth.server
	defer a.closeAccountFeatures()
	a.openRooms()
	tt := ui.NewTester(a.view, 1200, 900)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && a.rooms.config.Mode == "on" })
	click(t, tt, "创建房间")
	click(t, tt, "用户房名称")
	tt.Type("Native admin main")
	click(t, tt, "确认创建房间")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && a.managedChat.ready })
	if a.panel != "room-chat" || a.managedChat.room.JoinPolicy != "invite" {
		t.Fatal("create did not enter invited room", a.rooms.problem, a.managedChat.problem)
	}
	id := a.managedChat.room.ID
	conn := a.managedChat.conn
	a.managedDraft().Text = "保持聊天草稿"
	click(t, tt, "房间信息")
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "房间设置")
	click(t, tt, "用户房简介")
	tt.Type("main 管理页本机回归")
	click(t, tt, "保存设置")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.problem != "" || a.roomFormDirty() || a.rooms.screen != "settings" {
		t.Fatal("real settings save", a.rooms.problem)
	}
	saved := roomsCall(t, auth, "GET", managedPath(id, ""), nil)
	if saved.Room.Description != "main 管理页本机回归" {
		t.Fatal("UI save not reflected in backend")
	}
	click(t, tt, "房间信息")
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "成员管理")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if len(a.rooms.members) != 1 || a.rooms.members[0].ID != auth.profile.ID {
		t.Fatal("real member list", a.rooms.problem)
	}
	click(t, tt, "房间信息")
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "邀请管理")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	click(t, tt, "生成邀请链接")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && a.rooms.generatedSecret != "" })
	if len(a.rooms.invites) != 1 {
		t.Fatal("real invite refresh", a.rooms.problem)
	}
	invite := a.rooms.invites[0].ID
	// The real backend's control rate limiter is part of this integration test.
	time.Sleep(5100 * time.Millisecond)
	a.rooms.scroll.Y = 10000
	tt.Frame()
	click(t, tt, "撤销邀请 "+invite)
	click(t, tt, "确认撤销邀请")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil && a.rooms.confirm == nil })
	if a.rooms.generatedSecret != "" || len(a.rooms.invites) != 0 {
		t.Fatal("real invite revoke", a.rooms.problem)
	}
	click(t, tt, "房间信息")
	click(t, tt, "返回聊天")
	if a.panel != "room-chat" || a.managedChat.conn != conn || a.managedDraft().Text != "保持聊天草稿" {
		t.Fatal("management return changed session/draft")
	}
}

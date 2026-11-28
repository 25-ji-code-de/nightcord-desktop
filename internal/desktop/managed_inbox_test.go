package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestManagedInboxPersistsAndIsolates(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.toolReadMessages()[7] = true
	a.toolReadMessages()[9] = true
	a.persist()
	room, session := a.managedChat.room.ID, a.managedChat.auth
	a.managedChat.room.ID = "r_22222222222222222222222222222222"
	if a.toolReadMessages()[7] {
		t.Fatal("read marker crossed rooms")
	}
	a.toolReadMessages()[8] = true
	a.managedChat.room.ID = room
	if !a.toolReadMessages()[7] || a.toolReadMessages()[8] || a.readMessages[7] {
		t.Fatal("switching back lost markers or crossed public scope")
	}
	other := *session
	other.profile.ID = "sekai:other"
	a.managedChat.auth = &other
	if a.toolReadMessages()[7] {
		t.Fatal("read marker crossed accounts")
	}
	other = *session
	other.server = "https://different.invalid"
	if a.toolReadMessages()[7] {
		t.Fatal("read marker crossed servers")
	}
	a.managedChat.auth = session
	a.persist()
	data, err := os.ReadFile(a.storagePath)
	if err != nil || strings.Contains(string(data), "一起完成今晚的计划") || strings.Contains(string(data), "sekai:peer") {
		t.Fatal("private content was persisted", err)
	}
	b := mainManagedFixture()
	defer b.closeAccountFeatures()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if !b.toolReadMessages()[7] || !b.toolReadMessages()[9] || b.toolReadMessages()[8] {
		t.Fatal("restart did not restore same room")
	}
	b.managedChat.room.ID = "r_22222222222222222222222222222222"
	if !b.toolReadMessages()[8] || b.toolReadMessages()[7] {
		t.Fatal("second room did not survive restart")
	}
}

func TestManagedInboxBoundsAndFailedSave(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	read := a.toolReadMessages()
	for i := -1; i <= 2200; i++ {
		read[i] = true
	}
	read[2300] = false
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	if err := os.Mkdir(a.storagePath, 0700); err != nil {
		t.Fatal(err)
	}
	a.persist()
	if a.storageError == "" || len(read) != 2000 || read[200] || !read[201] || !read[2200] {
		t.Fatal("bounded reads or failure warning", len(read), a.storageError)
	}
	a.panel = "inbox"
	tt := ui.NewTester(a.view, 360, 640)
	if !tt.HasText("工具存储提示") {
		t.Fatal("save failure not visible in tool page")
	}
	delete(read, 2200)
	a.persist()
	if a.toolReadMessages()[2200] || !a.toolReadMessages()[2199] {
		t.Fatal("failed save lost current in-memory edit")
	}
	if err := os.Remove(a.storagePath); err != nil {
		t.Fatal(err)
	}
	a.persist()
	if a.storageError != "" {
		t.Fatal(a.storageError)
	}
	tt.Frame()
	if tt.HasText("工具存储提示") {
		t.Fatal("save warning did not clear after successful retry")
	}
	b := mainManagedFixture()
	defer b.closeAccountFeatures()
	if err := b.loadState(a.storagePath); err != nil || b.toolReadMessages()[2200] || !b.toolReadMessages()[2199] {
		t.Fatal("retry did not persist memory", err)
	}
}

func TestManagedInboxUsesCurrentIdentity(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	// The suspended public room may still hold the former guest identity.
	a.members[0].id = "old-public-guest"
	a.members[0].name = "旧昵称"
	a.managedChat.auth.profile.DisplayName = "当前用户"
	a.managedChat.messages = []managedMessage{
		{dmMessage: dmMessage{Seq: 1, Text: "自己的消息"}, Sender: a.managedChat.auth.profile},
		{dmMessage: dmMessage{Seq: 2, Text: "@当前用户 新消息", ReplyTo: 1}, Sender: roomProfile{ID: "sekai:peer", DisplayName: "雪"}},
	}
	messages := a.toolMessages()
	if len(a.messageAlertReasons(messages[0])) != 0 {
		t.Fatal("self message counted as an incoming alert")
	}
	reasons := a.messageAlertReasons(messages[1])
	if strings.Join(reasons, ",") != "mention,reply,message" {
		t.Fatal("managed identity not used", reasons)
	}
	a.managedChat.messages[1].Text = "@旧昵称 旧身份不应匹配"
	a.managedChat.messages[1].ReplyTo = 0
	if a.isMention(a.toolMessages()[1]) {
		t.Fatal("public identity leaked into managed mentions")
	}
}

func TestManagedInboxActionsAndScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			a.storagePath = filepath.Join(t.TempDir(), "state.json")
			a.managedChat.messages[0].Text = "<$SEKAI:Mention:type=user;name=K:sekai:self> 一起完成今晚的计划。"
			a.panel = "inbox"
			tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			status, _ := tt.Find("阅读状态")
			kinds, _ := tt.Find("提醒类型")
			all, _ := tt.Find("全部标为已读")
			if all.Y < status.Y || all.Y > status.Y+status.H || kinds.Y < status.Y+status.H+10 {
				t.Fatal("inbox controls no longer use main header and separate kinds row", status, all, kinds)
			}
			if a.unreadCount() != 1 {
				t.Fatal("missing inbox mention", a.members[0].id)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("managed-inbox-unread-%d", width))
			click(t, tt, "已读 1")
			if !a.toolReadMessages()[1] || a.unreadCount() != 0 {
				t.Fatal("read action")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("managed-inbox-read-%d", width))
			click(t, tt, "已读 1")
			if a.toolReadMessages()[1] {
				t.Fatal("unread action")
			}
			click(t, tt, "全部标为已读")
			if !a.toolReadMessages()[1] || a.readMessages[1] {
				t.Fatal("mark all crossed public scope")
			}
			click(t, tt, "跳转 1")
			if a.panel != "room-chat" || a.managedChat.jump.highlight != 1 {
				t.Fatal("inbox did not return to original room")
			}
		})
	}
}

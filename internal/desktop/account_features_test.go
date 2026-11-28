package desktop

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAccountBindingReusesOAuthAndCancelsPrivateWork(t *testing.T) {
	a := newDevDesktop()
	defer a.closeAccountFeatures()
	s := dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.oauth, a.serverURL = s.oauth, s.server
	user := serverUser{ID: "sekai:self", Name: "Self", Authenticated: true}
	a.bindAccountFeatures(user)
	bound := a.pass
	if bound == nil || bound.oauth != a.oauth {
		t.Fatal("account did not reuse OAuth")
	}
	a.bindAccountFeatures(user)
	if a.pass != bound {
		t.Fatal("lease renewal discarded private state")
	}
	a.closeDM()
	ctx, cancel := context.WithCancel(context.Background())
	job := &dmJob{cancel: cancel, result: make(chan dmResult, 1)}
	a.dm = dmState{auth: bound, job: job, drafts: map[string]*dmDraft{"private": {Text: "secret"}}}
	roomCtx, roomCancel := context.WithCancel(context.Background())
	a.rooms = roomsState{auth: bound, job: &roomsJob{cancel: roomCancel}, generatedSecret: "secret"}
	chatCtx, chatCancel := context.WithCancel(context.Background())
	a.managedChat = managedChatState{auth: bound, conn: &managedConnection{cancel: chatCancel}, messages: []managedMessage{{dmMessage: dmMessage{Text: "private history"}}}}
	a.draft = "public draft"
	a.serverURL = "http://127.0.0.1:2"
	a.bindAccountFeatures(user)
	if ctx.Err() == nil || roomCtx.Err() == nil || chatCtx.Err() == nil {
		t.Fatal("old account work still running")
	}
	job.result <- dmResult{conversations: []dmConversation{{ID: "stale"}}}
	ui.NewTester(a.view, 1200, 780).Frame()
	if a.pass == bound || a.dm.auth != a.pass || len(a.dm.conversations) != 0 || len(a.dm.drafts) != 0 || a.rooms.generatedSecret != "" || len(a.managedChat.messages) != 0 || a.draft != "public draft" {
		t.Fatal("server switch leaked private state or lost public draft")
	}
	a.bindAccountFeatures(serverUser{ID: "guest:self", Name: "Guest"})
	if a.pass != nil {
		t.Fatal("guest retained authenticated access")
	}
}

func TestMemberSnapshotKeepsOfflineAccountsSeparate(t *testing.T) {
	a := newDevDesktop()
	self := a.members[0]
	a.members = a.members[:1]
	a.receive(serverEvent{Type: "room:members", Users: []serverUser{{ID: "sekai:one", Name: "Same", Authenticated: true}, {ID: "sekai:two", Name: "Same", Authenticated: true}, {ID: "sekai:one", Name: "Duplicate"}}})
	if len(a.members) != 1 || a.members[0].id != self.id || len(a.offlineRoomMembers()) != 2 || a.knownMembers[0].id == a.knownMembers[1].id {
		t.Fatal("snapshot lost self or merged display names")
	}
	a.receive(serverEvent{Type: "room:members"})
	if len(a.members) != 1 || a.members[0].id != self.id || len(a.offlineRoomMembers()) != 0 {
		t.Fatal("offline members remained visible")
	}
}

func TestAccountPanelsNavigationAndLayout(t *testing.T) {
	for _, width := range []int{760, 1200} {
		for _, panel := range []string{"dm", "rooms", "room-chat"} {
			t.Run(fmt.Sprintf("%s-%d", panel, width), func(t *testing.T) {
				a := newDevDesktop()
				s := dmTestSession("http://127.0.0.1:1", "sekai:self")
				a.pass, a.panel = s, panel
				a.window = &testWindow{}
				id := strings.Repeat("a", 64)
				a.dm = dmState{auth: s, ready: true, mode: "on", selected: id, conversations: []dmConversation{{ID: id, State: "accepted", Peer: roomProfile{ID: "sekai:peer", DisplayName: "雪"}}}, messages: []dmMessage{{Seq: 1, SenderID: "sekai:peer", Text: "一起完成今天的作业吧。", Timestamp: 1795737600000}}}
				a.rooms = roomsState{auth: s, config: roomsResponse{Mode: "on", Create: true, Discovery: true}, screen: "create", form: roomSettings{Name: "深夜作业室", Discoverability: "unlisted", JoinPolicy: "open"}}
				a.managedChat = managedChatState{auth: s, room: managedRoom{ID: "r_" + strings.Repeat("b", 32), Name: "深夜作业室", Status: "active"}, mode: "on", status: "用户房已连接", messages: []managedMessage{{dmMessage: dmMessage{Seq: 1, SenderID: "sekai:peer", Text: "新曲完成，明天一起听。", Kind: "text", Timestamp: 1795737600000}, Sender: roomProfile{ID: "sekai:peer", DisplayName: "雪"}}}}
				tt := ui.NewTester(a.view, width, 780)
				if tt.HasText("成员 Amia") {
					t.Fatal("public roster appeared in private panel")
				}
				if width == 760 {
					click(t, tt, "切换成员列表")
					if !a.drawerOpen {
						t.Fatal("compact navigation inaccessible")
					}
					tt.Key(0, ui.KeyEscape)
					if a.drawerOpen || a.panel != panel {
						t.Fatal("Escape closed more than navigation")
					}
				}
				if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
					if err := os.MkdirAll(dir, 0755); err != nil {
						t.Fatal(err)
					}
					if err := writeSnapshot(filepath.Join(dir, fmt.Sprintf("%s-%d.png", panel, width)), a, width, 780); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

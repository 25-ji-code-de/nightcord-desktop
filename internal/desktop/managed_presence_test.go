package desktop

import (
	"context"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagedPresenceScopeAndMemberActions(t *testing.T) {
	a := newDevDesktop()
	defer a.closeAccountFeatures()
	payload := make(chan map[string]string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		payload <- body
		json.NewEncoder(w).Encode(dmResponse{})
	}))
	defer server.Close()
	s := dmTestSession(server.URL, "sekai:self")
	a.pass = s
	a.dm.auth = s
	room := managedRoom{ID: "r_" + strings.Repeat("a", 32), Name: "深夜作业室", OwnerID: s.profile.ID, Status: "active"}
	peer := managedMember{roomProfile: roomProfile{ID: "sekai:peer", DisplayName: "雪", Authenticated: true}, Status: "active"}
	a.panel = "rooms"
	a.rooms = roomsState{auth: s, config: roomsResponse{Mode: "on"}, current: &room, role: "member", screen: "members", members: []managedMember{peer}}
	a.managedChat = managedChatState{auth: s, room: room, ready: true, conn: &managedConnection{cancel: func() {}}}
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "用户房提及 "+peer.ID)
	if a.panel != "room-chat" || !strings.Contains(a.managedDraft().Text, ":sekai:peer>") {
		t.Fatal("managed mention lost identity or room")
	}
	if got := managedDisplayText(a.managedDraft().Text); got != "@雪 " {
		t.Fatalf("mention display: %q", got)
	}
	a.panel = "rooms"
	tt.Frame()
	click(t, tt, "关注上线动态 "+peer.ID)
	scope := a.alertScopeFor("room-chat", room.ID)
	if !a.alertsFor(scope).Followed[peer.ID].Online || len(a.alertsFor(a.alertScopeFor("chat", a.roomName)).Followed) != 0 {
		t.Fatal("managed follow leaked to public room")
	}
	a.observeManagedPresence([]string{s.profile.ID}, true)
	a.observeManagedPresence([]string{s.profile.ID, peer.ID}, false)
	a.observeManagedPresence([]string{s.profile.ID}, false)
	if len(a.managedChat.presenceChanges) != 0 {
		t.Fatal("brief online change was not coalesced")
	}
	a.observeManagedPresence([]string{s.profile.ID, peer.ID}, false)
	change := a.managedChat.presenceChanges[peer.ID]
	change.Due = time.Now().Add(-time.Second)
	a.managedChat.presenceChanges[peer.ID] = change
	a.panel = "room-chat"
	tt.Frame()
	if a.alerts.notice == nil || a.alerts.notice.Source != "room-chat" || a.alerts.notice.Kind != "online" {
		t.Fatal("managed presence alert missing")
	}
	a.panel = "rooms"
	tt.Frame()
	click(t, tt, "用户房私信 "+peer.ID)
	select {
	case body := <-payload:
		if body["sourceRoom"] != room.ID || body["sourceType"] != "managed" || body["peerId"] != peer.ID {
			t.Fatal("managed DM used public identity source")
		}
	case <-time.After(time.Second):
		t.Fatal("DM create not sent")
	}
}

func TestInviteControlsNativeLayout(t *testing.T) {
	for _, width := range []int{760, 1200} {
		a := newDevDesktop()
		s := dmTestSession("http://127.0.0.1:1", "sekai:self")
		a.pass = s
		room := managedRoom{ID: "r_" + strings.Repeat("a", 32), Name: "深夜作业室", OwnerID: s.profile.ID, Status: "active"}
		a.panel = "rooms"
		a.rooms = roomsState{auth: s, current: &room, role: "owner", screen: "invites", config: roomsResponse{Mode: "on"}, inviteHours: "48", inviteUses: "5", generatedSecret: strings.Repeat("b", 64)}
		tt := ui.NewTester(a.view, width, 780)
		for _, label := range []string{"邀请有效期", "邀请使用次数", "生成邀请链接", "复制房间邀请"} {
			if !tt.HasText(label) {
				t.Fatal("missing control", label)
			}
		}
		a.rooms.inviteHours = "0"
		click(t, tt, "生成邀请链接")
		if a.rooms.job != nil || a.rooms.problem == "" {
			t.Fatal("invalid invite reached network")
		}
		a.rooms.problem = ""
		a.rooms.inviteHours = "48"
		if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
			os.MkdirAll(dir, 0755)
			if err := writeSnapshot(filepath.Join(dir, fmtWidth("room-invites", width)), a, width, 780); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestVisibilityFailedRequestRetainsConfirmedState(t *testing.T) {
	// A disconnected save must fail explicitly, without changing the selection.
	n, err := newChatClient("http://127.0.0.1:1", accountOrigin, "guest", "room", "")
	if err != nil {
		t.Fatal(err)
	}
	defer n.close()
	if _, err = n.setVisibility(context.Background(), "hidden"); err == nil {
		t.Fatal("offline request appeared successful")
	}
}

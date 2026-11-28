package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRoomModerationConfirmationAndRoleChanges(t *testing.T) {
	calls := make(chan string, 4)
	id := "r_" + strings.Repeat("b", 32)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls <- r.URL.Path
		json.NewEncoder(w).Encode(roomsResponse{Room: &managedRoom{ID: id, OwnerID: "sekai:self", Status: "active", Revision: 2}, Role: "owner"})
	}))
	defer server.Close()
	a := newDevDesktop()
	s := dmTestSession(server.URL, "sekai:self")
	a.pass = s
	a.rooms = roomsState{auth: s, config: roomsResponse{Mode: "on"}, current: &managedRoom{ID: id, Name: "Room", OwnerID: s.profile.ID, Status: "active", Revision: 1}, role: "owner"}
	a.askRoomAction("ban", "sekai:peer", "Peer", "禁止加入")
	if a.rooms.confirm == nil || a.rooms.job != nil {
		t.Fatal("action sent before confirmation")
	}
	a.rooms.confirm = nil
	if len(calls) != 0 {
		t.Fatal("cancel mutated room")
	}
	a.askRoomAction("ban", "sekai:peer", "Peer", "禁止加入")
	a.confirmRoomAction()
	if path := <-calls; path != managedPath(id, "/members/sekai:peer/ban") {
		t.Fatal(path)
	}
	<-a.rooms.job.result
	a.rooms.job.cancel()
	a.rooms.job = nil
	a.askRoomAction("transfer", "sekai:peer", "Peer", "转让房主")
	a.acceptRoomMetadata(managedRoom{ID: id, OwnerID: "sekai:other", Status: "active", Revision: 3})
	a.confirmRoomAction()
	if a.rooms.job != nil || a.rooms.confirm != nil || a.rooms.role != "member" {
		t.Fatal("stale owner action survived transfer")
	}
}

func TestRoomMetadataRejectsOlderHTTPAndWS(t *testing.T) {
	a := newDevDesktop()
	s := dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.pass = s
	id := "r_" + strings.Repeat("c", 32)
	old := managedRoom{ID: id, Name: "Old", OwnerID: s.profile.ID, Status: "active", Revision: 1}
	a.rooms = roomsState{auth: s, current: &old, role: "owner", form: settingsForRoom(old)}
	a.managedChat = managedChatState{auth: s, room: old}
	newer := old
	newer.Name = "Latest"
	newer.Revision = 3
	newer.OwnerID = "sekai:peer"
	a.acceptRoomMetadata(newer)
	job := &roomsJob{action: "get", id: id, cancel: func() {}, result: make(chan roomsResult, 1)}
	job.result <- roomsResult{response: roomsResponse{Room: &old, Role: "owner"}}
	a.rooms.job = job
	ui.NewTester(a.view, 1200, 780).Frame()
	if a.rooms.current.Name != "Latest" || a.rooms.form.Name != "Latest" || a.rooms.role != "member" || a.managedChat.room.Revision != 3 {
		t.Fatal("older HTTP response replaced live metadata")
	}
	a.acceptRoomMetadata(old)
	if a.managedChat.room.Name != "Latest" {
		t.Fatal("older broadcast replaced metadata")
	}
	a.rooms.form.Name = "Unsent edit"
	newer.Revision++
	newer.Description = "Changed remotely"
	a.acceptRoomMetadata(newer)
	if a.rooms.form.Name != "Unsent edit" {
		t.Fatal("broadcast destroyed unsaved form")
	}
	a.closeRooms()
	if len(a.rooms.versions) != 0 {
		t.Fatal("metadata cache survived account reset")
	}
}

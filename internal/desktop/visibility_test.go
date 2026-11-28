package desktop

import (
	"context"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestVisibilityRosterSilentChangesAndSelfIdentity(t *testing.T) {
	a := newDevDesktop()
	a.live = true
	a.connected = true
	self := serverUser{ID: "sekai:self", Name: "自己", Authenticated: true}
	peer := serverUser{ID: "sekai:peer", Name: "同名", Authenticated: true}
	other := serverUser{ID: "sekai:other", Name: "同名", Authenticated: true}
	a.members = []member{memberFor(self), memberFor(peer)}
	a.receive(serverEvent{Type: "room:members", Users: []serverUser{self, peer, other}})
	a.observePresence(true)
	if len(a.offlineRoomMembers()) != 1 || a.offlineRoomMembers()[0].id != other.ID {
		t.Fatal("offline account shown online")
	}
	a.alerts.transitions[other.ID] = presenceChange{Online: true, Due: time.Now().Add(time.Hour)}
	a.receive(serverEvent{Quit: peer.Name, UserID: peer.ID, Silent: true})
	if _, ok := a.alerts.transitions[peer.ID]; ok {
		t.Fatal("visibility rang offline alert")
	}
	if _, ok := a.alerts.transitions[other.ID]; !ok {
		t.Fatal("silent visibility canceled another member's transition")
	}
	a.receive(serverEvent{Type: "room:visibility", UserID: self.ID, Visibility: "hidden"})
	a.receive(serverEvent{Type: "room:members", Users: []serverUser{other}})
	if a.members[0].id != self.ID || len(a.visibleOnlineMembers()) != 0 || len(a.offlineRoomMembers()) != 1 {
		t.Fatal("hidden self leaked or identity lost")
	}
	a.receive(serverEvent{Type: "room:visibility", UserID: other.ID, Visibility: "online"})
	if a.visibility.value != "hidden" {
		t.Fatal("other identity changed visibility")
	}
	tt := ui.NewTester(a.view, 1200, 780)
	if tt.HasText("成员 自己") {
		t.Fatal("hidden self shown in roster")
	}
	a.settingsOpen, a.settingsPage = true, "presence"
	tt.Frame()
	for _, label := range []string{"正常显示", "显示为离线", "从列表隐藏"} {
		if !tt.HasText(label) {
			t.Fatal("visibility choice missing")
		}
	}
	if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
		os.MkdirAll(dir, 0755)
		if err := writeSnapshot(filepath.Join(dir, "visibility-1200.png"), a, 1200, 780); err != nil {
			t.Fatal(err)
		}
	}
}

func TestVisibilityMiniflare(t *testing.T) {
	if os.Getenv("NIGHTCORD_PASS_TEST_URL") == "" {
		t.Skip("run account-backend-smoke.mjs --dm")
	}
	s := dmLogin(t, "native-test-session")
	connect := func() *chatClient {
		time.Sleep(5100 * time.Millisecond) // Shared local IP uses the real five-second limiter.
		token, err := s.access(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		n, err := newChatClient(s.server, accountOrigin, "", "native-visibility", token)
		if err != nil {
			t.Fatal(err)
		}
		n.start()
		t.Cleanup(n.close)
		return n
	}
	first, second := connect(), connect()
	awaitEvent(t, first, func(e serverEvent) bool { return e.Ready })
	awaitEvent(t, second, func(e serverEvent) bool { return e.Ready })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	result, err := first.setVisibility(ctx, "hidden")
	if err != nil || result.UserID != s.profile.ID || result.Visibility != "hidden" {
		t.Fatalf("save: %+v %v", result, err)
	}
	broadcast := awaitEvent(t, second, func(e serverEvent) bool { return e.Type == "room:visibility" })
	if broadcast.Visibility != "hidden" || broadcast.UserID != s.profile.ID {
		t.Fatal("same-account state not synchronized")
	}
	silent := awaitEvent(t, second, func(e serverEvent) bool { return e.Quit != "" })
	if !silent.Silent {
		t.Fatal("visibility fabricated a leave notification")
	}
	roster := awaitEvent(t, second, func(e serverEvent) bool { return e.Type == "room:members" })
	for _, user := range roster.Users {
		if user.ID == s.profile.ID {
			t.Fatal("hidden identity remained in roster")
		}
	}
	third := connect()
	restored := awaitEvent(t, third, func(e serverEvent) bool { return e.Type == "session" })
	if restored.Visibility != "hidden" {
		t.Fatal("visibility not persisted across connections")
	}
	awaitEvent(t, third, func(e serverEvent) bool { return e.Ready })
	result, err = third.setVisibility(ctx, "offline")
	if err != nil || result.Visibility != "offline" {
		t.Fatal("offline", err)
	}
	awaitEvent(t, second, func(e serverEvent) bool { return e.Type == "room:visibility" && e.Visibility == "offline" })
	roster = awaitEvent(t, second, func(e serverEvent) bool { return e.Type == "room:members" })
	if len(roster.Users) != 1 || roster.Users[0].ID != s.profile.ID {
		t.Fatal("offline account missing from known roster")
	}
	if err = third.send("Hidden and offline can still send"); err != nil {
		t.Fatal(err)
	}
	awaitEvent(t, second, func(e serverEvent) bool { return e.Message == "Hidden and offline can still send" })
}

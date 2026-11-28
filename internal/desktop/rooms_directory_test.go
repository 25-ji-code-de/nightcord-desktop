package desktop

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func directoryFixture() *desktop {
	a := newDesktop()
	a.panel = "rooms"
	a.rooms.config = roomsResponse{Mode: "on", Create: true, Discovery: true, Official: []managedRoom{{ID: "nightcord-default", Name: "作业", Description: "Nightcord 官方公共聊天室。"}}}
	a.rooms.public = []managedRoom{{ID: "r_11111111111111111111111111111111", Name: "深夜作业室", Description: "一起完成今晚的计划。", Status: "active"}, {ID: "r_22222222222222222222222222222222", Name: "音楽と創作", Description: "文字交流与作品分享。", Status: "active"}}
	return a
}
func TestMainRoomDirectoryLayoutAndGuestActions(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := directoryFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			for _, label := range []string{"房间大厅", "公开房间", "我的房间", "房间 作业", "创建房间"} {
				if !tt.HasText(label) {
					t.Fatal("missing directory control", label)
				}
			}
			card, _ := tt.Find("房间 作业")
			if card.X < 0 || card.X+card.W > float32(width) {
				t.Fatal("overflow", card)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("rooms-public-%d", width))
			click(t, tt, "我的房间")
			if !tt.HasText("登录后查看已加入的房间") || tt.HasText("房间 作业") {
				t.Fatal("guest private directory")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("rooms-mine-%d", width))
			click(t, tt, "使用 SEKAI Pass 登录")
			if !a.loginOpen {
				t.Fatal("login unavailable")
			}
			a.loginOpen = false
			tt.Frame()
			click(t, tt, "公开房间")
			click(t, tt, "房间 作业")
			if a.panel != "chat" || a.roomName != "nightcord-default" {
				t.Fatal("official destination")
			}
			a.openRoomLobby()
			tt.Frame()
			click(t, tt, "创建房间")
			if !tt.HasText("登录后使用房间功能") {
				t.Fatal("guest creation should request login")
			}
		})
	}
}
func TestMainPublicRoomDiscoveryOmitsCredentials(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/dm/config" {
			paths = append(paths, r.URL.Path)
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("public directory sent account token")
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/rooms/config" {
			fmt.Fprint(w, `{"mode":"on","create":true,"discovery":true,"official":[{"id":"nightcord-default","name":"作业"}]}`)
		} else {
			fmt.Fprint(w, `{"rooms":[]}`)
		}
	}))
	defer server.Close()
	s := dmTestSession(server.URL, "sekai:self")
	for _, path := range []string{"/api/rooms/config", "/api/rooms"} {
		if _, err := roomsRequest(context.Background(), s, accountOrigin, "GET", path, nil); err != nil {
			t.Fatal(err)
		}
	}
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.live = true
	a.openRoomLobby()
	tt := ui.NewTester(a.view, 1200, 640)
	deadline := time.Now().Add(3 * time.Second)
	for a.rooms.job != nil && time.Now().Before(deadline) {
		tt.Advance(20 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	if a.rooms.job != nil || a.rooms.config.Mode != "on" || !tt.HasText("房间 作业") {
		t.Fatal("guest directory did not load", a.rooms.problem)
	}
	if a.pass != nil || a.dm.auth != nil {
		t.Fatal("public discovery created identity")
	}
	// Mutation still requires authentication, even on a public directory session.
	if _, err := roomsRequest(context.Background(), &passSession{server: server.URL}, accountOrigin, "POST", "/api/rooms", map[string]string{}); err == nil {
		t.Fatal("unauthenticated mutation")
	}
	if len(paths) != 4 {
		t.Fatal("unexpected requests", paths)
	}
}

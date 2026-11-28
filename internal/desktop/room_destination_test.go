package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRoomDestinationLoginPreviewAndConfirm(t *testing.T) {
	id, secret := "r_"+strings.Repeat("a", 32), strings.Repeat("b", 64)
	for _, invitation := range []bool{false, true} {
		t.Run(fmt.Sprint(invitation), func(t *testing.T) {
			var config, opened, joined atomic.Int32
			room := managedRoom{ID: id, Name: "登录后返回的房间", Status: "active", OwnerID: "sekai:owner", JoinPolicy: "open"}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				response := roomsResponse{}
				switch r.URL.Path {
				case "/api/dm/config":
					response.Mode = "off"
				case "/api/rooms/config":
					if r.Header.Get("Authorization") != "" {
						t.Error("config sent identity")
					}
					config.Add(1)
					response.Mode = "on"
				case managedPath(id, ""):
					if invitation {
						t.Error("invitation did not use preview")
					}
					opened.Add(1)
					response.Room = &room
				case managedPath(id, "/invites/preview"), managedPath(id, "/invites/accept"):
					var body map[string]string
					json.NewDecoder(r.Body).Decode(&body)
					if !invitation || r.Method != "POST" || body["secret"] != secret || r.Header.Get("Authorization") != "Bearer test" {
						t.Error("bad invitation request")
					}
					response.Room = &room
					if strings.HasSuffix(r.URL.Path, "/accept") {
						joined.Add(1)
						response.Role = "member"
					} else {
						opened.Add(1)
					}
				case managedPath(id, "/join"):
					if invitation {
						t.Error("invitation used public join")
					}
					joined.Add(1)
					response.Room = &room
					response.Role = "member"
				default:
					http.NotFound(w, r)
					return
				}
				json.NewEncoder(w).Encode(response)
			}))
			defer server.Close()
			a := directoryFixture()
			defer a.closeAccountFeatures()
			a.serverURL = server.URL
			a.storagePath = filepath.Join(t.TempDir(), "state.json")
			code := ""
			if invitation {
				code = secret
			}
			a.enterRoomDestination(id, code)
			tt := ui.NewTester(a.view, 760, 640)
			if !tt.HasText("登录后使用房间功能") || a.rooms.job != nil || config.Load() != 0 || opened.Load() != 0 {
				t.Fatal("guest requested protected room")
			}
			click(t, tt, "使用 SEKAI Pass 登录")
			if !a.loginOpen {
				t.Fatal("login unavailable")
			}
			// Same process native OAuth completes with a synthetic local identity.
			s := dmTestSession(server.URL, "sekai:self")
			a.oauth = s.oauth
			a.receive(serverEvent{Type: "session", User: serverUser{ID: "sekai:self", Name: "K", Authenticated: true}})
			awaitPrivateUI(t, tt, func() bool { return a.rooms.current != nil && a.rooms.job == nil })
			if a.roomDestination != nil || a.rooms.current.ID != id || a.panel != "rooms" || !tt.HasText("确认加入") || config.Load() != 1 || opened.Load() != 1 || joined.Load() != 0 {
				t.Fatal("login return / explicit consent", a.rooms.screen, opened.Load(), joined.Load())
			}
			a.persist()
			raw, _ := os.ReadFile(a.storagePath)
			if strings.Contains(string(raw), secret) {
				t.Fatal("invitation persisted")
			}
			click(t, tt, "确认加入")
			awaitPrivateUI(t, tt, func() bool { return a.panel == "room-chat" })
			if joined.Load() != 1 || a.managedChat.room.ID != id || a.rooms.previewSecret != "" || a.rooms.joinSecret != "" {
				t.Fatal("confirmation / secret cleanup")
			}
		})
	}
}

func TestRoomDestinationCancellationAndServerIsolation(t *testing.T) {
	id := "r_" + strings.Repeat("a", 32)
	for _, action := range []string{"lobby", "chat", "logout", "other-server"} {
		t.Run(action, func(t *testing.T) {
			a := directoryFixture()
			defer a.closeAccountFeatures()
			a.serverURL = "http://127.0.0.1:1"
			a.enterRoomDestination(id, strings.Repeat("b", 64))
			switch action {
			case "lobby":
				a.openRoomLobby()
			case "chat":
				a.goChat(false)
			case "logout":
				a.closeAccountFeatures()
			case "other-server":
				a.serverURL = "http://127.0.0.1:2"
				a.resumeRoomDestination()
			}
			if a.roomDestination != nil {
				t.Fatal("stale invitation survived", action)
			}
		})
	}
}

func TestRoomDestinationGuestScreens(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := directoryFixture()
			a.messages = nil
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			click(t, tt, "房间 深夜作业室")
			tt.Frame()
			b, ok := tt.Find("房间加入状态")
			if !ok || b.X < 0 || b.X+b.W > float32(width) || !tt.HasText("使用 SEKAI Pass 登录") {
				t.Fatal("guest state layout", b)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-entry-login-%d", width))
			click(t, tt, "返回大厅")
			if a.roomDestination != nil {
				t.Fatal("back retained secret")
			}
			click(t, tt, "创建房间")
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("room-create-login-%d", width))
		})
	}
}

func TestRoomDestinationFailureRetryAndExistingMember(t *testing.T) {
	id, secret := "r_"+strings.Repeat("a", 32), strings.Repeat("b", 64)
	var calls, preview atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/rooms/config":
			calls.Add(1)
			if fail.Load() {
				w.WriteHeader(503)
				fmt.Fprint(w, `{"code":"temporary"}`)
				return
			}
			fmt.Fprint(w, `{"mode":"on"}`)
		case managedPath(id, "/invites/preview"):
			preview.Add(1)
			json.NewEncoder(w).Encode(roomsResponse{Room: &managedRoom{ID: id, Name: "已加入", Status: "active", OwnerID: "sekai:owner"}, Role: "member"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.enterRoomDestination(id, secret)
	tt := ui.NewTester(a.view, 760, 640)
	awaitPrivateUI(t, tt, func() bool { return a.rooms.problem != "" && a.rooms.job == nil })
	tt.Advance(time.Second)
	if calls.Load() != 1 || a.roomDestination != nil || !tt.HasText("重试") {
		t.Fatal("failure automatically repeated", calls.Load())
	}
	fail.Store(false)
	click(t, tt, "重试")
	awaitPrivateUI(t, tt, func() bool { return a.panel == "room-chat" })
	// Entering the existing room starts the transport, which independently
	// refreshes its public capability config before the local websocket.
	if calls.Load() < 2 || calls.Load() > 3 || preview.Load() != 1 || a.rooms.previewSecret != "" || a.rooms.joinSecret != "" {
		t.Fatal("existing member did not directly enter / clean secret", calls.Load(), preview.Load(), a.rooms.previewSecret != "", a.rooms.joinSecret != "", a.rooms.enterID, a.panel)
	}
}

func TestRoomDestinationCancelInFlight(t *testing.T) {
	arrived, cancelled := make(chan struct{}, 1), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
		cancelled <- struct{}{}
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.serverURL = server.URL
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.enterRoomDestination("r_"+strings.Repeat("a", 32), strings.Repeat("b", 64))
	job := a.rooms.job
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("request absent")
	}
	a.goChat(false)
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("navigation did not cancel")
	}
	tt := ui.NewTester(a.view, 760, 640)
	tt.Advance(time.Second)
	if a.panel != "chat" || a.roomDestination != nil || a.rooms.job != nil || job == nil || a.rooms.joinSecret != "" || a.rooms.previewSecret != "" {
		t.Fatal("late request returned to room")
	}
}

package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDirectoryPagesCacheRetryAndCredentialBoundaries(t *testing.T) {
	var mu sync.Mutex
	paths := []string{}
	var fail atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.RequestURI())
		mu.Unlock()
		mine := r.URL.Path == "/api/me/rooms"
		if mine != (r.Header.Get("Authorization") != "") {
			t.Error("credential boundary", r.URL.Path)
		}
		if r.URL.Path == "/api/rooms/config" {
			json.NewEncoder(w).Encode(roomsResponse{Mode: "on", Discovery: true, Create: true})
			return
		}
		if fail.Swap(false) {
			w.WriteHeader(503)
			fmt.Fprint(w, `{"code":"unavailable"}`)
			return
		}
		name, next, id := "第一页", "next&+", strings.Repeat("a", 32)
		if r.URL.Query().Get("cursor") != "" {
			name, next, id = "第二页", "", strings.Repeat("b", 32)
		}
		if mine {
			name = "我的" + name
		}
		json.NewEncoder(w).Encode(roomsResponse{Rooms: []managedRoom{{ID: "r_" + id, Name: name, Status: "active"}}, Cursor: next})
	}))
	defer server.Close()
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(paths) }
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.rooms.auth = a.pass
	a.serverURL = server.URL
	a.panel = "rooms"
	a.loadRoomDirectory(false, "", false)
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.problem != "" || len(a.rooms.public) != 1 || a.rooms.public[0].Name != "第一页" || count() != 2 || !tt.HasText("下一页") {
		t.Fatal("first page fetched too much", a.rooms.problem, count())
	}
	if !tt.Focused("房间大厅") {
		t.Fatal("page title did not get focus")
	}
	click(t, tt, "下一页")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if count() != 3 || tt.HasText("房间 第一页") || !tt.HasText("房间 第二页") || !tt.HasText("返回首页") || tt.HasText("下一页") {
		t.Fatal("page replacement", count(), tt.Texts())
	}
	click(t, tt, "返回首页")
	if a.rooms.job != nil || count() != 3 || !tt.HasText("房间 第一页") {
		t.Fatal("fresh page cache missed")
	}
	click(t, tt, "我的房间")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if count() != 4 || !tt.HasText("房间 我的第一页") || tt.HasText("房间 第一页") {
		t.Fatal("filter fetched wrong directory")
	}
	fail.Store(true)
	click(t, tt, "下一页")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.problem == "" || a.rooms.directory.cursor != "next&+" || len(a.rooms.mine) != 0 || !tt.HasText("重试") {
		t.Fatal("failed page lost retry cursor")
	}
	click(t, tt, "重试")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if !tt.HasText("房间 我的第二页") || a.rooms.problem != "" || count() != 6 {
		t.Fatal("retry loaded wrong page", count(), a.rooms.problem)
	}
	click(t, tt, "刷新列表")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if a.rooms.directory.cursor != "" || count() != 7 || !tt.HasText("房间 我的第一页") {
		t.Fatal("refresh did not return to first page")
	}
	key := roomDirectoryKey{mine: false, cursor: ""}
	cached := a.rooms.directory.cache[key]
	cached.at = time.Now().Add(-time.Minute)
	a.rooms.directory.cache[key] = cached
	click(t, tt, "公开房间")
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if count() != 8 {
		t.Fatal("expired cache not renewed", count())
	}
	a.closeAccountFeatures()
	if len(a.rooms.directory.cache) != 0 || len(a.rooms.public) != 0 || len(a.rooms.mine) != 0 {
		t.Fatal("account data retained")
	}
}

func TestDirectoryCancellationAndInvalidCursor(t *testing.T) {
	start, canceled := make(chan struct{}, 1), make(chan struct{}, 1)
	var block atomic.Bool
	block.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/rooms" {
			json.NewEncoder(w).Encode(roomsResponse{Mode: "off"})
			return
		}
		if block.Load() {
			start <- struct{}{}
			<-r.Context().Done()
			canceled <- struct{}{}
			return
		}
		json.NewEncoder(w).Encode(roomsResponse{Cursor: r.URL.Query().Get("cursor")})
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.panel = "rooms"
	a.live = true
	a.serverURL = server.URL
	a.rooms.config = roomsResponse{Mode: "on", Discovery: true}
	a.loadRoomDirectory(false, "", false)
	tt := ui.NewTester(a.view, 760, 640)
	select {
	case <-start:
	case <-time.After(3 * time.Second):
		t.Fatal("load not started")
	}
	if !tt.HasText("正在加载房间列表…") {
		t.Fatal("missing loading state")
	}
	click(t, tt, "我的房间")
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("filter did not cancel public load")
	}
	if a.rooms.job != nil || !tt.HasText("登录后查看已加入的房间") {
		t.Fatal("guest private request")
	}
	block.Store(false)
	a.loadRoomDirectory(false, "repeat", true)
	awaitPrivateUI(t, tt, func() bool { return a.rooms.job == nil })
	if !strings.Contains(a.rooms.problem, "未前进") || tt.HasText("下一页") {
		t.Fatal("looping cursor accepted")
	}
	a.loadRoomDirectory(false, strings.Repeat("x", 201), true)
	if a.rooms.job != nil || !strings.Contains(a.rooms.problem, "无效") {
		t.Fatal("oversize cursor requested")
	}
}

func TestDirectoryPageScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := directoryFixture()
			defer a.closeAccountFeatures()
			a.rooms.public = a.rooms.public[:1]
			a.rooms.directory = roomDirectoryState{cursor: "previous", next: "next", loaded: true}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			if width <= 360 {
				a.rooms.scroll.Y = 10000
				tt.Frame()
				button, _ := tt.Find("下一页")
				a.rooms.scroll.Y -= 612 - (button.Y + button.H)
				tt.Frame()
			}
			tt.Advance(200 * time.Millisecond)
			for _, label := range []string{"返回首页", "下一页"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 0 || r.X+r.W > float32(width) {
					t.Fatal("pagination overflow", label, r)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("rooms-pages-%d", width))
		})
	}
}

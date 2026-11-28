package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func mainDMFixture() *desktop {
	a := privateFixture("dm")
	a.devFeatures = false
	a.closeManagedChat()
	d := &a.dm
	id := strings.Repeat("a", 64)
	d.mode = "on"
	d.selected = id
	d.status = ""
	d.dirty = false
	d.historyLoaded = true
	a.pass.profile.DisplayName = "K"
	d.conversations = []dmConversation{
		{ID: id, OwnerID: a.pass.profile.ID, Peer: roomProfile{ID: "sekai:peer", DisplayName: "雪", Username: "yuki"}, State: "accepted", UpdatedAt: 1795910400000, LastSeq: 2, Unread: 2},
		{ID: strings.Repeat("b", 64), OwnerID: a.pass.profile.ID, Peer: roomProfile{ID: "sekai:request", DisplayName: "奏"}, Initiator: "sekai:request", State: "pending", LastSeq: 1, Unread: 1},
		{ID: strings.Repeat("c", 64), OwnerID: a.pass.profile.ID, Peer: roomProfile{ID: "sekai:hidden", DisplayName: "絵名"}, State: "accepted", Hidden: true, LastSeq: 1},
	}
	d.messages = []dmMessage{{Seq: 1, SenderID: "sekai:peer", Timestamp: 1795910400000, Kind: "text", Text: "一起完成今晚的计划。"}, {Seq: 2, SenderID: a.pass.profile.ID, Timestamp: 1795910460000, Kind: "text", Text: "好，我已经准备好了。"}}
	d.readAt = time.Now().Add(time.Hour)
	d.syncInitialized = true
	d.syncedSeq = 2
	for i := range d.conversations {
		d.conversations[i].ReadSeq = d.conversations[i].LastSeq
	}
	return a
}
func TestMainDMModeNavigationAndSurface(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			messages := append([]dmMessage(nil), a.dm.messages...)
			for _, state := range []string{"list", "thread", "request", "hidden", "read-only", "menu", "off"} {
				d := &a.dm
				d.messages = append([]dmMessage(nil), messages...)
				d.filter = "all"
				d.listOnly = state == "list"
				d.selected = strings.Repeat("a", 64)
				d.mode = "on"
				d.settingsMenuOpen = false
				if state == "request" {
					d.selected = strings.Repeat("b", 64)
					d.filter = "requests"
					d.messages = []dmMessage{{Seq: 1, SenderID: "sekai:request", Kind: "text", Timestamp: 1795910400000, Text: "你好，可以一起交流吗？"}}
				}
				if state == "hidden" {
					d.selected = strings.Repeat("c", 64)
					d.filter = "hidden"
					d.messages = nil
				}
				if state == "read-only" || state == "off" {
					d.mode = state
				}
				tt.Frame()
				if state == "thread" {
					if !tt.HasText("私信输入框") || !tt.HasText("会话设置") {
						t.Fatal("missing main thread")
					}
				}
				if state == "request" {
					if !tt.HasText("接受请求") || !tt.HasText("拒绝请求") || tt.HasText("私信输入框") {
						t.Fatal("request controls")
					}
				}
				if state == "hidden" && tt.HasText("私信输入框") {
					t.Fatal("hidden composer")
				}
				if state == "read-only" && tt.HasText("私信输入框") {
					t.Fatal("read-only composer")
				}
				if state == "menu" {
					click(t, tt, "会话设置")
					if !tt.HasText("隐藏会话") {
						t.Fatal("menu missing")
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("dm-%s-%d", state, width))
			}
			a.dm.mode = "on"
			a.privatePicker = privatePickerState{}
			a.drawerOpen = false
			a.dm.settingsMenuOpen = false
			a.panel = "chat"
			tt.Frame()
			if width <= 768 {
				a.drawerOpen = true
				tt.Frame()
			}
			click(t, tt, "私信")
			if a.panel != "dm" {
				t.Fatal("on mode disabled")
			}
			a.dm.mode = "off"
			a.panel = "chat"
			tt.Frame()
			if width <= 768 {
				a.drawerOpen = true
				tt.Frame()
			}
			click(t, tt, "私信（暂未开放）")
			if a.panel != "chat" {
				t.Fatal("off mode enabled")
			}
		})
	}
}
func TestMainDMPublicCapabilitiesAndLogout(t *testing.T) {
	for _, mode := range []string{"on", "read-only", "off"} {
		t.Run(mode, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/dm/config" || r.Header.Get("Authorization") != "" {
					t.Error("capability request leaked credentials", r.URL.Path)
				}
				json.NewEncoder(w).Encode(dmResponse{Mode: mode})
			}))
			defer server.Close()
			a := newDesktop()
			a.serverURL = server.URL
			a.live = true
			tt := ui.NewTester(a.view, 1200, 640)
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				tt.Frame()
				if a.dmConfig.result == nil {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if a.dmMode() != mode || a.dmAvailable() != (mode != "off") {
				t.Fatal("mode not applied", a.dmMode())
			}
			a.closeAccountFeatures()
			if a.dmMode() != mode {
				t.Fatal("logout reset public capability")
			}
			if _, err := dmRequest(context.Background(), dmTestSession(server.URL, "sekai:self"), accountOrigin, "GET", "/api/dm/config", nil); err != nil {
				t.Fatal(err)
			}
			a.serverURL = "http://127.0.0.1:1"
			if a.dmAvailable() {
				t.Fatal("capability crossed servers")
			}
		})
	}
}
func TestMainDMNavigationKeepsManagedAndPublicState(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	a.dm = dmState{auth: a.pass, mode: "on", drafts: map[string]*dmDraft{}}
	a.managedDraft().Text = "用户房草稿"
	a.draft = "公共草稿"
	conn := a.managedChat.conn
	book := readingBookmark{ID: 123, Offset: 4}
	a.reading.previous = book
	a.openDM()
	if a.panel != "dm" || a.managedChat.conn != conn || a.managedDraft().Text != "用户房草稿" || a.draft != "公共草稿" || a.reading.previous != book {
		t.Fatal("DM opening changed room state")
	}
	a.goCurrentChat(false)
	if a.panel != "room-chat" || a.managedChat.conn != conn {
		t.Fatal("return lost managed room")
	}
}

func TestMainDMKeyboardAndManagedReturn(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 360, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click(t, tt, "会话设置")
	tt.Key(0, ui.KeyEscape)
	if a.panel != "dm" || a.dm.settingsMenuOpen {
		t.Fatal("menu Escape closed conversation")
	}
	tt.Key(0, ui.KeyEscape)
	if !a.dm.listOnly || a.panel != "dm" {
		t.Fatal("compact Escape did not return list")
	}
	click(t, tt, "私信管理")
	click(t, tt, "私信请求")
	tt.Key(0, ui.KeyEscape)
	if a.dm.filter != "all" || a.panel != "dm" {
		t.Fatal("filter Escape left DM")
	}
	b := mainManagedFixture()
	defer b.closeAccountFeatures()
	b.dm = dmState{auth: b.pass, mode: "on", drafts: map[string]*dmDraft{}}
	b.openDM()
	conn := b.managedChat.conn
	bt := ui.NewTester(b.view, 1200, 640)
	click(t, bt, "收起成员列表")
	if b.panel != "room-chat" || b.managedChat.conn != conn {
		t.Fatal("member navigation disconnected managed room")
	}
}

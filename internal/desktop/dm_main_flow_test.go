package desktop

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMainDMRequestsSendReadHideAndPagination(t *testing.T) {
	var mu sync.Mutex
	id := strings.Repeat("a", 64)
	cv := dmConversation{ID: id, OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, State: "pending", Initiator: "sekai:peer", LastSeq: 2, Incoming: 2, Unread: 2, Version: 1}
	messages := []dmMessage{{Seq: 1, SenderID: "sekai:peer", Kind: "text", Text: "最早消息", Timestamp: 1795910300000}, {Seq: 2, SenderID: "sekai:peer", Kind: "text", Text: "你好", Timestamp: 1795910400000}}
	revision := int64(1)
	readCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") == "" {
			t.Error("missing protected authorization")
		}
		out := dmResponse{Revision: revision}
		switch {
		case r.URL.Path == "/api/dm/conversations":
			out.Conversations = []dmConversation{cv}
		case strings.HasSuffix(r.URL.Path, "/accept"):
			cv.State = "accepted"
			cv.Version++
			revision++
		case strings.HasSuffix(r.URL.Path, "/reject"):
			cv.State = "rejected"
			cv.Version++
			revision++
		case strings.HasSuffix(r.URL.Path, "/hide"):
			var v struct{ Hidden bool }
			json.NewDecoder(r.Body).Decode(&v)
			cv.Hidden = v.Hidden
			revision++
		case strings.HasSuffix(r.URL.Path, "/refuse"):
			var v struct{ RefuseIncoming bool }
			json.NewDecoder(r.Body).Decode(&v)
			cv.RefuseIncoming = v.RefuseIncoming
			cv.Version++
			revision++
		case strings.HasSuffix(r.URL.Path, "/read"):
			var v struct{ Seq int64 }
			json.NewDecoder(r.Body).Decode(&v)
			cv.ReadSeq = v.Seq
			cv.ReadIncoming = cv.Incoming
			cv.Unread = 0
			revision++
			readCalls++
		case r.Method == "POST":
			var body struct {
				Text, Kind, ClientMessageID string
				ReplyTo                     int64
			}
			json.NewDecoder(r.Body).Decode(&body)
			cv.LastSeq++
			cv.Version++
			revision++
			m := dmMessage{Seq: cv.LastSeq, SenderID: "sekai:self", Kind: body.Kind, Text: body.Text, ClientID: body.ClientMessageID, ReplyTo: body.ReplyTo, Timestamp: 1795910460000}
			messages = append(messages, m)
			out.Message = &m
		default:
			if !cv.Hidden {
				if r.URL.Query().Get("before") != "" {
					out.Messages = messages[:1]
				} else if r.URL.Query().Get("after") == "" {
					out.Messages = messages[1:]
					out.More = true
				} else {
					out.Messages = messages
				}
			}
		}
		snapshot := cv
		out.Conversation = &snapshot
		out.Revision = revision
		json.NewEncoder(w).Encode(out)
	}))
	defer server.Close()
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.serverURL = server.URL
	a.panel = "dm"
	a.dm = dmState{auth: a.pass, origin: accountOrigin, mode: "on", ready: true, conversations: []dmConversation{cv}, drafts: map[string]*dmDraft{}}
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.selectDM(id)
	awaitPrivateUI(t, tt, func() bool { return a.dm.job == nil && !a.dm.dirty })
	click(t, tt, "拒绝请求")
	awaitPrivateUI(t, tt, func() bool { return a.dmSelected().State == "rejected" && a.dm.job == nil && !a.dm.dirty })
	click(t, tt, "重新允许交流")
	awaitPrivateUI(t, tt, func() bool { return a.dmSelected().State == "accepted" && a.dm.job == nil && !a.dm.dirty })
	if a.dm.filter != "all" || !tt.HasText("私信输入框") {
		t.Fatal("accepted request not promoted")
	}
	a.dmDraft().Text = "回复 😀"
	a.dmDraft().ReplyTo = 2
	a.dmSend()
	awaitPrivateUI(t, tt, func() bool { return a.dm.job == nil && !a.dm.dirty && len(a.dm.outgoing[id]) == 0 })
	if a.dmDraft().Text != "" || a.dm.messages[len(a.dm.messages)-1].ReplyTo != 2 {
		t.Fatal("send acknowledgement lost reply or draft")
	}
	a.dm.more = true
	click(t, tt, "加载更早的消息")
	awaitPrivateUI(t, tt, func() bool { return a.dm.job == nil && !a.dm.dirty })
	if a.dm.messages[0].Seq != 1 {
		t.Fatal("pagination lost older message")
	}
	click(t, tt, "会话设置")
	click(t, tt, "拒收消息")
	awaitPrivateUI(t, tt, func() bool { return a.dmSelected().RefuseIncoming && a.dm.job == nil && !a.dm.dirty })
	click(t, tt, "会话设置")
	click(t, tt, "隐藏会话")
	awaitPrivateUI(t, tt, func() bool { return a.dmSelected().Hidden && a.dm.job == nil && !a.dm.dirty })
	if len(a.dm.messages) != 0 || a.dmUnread() != 0 || tt.HasText("私信输入框") {
		t.Fatal("hidden content visible")
	}
	click(t, tt, "恢复显示")
	awaitPrivateUI(t, tt, func() bool { return !a.dmSelected().Hidden && a.dm.job == nil && !a.dm.dirty })
	if len(a.dm.messages) == 0 {
		t.Fatal("restore did not reload history")
	}
	a.flushDMReads()
	awaitPrivateUI(t, tt, func() bool { return len(a.dm.reads) == 0 })
	mu.Lock()
	reads := readCalls
	mu.Unlock()
	if reads == 0 {
		t.Fatal("read synchronization not sent")
	}
}
func TestMainDMBackgroundRevisionsAndAttention(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	d := &a.dm
	cv := d.conversations[0]
	cv.Incoming = 3
	cv.Version = 2
	cv.LastSeq = 3
	a.windowAway = true
	a.dmChanged(cv, 2, false)
	if d.toast == nil {
		t.Fatal("background current conversation did not notify")
	}
	d.toast = nil
	a.dmChanged(cv, 2, false)
	if d.toast != nil {
		t.Fatal("replayed revision notified")
	}
	cv.Incoming++
	cv.LastSeq++
	cv.Version++
	a.dmChanged(cv, 3, true)
	if d.toast != nil {
		t.Fatal("silent update notified")
	}
	cv.Hidden = true
	a.dmChanged(cv, 4, true)
	old := cv
	old.Hidden = false
	a.dmChanged(old, 2, false)
	if !a.dmSelected().Hidden || len(d.messages) > 0 {
		t.Fatal("old revision restored hidden content")
	}
	a.closeAccountFeatures()
	if len(a.dm.conversations) > 0 || a.dm.toast != nil {
		t.Fatal("logout retained DM")
	}
}
func TestMainDMReadNeedsVisibleSyncedThread(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	d := &a.dm
	// All of these states must suppress implicit read synchronization.
	for _, state := range []string{"list", "dialog", "away", "history"} {
		d.compact = true
		d.listOnly = state == "list"
		a.settingsOpen = state == "dialog"
		a.windowAway = state == "away"
		d.jump.active = state == "history"
		if a.viewingMessages("dm") {
			t.Fatal("marked invisible messages read", state)
		}
	}
	d.listOnly = false
	a.settingsOpen = false
	a.windowAway = false
	d.jump.active = false
	a.managedChat.auth = a.pass
	a.managedChat.room.ID = "fixture"
	if a.currentAlertScope() != a.alertScopeFor("dm", d.selected) {
		t.Fatal("DM alerts used managed room settings")
	}
	d.readAt = time.Now().Add(time.Hour)
}

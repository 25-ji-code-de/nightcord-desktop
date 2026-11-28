package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestDMOptimisticConcurrentSendRetryAndGap(t *testing.T) {
	id := strings.Repeat("a", 64)
	requests := make(chan dmMessage, 8)
	release := make(chan struct{})
	var mu sync.Mutex
	attempts := map[string]int{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			json.NewEncoder(w).Encode(dmResponse{})
			return
		}
		var m dmMessage
		json.NewDecoder(r.Body).Decode(&m)
		requests <- m
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		mu.Lock()
		attempts[m.ClientID]++
		attempt := attempts[m.ClientID]
		mu.Unlock()
		if m.Text == "第二条 😀" && attempt == 1 {
			w.WriteHeader(503)
			json.NewEncoder(w).Encode(dmResponse{Code: "temporary"})
			return
		}
		m.SenderID = "sekai:self"
		m.Timestamp = 1795910400000
		m.Seq = 3
		if m.Text == "第二条 😀" {
			m.Seq = 4
		}
		cv := dmConversation{ID: id, OwnerID: m.SenderID, Peer: roomProfile{ID: "sekai:peer"}, State: "accepted", LastSeq: m.Seq, Version: m.Seq}
		json.NewEncoder(w).Encode(dmResponse{Conversation: &cv, Message: &m, Revision: m.Seq})
	}))
	defer server.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.dm.auth = a.pass
	d := &a.dm
	d.messages = d.messages[:1]
	d.syncedSeq = 1
	d.syncInitialized = true
	d.refreshAt = time.Now().Add(time.Hour)
	tt := ui.NewTester(a.view, 1200, 640)
	click(t, tt, "私信输入框")
	tt.Type("第一条")
	tt.Key(0, ui.KeyEnter)
	if a.dmDraft().Text != "" || len(d.outgoing[id]) != 1 || !tt.Focused("私信输入框") {
		t.Fatal("first submit did not release editor")
	}
	tt.Type("第二条 😀")
	tt.Key(0, ui.KeyEnter)
	if len(d.outgoing[id]) != 2 || a.dmDraft().ClientID != "" {
		t.Fatal("second send blocked")
	}
	first, second := <-requests, <-requests
	if first.ClientID == second.ClientID || first.ClientID == "" {
		t.Fatal("message IDs not unique")
	}
	tt.Type("接着写草稿")
	a.settingsOpen = true
	close(release)
	awaitPrivateUI(t, tt, func() bool { return len(d.outgoing[id]) == 1 && d.outgoing[id][0].job == nil })
	if d.syncedSeq != 1 || len(d.messages) != 2 || d.messages[1].Seq != 3 {
		t.Fatal("ACK skipped peer gap", d.syncedSeq)
	}
	if a.dmDraft().Text != "接着写草稿" || !a.settingsOpen {
		t.Fatal("late ACK changed draft or dialog")
	}
	failed := d.outgoing[id][0]
	original := failed.draft.payload()
	a.startDMSend(failed)
	retry := <-requests
	if retry.ClientID != original["clientMessageId"] || retry.Text != original["text"] {
		t.Fatal("retry payload changed")
	}
	awaitPrivateUI(t, tt, func() bool { return len(d.outgoing[id]) == 0 })
	a.mergeDM([]dmMessage{{Seq: 2, SenderID: "sekai:peer", Text: "不能跳过的消息", Kind: "text"}})
	if d.syncedSeq != 4 || len(d.messages) != 4 {
		t.Fatal("gap did not become contiguous")
	}
}
func TestDMOptimisticHistoryConfirmationAndAccountCancel(t *testing.T) {
	request := make(chan dmMessage, 2)
	canceled := make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m dmMessage
		json.NewDecoder(r.Body).Decode(&m)
		request <- m
		<-r.Context().Done()
		canceled <- struct{}{}
	}))
	defer server.Close()
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.dm.auth = a.pass
	a.dmDraft().Text = "等待确认"
	a.dmSend()
	m := <-request
	if len(a.dm.outgoing[a.dm.selected]) != 1 {
		t.Fatal("missing pending row")
	}
	m.Seq = 3
	m.SenderID = a.pass.profile.ID
	a.mergeDM([]dmMessage{m})
	if len(a.dm.outgoing[a.dm.selected]) != 0 {
		t.Fatal("history did not reconcile pending send")
	}
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("confirmed pending request not cancelled")
	}
	a.dmDraft().Text = "退出时取消"
	a.dmSend()
	<-request
	a.closeAccountFeatures()
	select {
	case <-canceled:
	case <-time.After(time.Second):
		t.Fatal("logout left send in flight")
	}
	if len(a.dm.outgoing) > 0 {
		t.Fatal("logout retained queue")
	}
}
func TestDMOptimisticRowsAndScope(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			id := a.dm.selected
			a.dm.outgoing = map[string][]*dmOutgoing{id: {
				{conversation: id, draft: dmDraft{Text: "第一条，正在发送…", Kind: "text", WireText: "第一条，正在发送…", ClientID: "pending-one"}, job: &dmJob{cancel: func() {}, result: make(chan dmResult, 1)}},
				{conversation: id, draft: dmDraft{Text: "第二条等待重试", Kind: "text", WireText: "第二条等待重试", ClientID: "pending-two", ReplyTo: 1, ReplyLabel: "雪：一起完成今晚的计划。"}, problem: "连接中断，发送结果未确认。"},
			}}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			a.dm.list.ScrollToEnd()
			tt.Frame()
			if !tt.HasText("发送中…") || !tt.HasText("重试私信 pending-two") || !tt.HasText("私信输入框") {
				t.Fatal("pending UI missing")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("dm-pending-%d", width))
			a.dmDraft().Text = "另写一条"
			a.dm.conversations[0].Hidden = true
			tt.Frame()
			if tt.HasText("第一条，正在发送…") || tt.HasText("重试私信 pending-two") {
				t.Fatal("hidden pending content exposed")
			}
			a.dm.selected = strings.Repeat("b", 64)
			tt.Frame()
			if tt.HasText("第一条，正在发送…") {
				t.Fatal("queue crossed conversation")
			}
		})
	}
}

func TestDMOptimisticRefreshFetchesPeerGap(t *testing.T) {
	id := strings.Repeat("a", 64)
	queries := make(chan string, 8)
	read := make(chan int64, 4)
	cv := dmConversation{ID: id, OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer"}, State: "accepted", LastSeq: 4, Incoming: 2, Version: 4, ReadSeq: 1, ReadIncoming: 1, Unread: 1}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := dmResponse{Conversation: &cv, Revision: 4}
		switch {
		case r.URL.Path == "/api/dm/conversations":
			out.Conversations = []dmConversation{cv}
		case strings.HasSuffix(r.URL.Path, "/read"):
			var body struct{ Seq int64 }
			json.NewDecoder(r.Body).Decode(&body)
			read <- body.Seq
			snapshot := cv
			snapshot.ReadSeq, snapshot.ReadIncoming, snapshot.Unread = body.Seq, 2, 0
			out.Conversation = &snapshot
		case r.URL.Query().Get("after") == "1":
			queries <- "1"
			out.Messages = []dmMessage{{Seq: 2, SenderID: "sekai:peer", Kind: "text", Text: "历史缺口"}}
			out.More = true
		case r.URL.Query().Get("after") == "4":
			queries <- "4"
		default:
			t.Error("wrong gap cursor", r.URL.String())
		}
		json.NewEncoder(w).Encode(out)
	}))
	defer server.Close()
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.dm.auth = a.pass
	d := &a.dm
	d.messages = d.messages[:1]
	d.syncedSeq = 1
	d.conversations[0] = cv
	// Independent ACKs arrive in reverse order, while peer sequence 2 is absent.
	a.mergeDM([]dmMessage{{Seq: 4, SenderID: "sekai:self", Text: "later ACK"}, {Seq: 3, SenderID: "sekai:self", Text: "earlier ACK"}})
	d.dirty = true
	tt := ui.NewTester(a.view, 1200, 640)
	awaitPrivateUI(t, tt, func() bool { return d.job == nil && !d.dirty && d.syncedSeq == 4 })
	if <-queries != "1" || <-queries != "4" || len(d.messages) != 4 || d.messages[1].Text != "历史缺口" {
		t.Fatal("refresh skipped or duplicated gap")
	}
	d.list.ScrollToEnd()
	tt.Frame()
	a.flushDMReads()
	awaitPrivateUI(t, tt, func() bool { return len(d.reads) == 0 })
	select {
	case seq := <-read:
		if seq != 4 {
			t.Fatal("read used incomplete tail", seq)
		}
	case <-time.After(time.Second):
		t.Fatal("complete tail not marked read")
	}
}

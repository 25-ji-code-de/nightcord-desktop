package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func awaitPrivateUI(t *testing.T, tt *ui.Tester, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("private UI did not settle")
		}
		time.Sleep(5 * time.Millisecond)
		tt.Frame()
	}
}

func TestManagedMentionCompletionIdentity(t *testing.T) {
	for _, width := range []int{760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			var calls atomic.Int32
			member := func(id, status string) managedMember {
				return managedMember{roomProfile: roomProfile{ID: "sekai:" + id, DisplayName: "雪", Authenticated: true}, Status: status}
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if r.Header.Get("Authorization") == "" || !strings.HasSuffix(r.URL.Path, "/members") {
					t.Error("wrong member request")
				}
				if r.URL.Query().Get("cursor") == "" {
					json.NewEncoder(w).Encode(roomsResponse{Members: []managedMember{member("a", "active"), member("self", "active"), member("banned", "banned")}, Cursor: "page2"})
				} else {
					json.NewEncoder(w).Encode(roomsResponse{Members: []managedMember{member("b", "active"), member("a", "active")}})
				}
			}))
			defer server.Close()
			a := privateFixture("room-chat")
			defer a.closeAccountFeatures()
			a.pass = dmTestSession(server.URL, "sekai:self")
			a.dm.auth, a.managedChat.auth = a.pass, a.pass
			a.managedChat.online = []string{"sekai:b"}
			d := a.managedDraft()
			d.ReplyTo, d.ReplyLabel = 1, "雪：一起听吧"
			height := 780
			if width == 760 {
				height = 540
			}
			tt := ui.NewTester(a.view, width, height)
			click(t, tt, "用户房消息输入")
			tt.Type("前文 😀 @雪")
			awaitPrivateUI(t, tt, func() bool { return a.managedChat.mentions.loaded })
			opts := a.privateCompletionOptions(d)
			if len(opts) != 2 || opts[0].person.id != "sekai:b" || calls.Load() != 2 {
				t.Fatalf("members not scoped/deduped/sorted: %+v", opts)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("identity-mention-%d", width))
			click(t, tt, "提及候选 sekai:a")
			if !strings.Contains(d.Text, ":sekai:a>") || managedDisplayText(d.Text) != "前文 😀 @雪 " || d.ReplyTo != 1 || !tt.Focused("用户房消息输入") {
				t.Fatal("mention lost ID, Unicode or focus", d.Text)
			}
			tt.Key(0, ui.KeyEnter)
			cmd := recoveryCommand(t, a.managedChat.conn)
			if cmd["text"] != d.Text || cmd["replyTo"] != int64(1) || cmd["type"] != "send" {
				t.Fatal("wire mention/reply changed", cmd)
			}
			// A frozen send cannot be edited by a previous candidate callback.
			if a.choosePrivateCompletion(d, opts[0], nil) {
				t.Fatal("changed pending send")
			}
			a.panel = "dm"
			dm := a.dmDraft()
			dm.Text, dm.start, dm.end = "@雪", 2, 2
			a.syncPrivateCompletion(dm)
			if dm.complete.state.kind != "" {
				t.Fatal("room roster leaked into DM")
			}
		})
	}
}

func TestManagedMentionFailureAndCancellation(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	d := &a.managedChat
	tt := ui.NewTester(a.view, 760, 540)
	ctx, cancel := context.WithCancel(context.Background())
	job := &roomsJob{id: d.room.ID, cancel: cancel, result: make(chan roomsResult, 1)}
	d.mentions.job = job
	a.clearManagedMentions()
	if ctx.Err() == nil {
		t.Fatal("member request not cancelled")
	}
	job.result <- roomsResult{members: []managedMember{{roomProfile: roomProfile{ID: "sekai:old", DisplayName: "old"}, Status: "active"}}}
	tt.Frame()
	if len(d.mentions.members) != 0 {
		t.Fatal("old member result leaked")
	}
	d.mentions.job = &roomsJob{id: d.room.ID, cancel: func() {}, result: make(chan roomsResult, 1)}
	d.mentions.job.result <- roomsResult{err: &roomsError{Code: "not_found", Status: 404}}
	tt.Frame()
	if !d.blocked || d.ready || d.mentions.job != nil {
		t.Fatal("revoked member access retained chat")
	}
}

func TestManagedMentionPendingDoesNotSend(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	d := &a.managedChat
	d.mentions.job = &roomsJob{id: d.room.ID, cancel: func() {}, result: make(chan roomsResult, 1)}
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "用户房消息输入")
	tt.Type("@雪")
	tt.Key(0, ui.KeyEnter)
	if a.managedDraft().ClientID != "" || len(d.conn.commands) != 0 {
		t.Fatal("Enter sent while resolving identity")
	}
	d.mentions.job.result <- roomsResult{err: fmt.Errorf("成员读取失败")}
	tt.Frame()
	if !tt.HasText("重试读取成员") {
		t.Fatal("member error cannot be retried")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.panel != "room-chat" || a.managedDraft().Text != "@雪" {
		t.Fatal("error dismissal lost draft")
	}
}

func historyFixture(a *desktop) {
	a.dm.messages = nil
	a.managedChat.messages = nil
	for seq := int64(100); seq <= 110; seq++ {
		m := recoveryMessage(seq)
		m.Timestamp = time.Date(2026, 11, 28, 12, 0, 0, 0, time.Local).UnixMilli() + seq*1000
		m.Text = fmt.Sprintf("历史消息 %d", seq)
		if seq == 110 {
			m.ReplyTo = 70
		}
		a.dm.messages = append(a.dm.messages, m.dmMessage)
		a.managedChat.messages = append(a.managedChat.messages, m)
	}
	a.dm.more, a.managedChat.more = true, true
	a.managedChat.loaded, a.managedChat.syncedSeq, a.managedChat.latestSeq = true, 110, 110
	a.dm.conversations[0].LastSeq = 110
	a.dm.list.FollowEnd, a.managedChat.list.FollowEnd = true, true
}

func TestPrivateQuoteHistoryLookup(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		t.Run(source, func(t *testing.T) {
			a := privateFixture(source)
			defer a.closeAccountFeatures()
			historyFixture(a)
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				before, _ := strconv.ParseInt(r.URL.Query().Get("before"), 10, 64)
				if before != 100 && before != 80 {
					t.Errorf("wrong history cursor %d", before)
				}
				var messages []dmMessage
				for seq := before - 20; seq < before; seq++ {
					messages = append(messages, recoveryMessage(seq).dmMessage)
				}
				json.NewEncoder(w).Encode(dmResponse{Messages: messages, More: true})
			}))
			defer server.Close()
			a.pass = dmTestSession(server.URL, "sekai:self")
			a.dm.auth, a.managedChat.auth = a.pass, a.pass
			tt := ui.NewTester(a.view, 760, 540)
			click(t, tt, "引用消息 70")
			j, _, list, _ := a.privateHistory(source == "room-chat")
			tt.Frame()
			if a.viewingMessages(source) {
				t.Fatal("lookup marked latest as viewed")
			}
			if source == "room-chat" {
				for _, before := range []int64{100, 80} {
					request := recoveryCommand(t, a.managedChat.conn)
					if request["beforeSeq"] != before {
						t.Fatal("wrong room cursor", request)
					}
					var messages []managedMessage
					for seq := before - 20; seq < before; seq++ {
						messages = append(messages, recoveryMessage(seq))
					}
					a.managedChat.conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: messages, More: true, LatestSeq: 110}}
					tt.Frame()
					j.next = time.Time{}
					tt.Frame()
				}
			} else {
				awaitPrivateUI(t, tt, func() bool { return !j.active })
			}
			if j.highlight != 70 || j.problem != "" || list.AtEnd() {
				t.Fatalf("lookup did not locate: %+v", j)
			}
			if source == "dm" && calls.Load() != 2 {
				t.Fatal("unexpected lookup requests", calls.Load())
			}
			capturePrivateRound(t, tt, "quote-lookup-"+source)
			if !tt.HasText("已定位消息 #70") {
				t.Fatal("missing location feedback")
			}
			click(t, tt, "返回原阅读位置")
			if j.target != 0 {
				t.Fatal("return did not clear lookup")
			}
		})
	}
}

func TestManagedQuoteLookupStops(t *testing.T) {
	a := privateFixture("room-chat")
	defer a.closeAccountFeatures()
	historyFixture(a)
	d := &a.managedChat
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "引用消息 70")
	tt.Frame()
	request := recoveryCommand(t, d.conn)
	d.conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: []managedMessage{recoveryMessage(100)}, More: true, LatestSeq: 110}}
	tt.Frame()
	if d.jump.active || !strings.Contains(d.jump.problem, "未向前") {
		t.Fatal("stalled lookup loops")
	}
	click(t, tt, "继续查找引用")
	d.jump.next = time.Time{}
	tt.Frame()
	request = recoveryCommand(t, d.conn)
	click(t, tt, "取消查找引用")
	d.conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: request["requestId"].(string), Messages: []managedMessage{recoveryMessage(70)}, More: true, LatestSeq: 110}}
	tt.Frame()
	if d.jump.target != 0 || d.jump.highlight != 0 {
		t.Fatal("cancelled response navigated")
	}
	a.locatePrivateMessage(1, true)
	d.jump.pages = 8
	tt.Frame()
	if d.jump.active || !strings.Contains(d.jump.problem, "8 页") {
		t.Fatal("unbounded lookup")
	}
	a.panel = "chat"
	tt.Frame()
	if d.jump.target != 0 {
		t.Fatal("lookup survived navigation")
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"golang.org/x/net/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLatestMessagePolicyOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/message-policy.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Input, Fingerprint    string
		Length, Emojis, Lines int
		Reason                *string
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		l, e, n, r := analyzeMessage(tc.Input)
		reason := ""
		if tc.Reason != nil {
			reason = *tc.Reason
		}
		if l != tc.Length || e != tc.Emojis || n != tc.Lines || r != reason || messageFingerprint(tc.Input) != tc.Fingerprint {
			t.Logf("graphemes: %q", policyGraphemes(tc.Input))
			t.Errorf("%q: got %d/%d/%d/%s/%s want %+v", tc.Input, l, e, n, r, messageFingerprint(tc.Input), tc)
		}
	}
}
func TestPublicHistorySilentMerge(t *testing.T) {
	a := newDesktop()
	a.messages = nil
	a.receive(serverEvent{Type: "room:history", Initial: true, Direction: "after", More: true, OldestTimestamp: 1, Messages: []serverEvent{{Timestamp: 100, Message: "old", User: serverUser{ID: "one", Name: "One"}}}})
	a.receive(serverEvent{Timestamp: 300, Message: "live", User: serverUser{ID: "two", Name: "Two"}})
	if len(a.messages) != 1 {
		t.Fatal("live should buffer")
	}
	a.acceptPublicHistory(serverEvent{Direction: "after", OldestTimestamp: 1, Messages: []serverEvent{{Timestamp: 100, Message: "duplicate"}, {Timestamp: 200, Message: "middle"}}})
	if len(a.messages) != 3 || a.messages[1].id != 200 || a.messages[2].id != 300 || a.reading.unread != 0 {
		t.Fatal(a.messages, a.reading.unread)
	}
	if !a.publicHistory.moreBefore {
		t.Fatal("older page unavailable")
	}
}
func TestLatestRepeatFoldScope(t *testing.T) {
	a := newDesktop()
	rows := []message{}
	for i := 0; i < 8; i++ {
		rows = append(rows, message{id: 1000 + i*1000, author: member{id: fmt.Sprint(i % 4)}, body: "6767"})
	}
	a.prepareFolds("public:one", rows)
	if !a.folds.groups[1000].active {
		t.Fatal("8 messages/4 senders must fold")
	}
	a.folds.open["message:1"] = true
	a.prepareFolds("public:two", rows)
	if a.folds.open["message:1"] {
		t.Fatal("scope leaked")
	}
	rows[7].id = 70000
	a.prepareFolds("public:three", rows)
	if a.folds.groups[1000].active {
		t.Fatal("expired cluster folded")
	}
}
func TestReconnectBackoffAndServerDelay(t *testing.T) {
	n := &chatClient{retryDelay: 10 * time.Second}
	for i := 0; i < 8; i++ {
		delay := n.reconnectWait()
		maxDelay := min(120*time.Second, 10*time.Second*time.Duration(1<<i))
		if delay < maxDelay*3/4 || delay > maxDelay {
			t.Fatal(delay)
		}
	}
	n.retryNotBefore = time.Now().Add(time.Hour)
	if n.reconnectWait() < 59*time.Minute {
		t.Fatal("ignored server delay")
	}
}

func TestLatestSignedHistoryProtocol(t *testing.T) {
	hello := make(chan map[string]any, 1)
	mux := http.NewServeMux()
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		var h map[string]any
		if websocket.JSON.Receive(ws, &h) != nil {
			return
		}
		hello <- h
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		var request map[string]any
		if websocket.JSON.Receive(ws, &request) != nil {
			return
		}
		websocket.JSON.Send(ws, serverEvent{Type: "room:history", RequestID: request["requestId"].(string), Direction: "before", Messages: []serverEvent{{Timestamp: 5, Message: "old"}}})
		var next any
		websocket.JSON.Receive(ws, &next)
	}))
	server := httptest.NewServer(mux)
	defer server.Close()
	n, err := newChatClient(server.URL, "https://nightcord.de5.net", "fixture", "local", "fixture-token")
	if err != nil {
		t.Fatal(err)
	}
	n.historyCursor = 100
	n.start()
	defer n.close()
	awaitEvent(t, n, func(e serverEvent) bool { return e.Ready })
	h := <-hello
	if h["history"] != true || h["after"] != float64(100) {
		t.Fatal(h)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	page, err := n.history(ctx, "test-history", true, 100)
	if err != nil || len(page.Messages) != 1 || page.Messages[0].Timestamp != 5 {
		t.Fatal(page, err)
	}
}
func TestLatestFoldControlsCapture(t *testing.T) {
	for _, width := range []int{360, 760, 1200} {
		a := newDesktop()
		a.devFeatures = false
		a.messages = []message{{id: 1795910400000, body: strings.Repeat("文字", 90), author: memberFor(serverUser{ID: "fixture", Name: "雪"})}}
		a.publicHistory = publicHistoryState{available: true, moreBefore: true}
		tt := ui.NewTester(a.view, width, 640)
		tt.Frame()
		a.list.ScrollTo(0, ui.Start)
		tt.Frame()
		if _, ok := tt.Find("加载更早消息"); !ok {
			t.Fatal("history control missing")
		}
		click(t, tt, "较长的消息 · 展开")
		if !a.folds.open["message:1795910400000"] {
			t.Fatal("fold failed to open")
		}
		tt.Frame()
		control, ok := tt.Find("较长的消息 · 收起")
		title, found := tt.Find("▾ 较长的消息 · 收起")
		if !ok || !found || title.X > control.X+6 || title.Y > control.Y+10 {
			t.Fatalf("fold title must start at the main CSS padding: button=%+v text=%+v", control, title)
		}
		capturePrivateRound(t, tt, fmt.Sprintf("latest-fold-%d", width))
		a.shutdown()
	}
}

func TestManagedServerRepeatSuppressesNotice(t *testing.T) {
	a := privateFixture("room-chat")
	a.devFeatures = false
	m := managedMessage{dmMessage: dmMessage{Seq: 999, SenderID: "other", Timestamp: 1795910400000, Text: "@everyone repeated"}, Repeated: true}
	a.managedMessageAlert(m)
	if a.managedChat.reading.unread != 0 || a.alerts.notice != nil {
		t.Fatal("server repeated flag ignored")
	}
	a.shutdown()
}

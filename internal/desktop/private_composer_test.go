package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func privateFixture(source string) *desktop {
	a := newDevDesktop()
	s := dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.pass = s
	a.panel = source
	a.draft = "公共房草稿"
	a.stickers = []sticker{{category: "knd", label: "你好", code: "knd_你好", search: "你好nihao", url: "https://sticker.nightcord.de5.net/stickers/knd/你好.png"}}
	msg := dmMessage{Seq: 1, SenderID: "sekai:peer", Text: "新曲完成，一起听吧。", Kind: "text", Timestamp: time.Now().UnixMilli()}
	a.dm = dmState{auth: s, ready: true, mode: "on", selected: strings.Repeat("a", 64), messages: []dmMessage{msg}, conversations: []dmConversation{{ID: strings.Repeat("a", 64), OwnerID: s.profile.ID, Peer: roomProfile{ID: "sekai:peer", DisplayName: "雪"}, State: "accepted", LastSeq: 1}}}
	a.managedChat = managedChatState{auth: s, room: managedRoom{ID: "r_" + strings.Repeat("b", 32), OwnerID: s.profile.ID, Name: "深夜作业室", Status: "active"}, ready: true, mode: "on", conn: &managedConnection{cancel: func() {}, events: make(chan managedEvent, 32), commands: make(chan map[string]any, 8)}, messages: []managedMessage{{dmMessage: msg, Sender: roomProfile{ID: msg.SenderID, DisplayName: "雪"}}}}
	return a
}
func TestPrivatePickerReplyAndFocus(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		for _, width := range []int{760, 1200} {
			t.Run(fmt.Sprintf("%s-%d", source, width), func(t *testing.T) {
				a := privateFixture(source)
				defer a.closeAccountFeatures()
				draft := a.dmDraft()
				input, reply := "私信输入框", "回复私信 1"
				if source == "room-chat" {
					draft = a.managedDraft()
					input, reply = "用户房消息输入", "回复用户房消息 1"
				}
				height := 780
				if width == 760 {
					height = 540
				}
				tt := ui.NewTester(a.view, width, height)
				click(t, tt, reply)
				tt.Frame()
				if draft.ReplyTo != 1 || !tt.HasText("正在回复") || !tt.Focused(input) {
					t.Fatal("reply/focus")
				}
				click(t, tt, "选择表情")
				tt.Advance(250 * time.Millisecond)
				if !tt.Focused("搜索表情或贴纸") {
					t.Fatal("picker search focus")
				}
				tt.Type("smile")
				tt.Frame()
				if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
					os.MkdirAll(dir, 0755)
					if err := writeSnapshot(filepath.Join(dir, fmtWidth("private-picker-"+source, width)), a, width, height); err != nil {
						t.Fatal(err)
					}
				}
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if a.privatePicker.open || !strings.Contains(draft.Text, "smile") || !tt.Focused(input) || a.draft != "公共房草稿" {
					t.Fatal("picker crossed scope or lost focus", draft.Text)
				}
				click(t, tt, "选择贴纸")
				tt.Advance(250 * time.Millisecond)
				tt.Type("nihao")
				tt.Frame()
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if !strings.Contains(draft.Text, "[knd_你好]") || draft.ReplyTo != 1 {
					t.Fatal("sticker selection lost reply")
				}
				click(t, tt, "选择表情")
				tt.Advance(250 * time.Millisecond)
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.privatePicker.open || a.panel != source || !tt.Focused(input) {
					t.Fatal("Escape escaped conversation")
				}
				click(t, tt, "取消回复")
				tt.Frame()
				if draft.ReplyTo != 0 || !tt.Focused(input) {
					t.Fatal("cancel reply")
				}
				click(t, tt, reply)
				tt.Frame()
				if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
					if err := writeSnapshot(filepath.Join(dir, fmtWidth("private-reply-"+source, width)), a, width, height); err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}
func TestPrivatePayloadRetryAndAccountIsolation(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		a := privateFixture(source)
		defer a.closeAccountFeatures()
		d := a.dmDraft()
		if source == "room-chat" {
			d = a.managedDraft()
		}
		d.Text = "[knd_你好]"
		d.ReplyTo = 1
		a.preparePrivateDraft(d)
		before := d.payload()
		if before["kind"] != "sticker" || before["text"] != "knd/你好" || before["replyTo"] != int64(1) {
			t.Fatal("wire payload", before)
		}
		a.stickers = nil
		if !reflect.DeepEqual(before, d.payload()) {
			t.Fatal("catalog change altered retry")
		}
		own := dmMessage{Seq: 2, SenderID: a.pass.profile.ID, ClientID: d.ClientID, Text: "knd/你好", Kind: "sticker", ReplyTo: 9}
		merge := func() {
			if source == "dm" {
				a.mergeDM([]dmMessage{own})
			} else {
				a.mergeManaged([]managedMessage{{dmMessage: own}})
			}
		}
		merge()
		if d.ClientID == "" {
			t.Fatal("wrong reply cleared uncertain send")
		}
		own.ReplyTo = 1
		own.Seq = 3
		merge()
		if d.Text != "" || d.ReplyTo != 0 {
			t.Fatal("confirmed sticker reply did not clear")
		}
		a.privatePicker = privatePickerState{open: true, auth: a.pass, source: source, id: a.dm.selected}
		if source == "room-chat" {
			a.privatePicker.id = a.managedChat.room.ID
		}
		a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
		a.choosePrivateMedia(completionOption{insertion: "leak"})
		if d.Text != "" || a.privatePicker.open {
			t.Fatal("old account picker mutated draft")
		}
	}
	for _, bad := range []string{"https://evil.invalid/x", "../x", "a/..", "a/b/c", "a/\x01", "a/\\b"} {
		if privateStickerURL(bad) != "" {
			t.Fatal("unsafe sticker resource")
		}
	}
}
func TestPrivateReplyHTTPPayload(t *testing.T) {
	received := make(chan map[string]any, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		received <- body
		json.NewEncoder(w).Encode(dmResponse{})
	}))
	defer server.Close()
	a := privateFixture("dm")
	defer a.closeAccountFeatures()
	s := dmTestSession(server.URL, "sekai:self")
	a.pass = s
	a.dm.auth = s
	d := a.dmDraft()
	d.Text = "[knd_你好]"
	d.ReplyTo = 1
	a.dmSend()
	select {
	case body := <-received:
		if body["kind"] != "sticker" || body["replyTo"] != float64(1) || body["text"] != "knd/你好" {
			t.Fatal(body)
		}
	case <-time.After(time.Second):
		t.Fatal("no send")
	}
}
func TestDMReadOnlyWhenViewed(t *testing.T) {
	a := privateFixture("dm")
	defer a.closeAccountFeatures()
	a.dm.historyLoaded = true
	a.dm.conversations[0].Unread = 1
	// Block automatic background network and inspect scheduling at the view boundary.
	_, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.dm.job = &dmJob{cancel: cancel, result: make(chan dmResult, 1)}
	tt := ui.NewTester(a.view, 1200, 780)
	a.dm.job = nil
	a.windowAway = true
	tt.Frame()
	if a.dm.job != nil {
		t.Fatal("background marked read")
	}
	a.windowAway = false
	tt.Frame()
	if a.dm.job == nil || a.dm.job.kind != "read" {
		t.Fatal("visible tail did not mark read")
	}
}

func TestPrivateLiteralMediaCopy(t *testing.T) {
	a := newDevDesktop()
	text := "**literal** [knd_你好] :smiley: <$SEKAI:Image::https://other.invalid/image>"
	rendered := a.renderPrivateText(text)
	if got := rendered.selectedText(0, len(rendered.originals)); got != text {
		t.Fatalf("private literal copy changed: %q", got)
	}
	if len(rendered.objects) != 2 {
		t.Fatal("expected only fixed-host sticker and emoji, never public image markup")
	}
}

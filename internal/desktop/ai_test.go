package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestAIStreamAndIdentity(t *testing.T) {
	a := newDesktop()
	request := detectAI(a.serializeMentions("@Nako 你好"))
	if request.persona != "nako" || request.prompt != "你好" {
		t.Fatalf("trigger: %+v", request)
	}
	if got := detectAI("<$SEKAI:Mention:type=user;display=Nako:sekai:person> 你好"); got.persona != "" {
		t.Fatal("user label triggered AI")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("persona") != "nako" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("AI request configuration lost")
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["message"] != "你好" || body["userId"] != "guest:test" {
			t.Error("AI body mismatch")
		}
		history, ok := body["history"].([]any)
		if !ok || len(history) != 1 {
			t.Error("missing room history")
		} else {
			entry := history[0].(map[string]any)
			if entry["userId"] != "雪" || entry["message"] != "试听完成" || entry["isBot"] != false || entry["role"] != nil {
				t.Errorf("wrong web history schema: %+v", entry)
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"reasoning_content\":\"private reasoning\"}}]}\n\n")
		for _, chunk := range []string{"你好", "，世界"} {
			data, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]string{"content": chunk}}}})
			fmt.Fprintf(w, "data: %s\r\n\r\n", data)
			w.(http.Flusher).Flush()
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()
	var chunks strings.Builder
	full, err := askAI(context.Background(), server.Client(), server.URL, "test-token", "guest:test", request, []aiTurn{{UserID: "雪", Message: "试听完成"}}, func(s string) { chunks.WriteString(s) })
	if err != nil || full != "你好，世界" || chunks.String() != full {
		t.Fatalf("stream: %q, %v", full, err)
	}
}

func TestAIRoomHistoryAndPersistentClear(t *testing.T) {
	a := newDesktop()
	a.messages = nil
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	for i := 1; i <= 20; i++ {
		author := a.members[i%4]
		if i == 20 {
			author = memberFor(serverUser{ID: "ai:nako", Name: "Nako"})
		}
		a.messages = append(a.messages, message{id: i, author: author, body: fmt.Sprintf("message %d", i)})
	}
	a.messages = append(a.messages, message{id: 21, author: member{name: "系统"}, body: "skip"}, message{id: -1, author: member{name: "Nako"}, body: "streaming"})
	history := a.recentAIHistory(15)
	if len(history) != 15 || history[0].Message != "message 6" || history[14].Message != "message 20" || !history[14].IsBot {
		t.Fatalf("room history mismatch: %+v", history)
	}
	a.send("/clear")
	if len(a.recentAIHistory(15)) != 0 {
		t.Fatal("clear kept old history")
	}
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if b.aiClearTimestamp != a.aiClearTimestamp || len(b.recentAIHistory(15)) != 0 {
		t.Fatal("clear timestamp not restored")
	}
}

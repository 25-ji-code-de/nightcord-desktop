package desktop

import (
	"encoding/base64"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSEKAIMentionsRoundTrip(t *testing.T) {
	a := newDesktop()
	a.members[1] = memberFor(serverUser{ID: "sekai:stable", Name: "雪 + :;=%"})
	a.draftMentions[a.members[1].name] = a.members[1].id
	wire := a.serializeMentions("你好 @雪 + :;=% ！ @everyone")
	if !strings.Contains(wire, ":sekai:stable>") {
		t.Fatal("ID missing")
	}
	if readableMessage(wire) != "你好 @雪 + :;=% ！ @everyone" {
		t.Fatalf("display escaped incorrectly: %s", wire)
	}
	a.members[1].name = "改名后"
	ids, all := a.messageMentions(wire)
	if !reflect.DeepEqual(ids, []string{"sekai:stable"}) || !all {
		t.Fatal("stable identity lost after rename")
	}
	literal := "`@K` ```@everyone``` https://example.com/@K"
	if got := a.serializeMentions(literal); got != literal {
		t.Fatal("literal example converted")
	}
	if ids, all = a.messageMentions(literal); len(ids) > 0 || all {
		t.Fatal("code/link triggered notifications")
	}
	for _, literal := range []string{"[code:js|@everyone @Nako]", "[link:https://example.com|@everyone]", "[file:file.zip|@K]", "[unknown:@Nako @everyone]"} {
		if got := a.serializeMentions(literal); got != literal {
			t.Fatalf("legacy payload rewritten: %s", got)
		}
		if ids, all := a.messageMentions(literal); len(ids) > 0 || all {
			t.Fatalf("legacy payload triggered mention: %s", literal)
		}
		if request := detectAI(a.serializeMentions(literal)); request.persona != "" {
			t.Fatal("legacy payload triggered AI")
		}
	}
	// A display label cannot impersonate an AI or another user.
	ids, all = a.messageMentions("<$SEKAI:Mention:type=user;display=Nako:sekai:other>")
	if all || !reflect.DeepEqual(ids, []string{"sekai:other"}) {
		t.Fatal("label interpreted as identity")
	}
}

func TestSEKAILimitsAndLegacyShorthand(t *testing.T) {
	for _, raw := range []string{"[stamp0042]", "[stamp_0042]", "[STAMP0042]"} {
		p := sekaiParts(raw)
		if len(p) != 1 || p[0].kind != "stamp" || p[0].text != "0042" {
			t.Fatalf("stamp shorthand: %+v", p)
		}
	}
	parts := sekaiParts("[code:single code sample]")
	if len(parts) != 1 || parts[0].text != "single code sample" || parts[0].desc["lang"] != "plain" {
		t.Fatalf("v1 bare code lost: %+v", parts)
	}
	parts = sekaiParts(strings.Repeat("<$SEKAI:Format::x>", 51))
	count := 0
	for _, p := range parts {
		if p.kind != "" {
			count++
		}
	}
	if count != 50 || parts[len(parts)-1].text != "<$SEKAI:Format::x>" {
		t.Fatal("token cap failed")
	}
	for _, payload := range []string{strings.Repeat("a", 65537), strings.Repeat("😀", 32769)} {
		raw := "<$SEKAI:Format::" + payload + ">"
		if _, n := sekaiAt(raw); n != 0 {
			t.Fatal("oversized payload parsed")
		}
	}
}
func TestSEKAIGrammar(t *testing.T) {
	code := "fmt.Println(\"hi\")\nreturn"
	text := "before <$SEKAI:Code:lang=go>\n" + code + "\n<&SEKAI>\nafter"
	parts := sekaiParts(text)
	if len(parts) != 3 || parts[1].kind != "code" || parts[1].text != code {
		t.Fatalf("multiline: %+v", parts)
	}
	encoded := "<$SEKAI:Format:enc=base64;spoiler=true:" + base64.StdEncoding.EncodeToString([]byte("秘密 > ❤")) + ">"
	if readableMessage(encoded) != "秘密 > ❤" {
		t.Fatal("UTF-8 base64 failed")
	}
	for _, raw := range []string{"<$SEKAI:Code:lang=go>no newline", "<$SEKAI:Mention:type=user:missing", "<$SEKAI:Format:enc=base64:!!!!>", "<$SEKAI:Unknown::keep>"} {
		if readableMessage(raw) != raw {
			t.Fatalf("unknown/malformed token lost: %s", raw)
		}
	}
}
func TestStorageSeparatesIdentityAndRoom(t *testing.T) {
	a := newDesktop()
	a.live = true
	a.messages = nil
	a.tasks = nil
	path := filepath.Join(t.TempDir(), "state.json")
	if err := a.loadState(path); err != nil {
		t.Fatal(err)
	}
	a.members[0] = memberFor(serverUser{ID: "sekai:a", Name: "A"})
	a.activateIdentity("sekai:a")
	a.draft = "A 的草稿"
	a.tasks = []task{{ID: 1, Title: "A 的任务"}}
	a.readMessages[42] = true
	a.persist()
	a.activateIdentity("sekai:b")
	if a.draft != "" || len(a.tasks) != 0 || a.readMessages[42] {
		t.Fatal("identity storage leaked")
	}
	a.draft = "B 的草稿"
	a.persist()
	a.activateIdentity("sekai:a")
	if a.draft != "A 的草稿" || len(a.tasks) != 1 || !a.readMessages[42] {
		t.Fatal("identity switch lost data")
	}
	a.persist()
	a.roomName = "private"
	a.activateIdentity("sekai:a")
	if a.draft != "" || len(a.tasks) != 0 {
		t.Fatal("room storage leaked")
	}
	b := newDesktop()
	b.live = true
	if err := b.loadState(path); err != nil {
		t.Fatal(err)
	}
	b.activateIdentity("sekai:b")
	if b.draft != "B 的草稿" {
		t.Fatal("draft not restored across restart")
	}
}

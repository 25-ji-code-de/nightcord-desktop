package sekai

import (
	"strings"
	"testing"
)

func TestInlineFieldsAndEscaping(t *testing.T) {
	var fields Fields
	fields.Add("name", "雪 +;=")
	fields.Add("empty", "")
	fields.Flag("collapse", true)
	fields.Flag("skip", false)
	const prefix = "<$SEKAI:Code:name=%E9%9B%AA%20%2B%3B%3D;collapse=true"
	for _, body := range []string{"more>text", "\r\n", "[STAMP_42]", "plain:tail"} {
		wire := fields.Inline("Code", body)
		if !strings.HasPrefix(wire, prefix) || strings.Contains(wire, ";enc=base64") != (body != "plain:tail") {
			t.Fatalf("wrong description in %q", wire)
		}
		token, n := Decode(wire + "next")
		if n != len(wire) || token.Kind != "code" || token.Payload != body || token.Description["name"] != "雪 +;=" {
			t.Fatalf("%q decoded as %+v (%d)", wire, token, n)
		}
	}
}

func TestBlockBoundaries(t *testing.T) {
	const block = "<$SEKAI:X-2: name =first;name=%zz+last;empty=> \r\nline1\r\nline2\r\n  <&SEKAI>"
	for _, ending := range []string{"", "\n", "\r\n"} {
		raw := block + ending
		text := raw
		if ending != "" {
			text += "next"
		}
		tok, n := Decode(text)
		if n != len(raw) || tok.Kind != "x-2" || tok.Payload != "line1\r\nline2" || tok.Description["name"] != "%zz last" || len(tok.Description) != 2 {
			t.Fatalf("ending %q: %+v consumed %d", ending, tok, n)
		}
	}
}

func TestInvalidPrefixAndPayload(t *testing.T) {
	for _, wire := range []string{"<$SEKAI:1x::a>", "<$SEKAI:X_2::a>", "<$SEKAI:X:d\n:a>", "<$SEKAI:X::a\rb>", "<$SEKAI:X:enc=base64:/w==>", "<$SEKAI:X:>x\n<&SEKAI>", "<$SEKAI:X:>\nunterminated"} {
		if _, n := Decode(wire); n != 0 {
			t.Errorf("consumed %d bytes of %q", n, wire)
		}
	}
	body := strings.Repeat("\U00010000", 32768)
	if _, n := Decode("<$SEKAI:X::" + body + ">"); n == 0 {
		t.Error("exact UTF-16 limit rejected")
	}
	if _, n := Decode("<$SEKAI:X::" + body + "a>"); n != 0 {
		t.Error("UTF-16 overflow accepted")
	}
}

package desktop

import (
	"strings"
	"testing"
)

func TestSEKAIScanPolicies(t *testing.T) {
	const raw = "`[img:key]` [stamp_42] https://host/[file:path] <$SEKAI:Code::ok>"
	for _, tc := range []struct {
		parts []sekaiPart
		kinds string
	}{
		{sekaiParts(raw), "/stamp//code"},
		{noticeParts(raw), "/image//files//code"},
	} {
		var kinds []string
		var joined strings.Builder
		for _, part := range tc.parts {
			kinds = append(kinds, part.kind)
			joined.WriteString(part.raw)
		}
		if strings.Join(kinds, "/") != tc.kinds || joined.String() != raw {
			t.Errorf("expected %s with original bytes, got %+v", tc.kinds, tc.parts)
		}
	}
}

func TestSEKAIMentionScanningHasNoRenderLimit(t *testing.T) {
	a := newDesktop()
	prefix := strings.Repeat("[code:@everyone]", maxSEKAITokens+1)
	raw := prefix + " @everyone"
	wire := a.serializeMentions(raw)
	if wire != prefix+" <$SEKAI:Mention:type=all:everyone>" {
		t.Fatal(wire)
	}
	if _, all := a.messageMentions(wire); !all {
		t.Fatal("missing mention beyond display cap")
	}
	if _, all := a.messageMentions(prefix); all {
		t.Fatal("literal triggered a mention")
	}
}

package desktop

import (
	"encoding/json"
	"os"
	"testing"
)

func TestReplyPreviewAgainstMainOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/reply-preview.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct{ Input, Plain, Preview string }
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "main@21b13ec" || len(fixture.Cases) < 100 {
		t.Fatal("wrong reply reference")
	}
	for _, tc := range fixture.Cases {
		if got := replyPlainText(tc.Input); got != tc.Plain {
			t.Errorf("plain %q: got %q want %q", tc.Input, got, tc.Plain)
		}
		if got := replyTextPreview(tc.Input); got != tc.Preview {
			t.Errorf("preview %q: got %q want %q", tc.Input, got, tc.Preview)
		}
	}
}

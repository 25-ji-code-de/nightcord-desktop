package desktop

import (
	"encoding/json"
	"os"
	"testing"
)

func TestMainNoticePreviewOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/notice-preview.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct{ Input, Banner, Specific string }
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, tc := range fixture.Cases {
		for _, specific := range []bool{false, true} {
			want := tc.Banner
			if specific {
				want = tc.Specific
			}
			if got := noticePreview(tc.Input, specific); got != want {
				t.Errorf("specific=%v %q: got %q want %q", specific, tc.Input, got, want)
			}
		}
	}
}

package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestUTF16LengthPreservesProtocolUnits(t *testing.T) {
	for _, text := range []string{"", "abc", "雪 e\u0301", "𠮷👨‍👩‍👧‍👦", "\xff\xfe\xed\xa0\x80"} {
		if got, want := utf16Length(text), len(utf16.Encode([]rune(text))); got != want {
			t.Fatalf("%q: got %d, want %d", text, got, want)
		}
	}
}

func TestMainFoldSimilarityOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/fold-similarity.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name, A, B string
		Expected   bool
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, exhausted := range []bool{false, true} {
		cache := foldSimilarity{}
		if exhausted {
			cache.bytes = foldAnalysisBytes
		}
		for _, tc := range cases {
			t.Run(fmt.Sprintf("exhausted=%t/%s", exhausted, tc.Name), func(t *testing.T) {
				// Repeated and reversed comparisons exercise the shared sets and
				// ensure candidate traversal cannot mutate another row's data.
				for range 2 {
					if got := cache.similar(tc.A, tc.B); got != tc.Expected {
						t.Fatalf("forward got %t, main wants %t", got, tc.Expected)
					}
					if got := cache.similar(tc.B, tc.A); got != tc.Expected {
						t.Fatalf("reverse got %t, main wants %t", got, tc.Expected)
					}
				}
			})
		}
		if exhausted && len(cache.sets) != 0 {
			t.Fatal("exhausted cache retained sets")
		}
	}
}

func TestFoldSimilarityCacheLimits(t *testing.T) {
	t.Run("entries", func(t *testing.T) {
		cache := foldSimilarity{}
		for i := 0; i <= foldAnalysisEntries; i++ {
			cache.grams(fmt.Sprint(i))
		}
		if len(cache.sets) != foldAnalysisEntries || cache.bytes > foldAnalysisBytes {
			t.Fatal("unbounded entry cache", len(cache.sets), cache.bytes)
		}
	})
	t.Run("backing-arrays", func(t *testing.T) {
		cache := foldSimilarity{}
		// A repetitive long body compacts to a tiny set but still owns its
		// original backing array. Charge the allocation, not only its length.
		for i := 0; i < 32; i++ {
			cache.grams(strings.Repeat("abc", 4000) + fmt.Sprint(i))
		}
		if len(cache.sets) == 32 || cache.bytes > foldAnalysisBytes {
			t.Fatal("unbounded backing arrays", len(cache.sets), cache.bytes)
		}
		large := strings.Repeat("abcd", foldAnalysisBytes/8)
		before := cache.bytes
		cache.grams(large)
		if cache.bytes != before {
			t.Fatal("oversized entry retained")
		}
	})
}

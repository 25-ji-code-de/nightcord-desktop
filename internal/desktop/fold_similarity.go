package desktop

import (
	"slices"
	"unicode/utf16"
)

const (
	foldAnalysisEntries = 4096
	foldAnalysisBytes   = 2 << 20
)

// This cache lives for one prepareFolds call. Limit both retained backing-array
// bytes and entries: loading a large history must not retain all its trigram
// sets. Exhausting the budget changes only performance, never matching rules.
type foldSimilarity struct {
	sets  map[string][]uint64
	bytes int
}

func (cache *foldSimilarity) grams(text string) []uint64 {
	if grams, ok := cache.sets[text]; ok {
		return grams
	}
	units := utf16.Encode([]rune(text))
	grams := make([]uint64, 0, max(0, len(units)-2))
	for i := 0; i+2 < len(units); i++ {
		// Pack exactly three UTF-16 code units, including surrogate halves, as
		// main's String.slice does. The full 48-bit key has no hash collisions.
		grams = append(grams, uint64(units[i])<<32|uint64(units[i+1])<<16|uint64(units[i+2]))
	}
	slices.Sort(grams)
	grams = slices.Compact(grams)
	cost := len(text) + cap(grams)*8
	if len(cache.sets) < foldAnalysisEntries && cache.bytes+cost <= foldAnalysisBytes {
		if cache.sets == nil {
			cache.sets = map[string][]uint64{}
		}
		cache.sets[text] = grams
		cache.bytes += cost
	}
	return grams
}

func (cache *foldSimilarity) similar(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	left, right := utf16Length(a), utf16Length(b)
	if min(left, right) < 40 || float64(min(left, right))/float64(max(left, right)) < .9 {
		return false
	}
	x, y := cache.grams(a), cache.grams(b)
	total := len(x) + len(y)
	overlap, i, j := 0, 0, 0
	for i < len(x) && j < len(y) {
		// Even if every remaining element in the smaller set matched, the
		// browser's Dice coefficient cannot reach .92. This also rejects sets
		// with incompatible cardinalities without scanning their contents.
		if float64(2*(overlap+min(len(x)-i, len(y)-j)))/float64(total) < .92 {
			return false
		}
		switch {
		case x[i] < y[j]:
			i++
		case x[i] > y[j]:
			j++
		default:
			overlap++
			i++
			j++
		}
	}
	return float64(2*overlap)/float64(total) >= .92
}

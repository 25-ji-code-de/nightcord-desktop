package mediaurl

import (
	"slices"
	"testing"
)

const image = DefaultBase + "/images/10a8af01-3b31-4dc5-8fad-20cb8cca217b"

func TestOrderedQuery(t *testing.T) {
	source := image + "?tag=a+b&w=1&x=~*&w=2&download=0&tag=a%20b&download=1#part"
	want := image + "?tag=a+b&w=960&x=%7E*&tag=a+b&preview=1#part"
	if got := Preview(source, 960); got != want {
		t.Fatalf("preview = %q, want %q", got, want)
	}
	want = image + "?tag=a+b&x=%7E*&download=1&tag=a+b#part"
	if got := Original(source); got != want {
		t.Fatalf("original = %q, want %q", got, want)
	}
	download := image + "?download=1&download=0&name=~"
	if got := Preview(download, 480); got != download {
		t.Fatalf("explicit download changed to %q", got)
	}
}

func TestOriginalSources(t *testing.T) {
	raw := image + "?tag=a&tag=b"
	original := raw + "&download=1"
	preview := Preview(raw, 480)
	if got := OriginalSources(preview); !slices.Equal(got, []string{original, raw}) {
		t.Fatalf("preview candidates = %v", got)
	}
	if got := OriginalSources(raw); !slices.Equal(got, []string{original}) {
		t.Fatalf("raw candidates = %v", got)
	}
	if !SameResource(preview, raw) || !CanReuse(original, preview) || CanReuse(preview, raw) {
		t.Fatal("preview and original must share identity but have one-way reuse")
	}
	if SameResource(preview, image+"?tag=b&tag=a") {
		t.Fatal("unrelated query parameters changed order")
	}
}

package desktop

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type policyTransport struct{ policy string }

func (p policyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{"Cache-Control": []string{p.policy}}, Body: io.NopCloser(strings.NewReader("image")), Request: r}, nil
}

func TestPublicMediaCachePolicy(t *testing.T) {
	for _, sample := range []struct {
		url, policy string
		cached      bool
	}{
		{"https://emojis.nightcord.de5.net/smileys_%26_emotion/joy.png", "public, max-age=0, must-revalidate", true},
		{"https://sticker.nightcord.de5.net/stickers/miku/39.png", "", true},
		{"https://sticker.nightcord.de5.net/autocomplete.json", "max-age=0", false},
		{"https://example.org/private.png", "private, no-store", false},
		{"https://emojis.nightcord.de5.net/a.png", "no-store", false},
		{"https://emojis.nightcord.de5.net.evil.example/a.png", "", false},
	} {
		r, _ := http.NewRequest("GET", sample.url, nil)
		res, err := (mediaTransport{base: policyTransport{sample.policy}}).RoundTrip(r)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		got := strings.Contains(res.Header.Get("Cache-Control"), "31536000")
		if got != sample.cached {
			t.Fatalf("%s policy %q", sample.url, res.Header.Get("Cache-Control"))
		}
	}
}

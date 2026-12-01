package desktop

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/ui/netimage"
)

// These two public libraries use stable filenames. The emoji CDN currently
// sends max-age=0; retain downloaded artwork locally instead of revalidating
// every startup. Arbitrary message attachments retain their server policy.
type mediaTransport struct{ base http.RoundTripper }

func (m mediaTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	if request.Method == http.MethodGet {
		if raw, found, err := officialMediaBytes(request.URL.String()); found {
			if err != nil {
				return nil, err
			}
			return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", Request: request,
				Header:        http.Header{"Content-Type": {"image/png"}, "Cache-Control": {"public, max-age=31536000, immutable"}},
				ContentLength: int64(len(raw)), Body: io.NopCloser(bytes.NewReader(raw))}, nil
		}
	}
	response, err := m.base.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	public := request.URL.Scheme == "https" && request.URL.User == nil &&
		(request.URL.Host == "emojis.nightcord.de5.net" || request.URL.Host == "sticker.nightcord.de5.net" && strings.HasPrefix(request.URL.Path, "/stickers/"))
	policy := strings.ToLower(response.Header.Get("Cache-Control"))
	if public && response.StatusCode == http.StatusOK && !strings.Contains(policy, "no-store") && !strings.Contains(policy, "private") {
		response.Header = response.Header.Clone()
		response.Header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	return response, nil
}

var mediaClient = &http.Client{Transport: mediaTransport{base: http.DefaultTransport}, Timeout: 20 * time.Second}

func init() { netimage.SetClient(mediaClient) }

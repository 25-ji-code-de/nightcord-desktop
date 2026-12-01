package desktop

import (
	"fmt"
	"net"
	"net/http"
	"os"
)

// Default regressions never contact public services, including the lite media
// fallback. Individual fixtures may inject their own transport; the explicit
// read-only CDN diagnostic remains opt-in and is not part of normal runs.
func init() {
	if os.Getenv("NIGHTCORD_LIVE_MEDIA") == "1" {
		return
	}
	http.DefaultTransport = loopbackTestTransport{http.DefaultTransport}
	mediaClient.Transport = mediaTransport{base: http.DefaultTransport}
}

type loopbackTestTransport struct{ base http.RoundTripper }

func (t loopbackTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	host := r.URL.Hostname()
	if host == "localhost" || net.ParseIP(host).IsLoopback() {
		return t.base.RoundTrip(r)
	}
	return nil, fmt.Errorf("test network restricted to loopback: %s", host)
}

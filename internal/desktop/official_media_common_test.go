package desktop

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type offlineMediaTransport struct{ calls atomic.Int32 }

func (o *offlineMediaTransport) RoundTrip(*http.Request) (*http.Response, error) {
	o.calls.Add(1)
	return nil, errors.New("network disabled by offline fixture")
}

func TestOfficialMediaExactURLAndNetworkFallback(t *testing.T) {
	source := emojiNames["joy"].url
	for _, altered := range []string{source + "?v=next", strings.Replace(source, "https://", "http://", 1), strings.Replace(source, ".net/", ".net.evil/", 1), strings.Replace(source, "https://", "https://user@", 1)} {
		if _, found, _ := officialMediaBytes(altered); found {
			t.Fatal("matched different URL", altered)
		}
	}
	var calls atomic.Int32
	png := testMediaPNG()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Write(png)
	}))
	defer server.Close()
	raw, _, err := fetchImageBytes(context.Background(), server.Client(), server.URL+"/new-official.png", "")
	if err != nil || !bytes.Equal(raw, png) || calls.Load() != 1 {
		t.Fatal("missing resource did not use existing fallback", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := fetchImageBytes(ctx, server.Client(), source, ""); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled embedded load", err)
	}
}

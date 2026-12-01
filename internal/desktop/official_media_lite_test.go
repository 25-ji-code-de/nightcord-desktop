//go:build lite

package desktop

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

type liteFixtureTransport struct {
	target *url.URL
	base   http.RoundTripper
}

func (f liteFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	address := *r.URL
	address.Scheme, address.Host = f.target.Scheme, f.target.Host
	clone.URL, clone.Host = &address, f.target.Host
	return f.base.RoundTrip(clone)
}

func TestOfficialLiteNoBundleAndOfflineFailure(t *testing.T) {
	imageTestCache(t)
	if officialMediaEmbedded || len(bundledMedia.manifest.Resources) != 0 || len(bundledMedia.files) != 0 {
		t.Fatal("lite contains resources")
	}
	if raw, err := officialStickerCatalog(); raw != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("lite catalog", err)
	}
	offline := &offlineMediaTransport{}
	client := &http.Client{Transport: mediaTransport{base: offline}}
	for _, source := range []string{emojiNames["joy"].url, "https://sticker.nightcord.de5.net/stickers/miku/test.png"} {
		if raw, found, err := officialMediaBytes(source); raw != nil || found || err != nil {
			t.Fatal("lite byte query", err)
		}
		if image, found, err := officialImage(source, 128); image != nil || found || err != nil {
			t.Fatal("lite image query", err)
		}
		if result := fetchImageMedia(context.Background(), client, source, false, ""); result.err == nil || result.poster != nil {
			t.Fatal("fresh offline lite unexpectedly has an image")
		}
	}
	if rows, err := loadStickerCatalog(t.TempDir(), []string{"https://sticker.nightcord.de5.net/autocomplete.json"}, client); err == nil || len(rows) != 0 {
		t.Fatal("fresh offline lite unexpectedly has a catalog")
	}
	if offline.calls.Load() != 3 {
		t.Fatal("missing fallback requests", offline.calls.Load())
	}
}

func TestOfficialLiteOnlinePickerRenderSendAndCache(t *testing.T) {
	imageTestCache(t)
	var pictures, catalogs atomic.Int32
	data := testMediaPNG()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("fixture received credentials")
		}
		if r.URL.Path == "/autocomplete.json" {
			catalogs.Add(1)
			w.Write([]byte(`{"miku":{"Hello":"hello"}}`))
		} else {
			pictures.Add(1)
			w.Header().Set("Content-Type", "image/png")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			w.Write(data)
		}
	}))
	defer server.Close()
	address, _ := url.Parse(server.URL)
	client := &http.Client{Transport: mediaTransport{base: liteFixtureTransport{address, server.Client().Transport}}}
	dir := t.TempDir()
	endpoint := "https://sticker.nightcord.de5.net/autocomplete.json"
	rows, err := loadStickerCatalog(dir, []string{endpoint}, client)
	if err != nil || len(rows) != 1 {
		t.Fatal("network catalog", err)
	}
	a := newDesktop()
	a.stickers = rows
	netimage.SetClient(client)
	defer netimage.SetClient(mediaClient)
	sources := []string{emojiNames["joy"].url, rows[0].url}
	for _, source := range sources {
		netimage.Forget(source)
		defer netimage.Forget(source)
		raw, _, err := fetchImageBytes(context.Background(), client, source, "")
		if err != nil || !bytes.Equal(raw, data) {
			t.Fatal("network original image", err)
		}
		deadline := time.Now().Add(3 * time.Second)
		for {
			src, err := a.localOrNetworkImage(nil, source, 128)
			if err != nil {
				t.Fatal(err)
			}
			if src != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("network image did not render")
			}
			time.Sleep(time.Millisecond)
		}
	}
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "消息输入框")
	tt.Type("::joy")
	click(t, tt, "表情 :joy:")
	tt.Type("[miku_hello")
	click(t, tt, "贴纸 [miku_Hello]")
	body := ":joy: [miku_Hello]"
	if a.draft != body+" " || !a.send(body) || a.messages[len(a.messages)-1].body != body {
		t.Fatal("lite changed public send protocol", a.draft)
	}
	draft := &dmDraft{Text: body}
	a.preparePrivateDraft(draft)
	if draft.payload()["text"] != body {
		t.Fatal("lite changed private send protocol")
	}
	managed := mainManagedFixture()
	defer managed.closeAccountFeatures()
	managed.managedDraft().Text = body
	managed.sendManagedChat()
	select {
	case request := <-managed.managedChat.conn.commands:
		if request["text"] != body {
			t.Fatal("lite changed managed send protocol")
		}
	default:
		t.Fatal("missing managed send")
	}
	if pictures.Load() < 4 || catalogs.Load() != 1 {
		t.Fatal("fixture not used")
	}
	offline := &offlineMediaTransport{}
	cached, err := loadStickerCatalog(dir, []string{endpoint}, &http.Client{Transport: offline})
	if err != nil || len(cached) != 1 || offline.calls.Load() != 0 {
		t.Fatal("cached catalog unavailable offline", err)
	}
}

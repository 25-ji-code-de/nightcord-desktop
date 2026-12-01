package desktop

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

type offlineMediaTransport struct{ calls atomic.Int32 }

func (o *offlineMediaTransport) RoundTrip(*http.Request) (*http.Response, error) {
	o.calls.Add(1)
	return nil, errors.New("network disabled by offline fixture")
}

func TestOfficialBundleIntegrityAndCoverage(t *testing.T) {
	raw, err := officialMediaFiles.ReadFile("assets/official/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Baseline     string `json:"baseline"`
		EmojiHash    string `json:"emoji_catalog_sha256"`
		StickerHash  string `json:"sticker_catalog_sha256"`
		EmojiCount   int    `json:"emoji_count"`
		StickerCount int    `json:"sticker_count"`
		UniqueCount  int    `json:"unique_images"`
		UniqueBytes  int64  `json:"unique_bytes"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	hash := func(raw []byte) string { sum := sha256.Sum256(raw); return hex.EncodeToString(sum[:]) }
	if manifest.Baseline != "b8d90c7055f7a7c58c3bb8e8db2ccec4869a0767" || manifest.EmojiHash != hash(emojiCatalog) || manifest.EmojiCount != len(emojis) {
		t.Fatal("wrong reference/catalog")
	}
	stickersRaw, err := officialMediaFiles.ReadFile("assets/official/stickers.json")
	if err != nil || hash(stickersRaw) != manifest.StickerHash {
		t.Fatal("sticker catalog hash", err)
	}
	stickers, err := parseStickerCatalog(stickersRaw)
	if err != nil || len(stickers) != manifest.StickerCount {
		t.Fatal("sticker catalog", err)
	}
	expected := map[string]bool{}
	for _, e := range emojis {
		expected[e.url] = true
	}
	for _, s := range stickers {
		expected[s.url] = true
	}
	if len(expected) != len(bundledMedia.manifest.Resources) {
		t.Fatal("unexpected bundle entries")
	}
	seen := map[string]bool{}
	var total int64
	for url := range expected {
		raw, found, err := officialMediaBytes(url)
		if err != nil || !found {
			t.Fatalf("missing/corrupt %s: %v", url, err)
		}
		name := hash(raw)
		if seen[name] {
			continue
		}
		seen[name] = true
		total += int64(len(raw))
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || format != "png" || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16<<20 {
			t.Fatalf("invalid image %s: %v", url, err)
		}
		if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
			t.Fatalf("invalid PNG data %s: %v", url, err)
		}
	}
	if total != manifest.UniqueBytes || len(seen) != manifest.UniqueCount || len(bundledMedia.files) != len(seen) || total > 128<<20 {
		t.Fatal("size/dedup accounting")
	}
}

func TestOfficialMediaOfflinePickerRenderAndSend(t *testing.T) {
	offline := &offlineMediaTransport{}
	client := &http.Client{Transport: offline}
	request, _ := http.NewRequest("GET", emojiNames["joy"].url, nil)
	response, err := (mediaTransport{base: offline}).RoundTrip(request)
	if err != nil || response.StatusCode != http.StatusOK {
		t.Fatal("embedded transport", err)
	}
	response.Body.Close()
	netimage.SetClient(client)
	defer netimage.SetClient(mediaClient)
	a := newDesktop()
	a.storagePath = "" // a fresh installation with no disk media or catalog
	a.loadStickers()
	if a.stickersLoading || a.stickersError != "" || len(a.stickers) == 0 {
		t.Fatal("offline catalog unavailable")
	}
	e := emojiNames["joy"]
	s := a.stickers[0]
	for _, source := range []string{e.url, s.url} {
		src, err := a.localOrNetworkImage(nil, source, 128)
		if err != nil || src == nil {
			t.Fatal("offline picture", source, err)
		}
		result := fetchImageMedia(context.Background(), client, source, true, t.TempDir())
		if result.err != nil || result.poster == nil {
			t.Fatal("offline original viewer", result.err)
		}
	}
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "消息输入框")
	tt.Type("::joy")
	capturePrivateRound(t, tt, "official-emoji-picker-offline")
	click(t, tt, "表情 :joy:")
	if a.draft != ":joy: " {
		t.Fatal("emoji protocol changed", a.draft)
	}
	tt.Type("[" + s.code)
	capturePrivateRound(t, tt, "official-sticker-picker-offline")
	click(t, tt, "贴纸 ["+s.code+"]")
	body := ":joy: [" + s.code + "]"
	if a.draft != body+" " {
		t.Fatal("sticker protocol changed", a.draft)
	}
	if !a.send(body) || a.messages[len(a.messages)-1].body != body {
		t.Fatal("offline fixture send changed original codes")
	}
	draft := &dmDraft{Text: body}
	a.preparePrivateDraft(draft)
	if draft.payload()["text"] != body {
		t.Fatal("private send changed original codes")
	}
	managed := mainManagedFixture()
	defer managed.closeAccountFeatures()
	managed.managedDraft().Text = body
	managed.sendManagedChat()
	select {
	case request := <-managed.managedChat.conn.commands:
		if request["text"] != body {
			t.Fatal("managed send changed original codes")
		}
	default:
		t.Fatal("missing managed message")
	}
	if offline.calls.Load() != 0 {
		t.Fatalf("offline UI attempted %d requests", offline.calls.Load())
	}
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

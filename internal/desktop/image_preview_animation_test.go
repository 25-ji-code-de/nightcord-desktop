package desktop

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestCompressedPreviewFetchesAnimationOnlyOnPlay(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := animatedFixture(t, format)
			var originals, previews atomic.Int32
			originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("download") == "1" {
					originals.Add(1)
					w.Write(data)
				} else {
					previews.Add(1)
					w.Write(testMediaPNG())
				}
			})
			a := navigationFixture()
			defer a.clearImageMedia()
			defer a.clearImageAnimation()
			p := sekaiPart{kind: "image", text: originalFixtureURL, desc: map[string]string{"alt": "动画"}}
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				a.beginImageMediaFrame(c)
				ui.Column(c).Fill().Children(func() { a.imageMessage(c, originalFixtureURL, p) })
				a.imageDialog(c)
			}, 760, 600)
			waitForImage(t, tt, "消息中的图片")
			if originals.Load() != 0 || previews.Load() != 1 {
				t.Fatal("original fetched before play", originals.Load(), previews.Load())
			}
			click(t, tt, "播放列表动图")
			awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
			if originals.Load() != 1 {
				t.Fatal("play did not fetch original")
			}
			click(t, tt, "停止列表动图")
			click(t, tt, "预览图片")
			waitForImage(t, tt, "查看中的图片")
			// Opening the viewer only loads its compressed representation.
			if originals.Load() != 1 {
				t.Fatal("opening viewer fetched original")
			}
			a.startImageAnimation()
			awaitPrivateUI(t, tt, func() bool { return a.imageView.animation != nil && a.imageView.animation.player != nil })
			if originals.Load() != 2 {
				t.Fatal("viewer playback used compressed bytes", originals.Load())
			}
			if a.imageView.media.loadedOriginal {
				t.Fatal("animation incorrectly marked preview as decoded original")
			}
		})
	}
}

type offlineImageTransport struct{ calls *atomic.Int32 }

func (f offlineImageTransport) RoundTrip(*http.Request) (*http.Response, error) {
	f.calls.Add(1)
	return nil, errors.New("fixture offline")
}
func TestLegacyOriginalCacheServesPreviewAndExplicitAnimation(t *testing.T) {
	for _, dir := range []string{"mygo-netimage", "nightcord-desktop/images"} {
		t.Run(dir, func(t *testing.T) {
			root := t.TempDir()
			data := animatedFixture(t, "gif")
			var calls atomic.Int32
			client := &http.Client{Transport: offlineImageTransport{&calls}}
			writeImageCache(filepath.Join(root, dir), imageCacheName(originalFixtureURL), data, imageCacheMeta{FreshUntil: time.Now().Add(-time.Hour)})
			preview := mediaURL(originalFixtureURL, "", 960, false)
			result := fetchImageMedia(context.Background(), client, preview, false, root)
			if result.err != nil || result.poster == nil || calls.Load() != 0 {
				t.Fatal("legacy original preview unavailable", result.err, calls.Load())
			}
			original := mediaURL(originalFixtureURL, "", 0, true)
			player, err := loadCachedImageAnimation(context.Background(), client, original, root)
			if err != nil {
				t.Fatal(err)
			}
			player.Close()
			if calls.Load() != 0 {
				t.Fatal("offline original was not reused")
			}
			if _, err := os.Stat(filepath.Join(root, "nightcord-desktop/images", imageCacheName(preview))); !os.IsNotExist(err) {
				t.Fatal("original was relabeled as preview disk entry")
			}
			if _, _, err := fetchImageBytes(context.Background(), client, preview+"&signature=other", root); err == nil {
				t.Fatal("different signed resource reused")
			}
		})
	}
}
func TestPreviewCacheNeverSuppliesOriginalAndPrivatePlaybackSkipsDisk(t *testing.T) {
	root := imageTestCache(t)
	var calls atomic.Int32
	client := &http.Client{Transport: offlineImageTransport{&calls}}
	preview := mediaURL(originalFixtureURL, "", 960, false)
	original := mediaURL(originalFixtureURL, "", 0, true)
	writeImageCache(filepath.Join(root, "nightcord-desktop/images"), imageCacheName(preview), testMediaPNG(), imageCacheMeta{FreshUntil: time.Now().Add(time.Hour)})
	if _, _, err := fetchImageBytes(context.Background(), client, original, root); err == nil {
		t.Fatal("preview supplied original")
	}
	data := animatedFixture(t, "gif")
	writeImageCache(filepath.Join(root, "mygo-netimage"), imageCacheName(originalFixtureURL), data, imageCacheMeta{FreshUntil: time.Now().Add(time.Hour)})
	old := mediaClient
	mediaClient = client
	defer func() { mediaClient = old }()
	a := newDesktop()
	anim := a.newImageAnimation(originalFixtureURL, true)
	defer closeImageAnimation(anim)
	select {
	case r := <-anim.pending:
		if r.player != nil {
			r.player.Close()
			t.Fatal("private playback reused public disk cache")
		}
		if r.err == nil {
			t.Fatal("missing offline error")
		}
	case <-time.After(time.Second):
		t.Fatal("private playback did not settle")
	}
}

func TestLegacyImageWithoutMetadataStillWorksOffline(t *testing.T) {
	root := t.TempDir()
	source := "https://external.fixture.invalid/old.png"
	dir := filepath.Join(root, "mygo-netimage")
	os.MkdirAll(dir, 0700)
	os.WriteFile(filepath.Join(dir, imageCacheName(source)), testMediaPNG(), 0600)
	var calls atomic.Int32
	result := fetchImageMedia(context.Background(), &http.Client{Transport: offlineImageTransport{&calls}}, source, false, root)
	if result.err != nil || result.poster == nil || calls.Load() != 1 {
		t.Fatal("metadata-free old image lost", result.err, calls.Load())
	}
}

func TestSavedPreviewDoesNotMasqueradeAsOriginal(t *testing.T) {
	preview := mediaURL(originalFixtureURL, "", 960, false)
	original := mediaURL(originalFixtureURL, "", 0, true)
	if reusableImageRepresentation(preview, original) || reusableImageRepresentation(preview, mediaURL(originalFixtureURL, "", 1600, false)) {
		t.Fatal("saved preview promoted")
	}
	if !reusableImageRepresentation(originalFixtureURL, preview) || !reusableImageRepresentation(preview, preview) {
		t.Fatal("usable representation rejected")
	}
	for _, suffix := range []string{"?w=480", "?format=png", "?preview=1"} {
		if reusableImageRepresentation(originalFixtureURL+suffix, original) {
			t.Fatal("transformed original promoted", suffix)
		}
	}
}

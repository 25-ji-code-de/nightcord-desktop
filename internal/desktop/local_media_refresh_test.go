package desktop

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
)

func localRefreshUI(a *desktop, width int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		a.drainUpdates()
		c.SetTheme(a.theme)
		ui.Scroll(c).Fill().Padding(16).Children(func() { a.localMediaSettings(c) })
	}, width, 640)
}

func TestLocalMediaRefreshStaticToAnimation(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			var requests atomic.Int32
			data := animatedFixture(t, format)
			originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Header.Get("Cache-Control") != "no-cache" {
					t.Error("refresh did not request revalidation")
				}
				w.Write(data)
			})
			a := mediaLibraryFixture(t)
			defer a.shutdown()
			e := localMediaEntry{Name: "更新夹具", Group: "工作", URL: originalFixtureURL, Token: "[sticker:" + originalFixtureURL + "]"}
			if err := a.localMedia.store(testMediaPNG(), e); err != nil {
				t.Fatal(err)
			}
			old := a.localMedia.entries[0]
			preview := mediaurl.Preview(e.URL, 480)
			// A previous render has already decoded the old static original.
			var entry *imageMedia
			chat := ui.NewTester(func(c *ui.Context) {
				a.beginImageMediaFrame(c)
				entry = a.loadImageMedia(c, preview, false)
				a.messageBody(c, "前文 "+e.Token+" 后文")
			}, 760, 180)
			chat.Frame()
			if entry.format != "" || entry.poster == nil {
				t.Fatal("fixture is not a static saved image")
			}
			oldEntry := entry
			width := map[string]int{"gif": 360, "apng": 760, "webp": 1200}[format]
			tt := localRefreshUI(a, width)
			tt.Frame()
			click(t, tt, "更新离线副本")
			awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
			if a.localMedia.problem != "" || !tt.HasText("离线副本已更新。") {
				t.Fatal("refresh failed", a.localMedia.problem)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("local-refresh-%s-%d", format, width))
			updated := a.localMedia.entries[0]
			if len(a.localMedia.entries) != 1 || updated.Hash == old.Hash || updated.URL != e.URL || updated.Token != e.Token || updated.Group != e.Group {
				t.Fatal("replacement changed identity or retained duplicate", updated)
			}
			if _, err := os.Stat(filepath.Join(a.localMedia.root, old.Hash)); !os.IsNotExist(err) {
				t.Fatal("old blob retained", err)
			}
			p := awaitTextSticker(t, chat, a)
			if entry == oldEntry || entry.format != format || len(p.frames) < 2 {
				t.Fatal("old preview hid updated animation")
			}
			first := bytes.Clone(chat.Image().Pix)
			chat.Advance(110 * time.Millisecond)
			if bytes.Equal(first, chat.Image().Pix) {
				t.Fatal("updated inline sticker did not animate")
			}
			// A second update must release an already playing copy as well.
			a.refreshLocalMedia(updated)
			awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
			if len(a.textAnimations) != 0 {
				t.Fatal("update retained the previous inline player")
			}
			// Reopen the library, then explicitly play the original without
			// loading its exact URL into the in-memory preview map first.
			a.clearImageMedia()
			a.localMedia = localMediaLibrary{}
			a.ensureLocalMedia()
			anim := a.newImageAnimation(e.URL)
			defer closeImageAnimation(anim)
			select {
			case result := <-anim.pending:
				if result.err != nil || result.player == nil {
					t.Fatal("offline original did not play", result.err)
				}
				result.player.Close()
			case <-time.After(5 * time.Second):
				t.Fatal("offline playback did not finish loading")
			}
			if requests.Load() != 2 {
				t.Fatal("saved preview/original unnecessarily requested network", requests.Load())
			}
		})
	}
}

func TestLocalMediaRefreshFailureKeepsCopyAndRetries(t *testing.T) {
	for _, failure := range []string{"http", "corrupt", "index"} {
		t.Run(failure, func(t *testing.T) {
			imageTestCache(t)
			var succeed atomic.Bool
			data := animatedFixture(t, "gif")
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !succeed.Load() && failure == "http" {
					w.WriteHeader(503)
				} else if !succeed.Load() && failure == "corrupt" {
					w.Write([]byte("broken"))
				} else {
					w.Write(data)
				}
			}))
			defer server.Close()
			a := mediaLibraryFixture(t)
			defer a.shutdown()
			if err := a.localMedia.store(testMediaPNG(), localMediaEntry{Name: "保留我", URL: server.URL}); err != nil {
				t.Fatal(err)
			}
			old := a.localMedia.entries[0]
			index := filepath.Join(a.localMedia.root, "index.json")
			if failure == "index" {
				if err := os.Rename(index, index+".backup"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(index, 0700); err != nil {
					t.Fatal(err)
				}
			}
			tt := localRefreshUI(a, 360)
			tt.Frame()
			click(t, tt, "更新离线副本")
			awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
			if a.localMedia.problem == "" || a.localMedia.entries[0] != old {
				t.Fatal("failed refresh destroyed old metadata")
			}
			if raw := a.savedImageBytes(server.URL); !bytes.Equal(raw, testMediaPNG()) {
				t.Fatal("failed refresh destroyed old bytes")
			}
			capturePrivateRound(t, tt, "local-refresh-failed-"+failure)
			if failure == "index" {
				if err := os.Remove(index); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(index+".backup", index); err != nil {
					t.Fatal(err)
				}
			}
			succeed.Store(true)
			click(t, tt, "更新离线副本")
			awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
			if a.localMedia.problem != "" || a.localMedia.entries[0].Hash == old.Hash {
				t.Fatal("retry failed", a.localMedia.problem)
			}
		})
	}
}

func TestLocalMediaRefreshLateEditsAndCancellation(t *testing.T) {
	for _, action := range []string{"delete", "move", "cancel", "account"} {
		t.Run(action, func(t *testing.T) {
			imageTestCache(t)
			started, finish := make(chan struct{}), make(chan struct{})
			data := animatedFixture(t, "gif")
			a := mediaLibraryFixture(t)
			defer a.shutdown()
			if err := a.localMedia.store(testMediaPNG(), localMediaEntry{Name: "原名", Group: "原组", URL: "https://example.invalid/refresh"}); err != nil {
				t.Fatal(err)
			}
			old := a.localMedia.entries[0]
			a.runLocalMediaUpdate(&old, func(context.Context) ([]byte, localMediaEntry, error) {
				close(started)
				<-finish
				return data, old, nil
			})
			<-started
			tt := localRefreshUI(a, 360)
			tt.Frame()
			switch action {
			case "delete":
				click(t, tt, "删除本地副本")
			case "move":
				a.localMedia.group = "新组"
				click(t, tt, "移动分组")
			case "cancel":
				click(t, tt, "取消缓存")
			case "account":
				a.serverURL = "https://other.invalid"
				a.ensureLocalMedia()
			}
			close(finish)
			deadline := time.Now().Add(5 * time.Second)
			for len(a.updates) == 0 && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			tt.Frame()
			switch action {
			case "delete", "account":
				if len(a.localMedia.entries) != 0 {
					t.Fatal("late refresh resurrected old item")
				}
			case "move":
				e := a.localMedia.entries[0]
				if e.Group != "新组" || e.Hash == old.Hash {
					t.Fatal("refresh overwrote edit", e)
				}
			case "cancel":
				if a.localMedia.entries[0] != old || a.localMedia.busy {
					t.Fatal("cancelled result committed")
				}
			}
		})
	}
}

func TestLocalMediaRefreshBundledSourceStaysOffline(t *testing.T) {
	for source := range bundledMedia.manifest.Resources {
		imageTestCache(t)
		a := mediaLibraryFixture(t)
		defer a.shutdown()
		if err := a.localMedia.store(testMediaPNG(), localMediaEntry{Name: "官方资源", URL: source}); err != nil {
			t.Fatal(err)
		}
		tt := localRefreshUI(a, 360)
		tt.Frame()
		click(t, tt, "恢复内置副本")
		awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
		if a.localMedia.problem != "" || a.localMedia.entries[0].Hash != bundledMedia.manifest.Resources[source].SHA256 {
			t.Fatal("bundled restore fetched network or used wrong bytes", a.localMedia.problem)
		}
		return
	}
	// Lite deliberately has no embedded entries; remote refresh is covered above.
}

func TestLocalMediaRefreshStopsVisiblePlayerAndKeepsOtherResources(t *testing.T) {
	imageTestCache(t)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(testMediaPNG()) }))
	defer server.Close()
	a := mediaLibraryFixture(t)
	defer a.shutdown()
	if err := a.localMedia.store(data, localMediaEntry{Name: "变回静态", URL: server.URL}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.drainUpdates()
		a.beginImageMediaFrame(c)
		a.imageMessage(c, server.URL, sekaiPart{})
	}, 360, 400)
	player := awaitAutoPlayer(t, tt, a)
	a.refreshLocalMedia(a.localMedia.entries[0])
	awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
	if player.Playing() || len(a.autoAnimations) != 0 || a.imageMedia[imageMediaKey{server.URL, false}].format != "" {
		t.Fatal("static replacement retained old automatic player")
	}
	// Resource identity must include signatures; also discard both original
	// and preview caches, so deleting the saved copy cannot revive old bytes.
	source := originalFixtureURL + "?token=one"
	other := originalFixtureURL + "?token=two"
	urls := []string{source, mediaurl.Preview(source, 480), mediaurl.Original(source), other}
	root := imageCacheRoot()
	for _, url := range urls {
		a.imageMedia[imageMediaKey{url, false}] = &imageMedia{cancel: func() {}}
		writeImageCache(filepath.Join(root, "nightcord-desktop/images"), imageCacheName(url), data, imageCacheMeta{FreshUntil: time.Now().Add(time.Hour)})
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.imageMedia[imageMediaKey{urls[1], false}].cancel = cancel
	a.invalidateLocalMedia(source)
	if ctx.Err() == nil {
		t.Fatal("in-flight old preview not cancelled")
	}
	for _, url := range urls {
		_, err := os.Stat(filepath.Join(root, "nightcord-desktop/images", imageCacheName(url)))
		if url == other {
			if err != nil || a.imageMedia[imageMediaKey{url, false}] == nil {
				t.Fatal("unrelated signature invalidated")
			}
		} else if !os.IsNotExist(err) || a.imageMedia[imageMediaKey{url, false}] != nil {
			t.Fatal("stale representation retained", url)
		}
	}
}

func TestLocalMediaRefreshCancelDoesNotCompleteNewJob(t *testing.T) {
	a := mediaLibraryFixture(t)
	defer a.shutdown()
	oldDone, newDone := make(chan struct{}), make(chan struct{})
	a.runLocalMediaJob(func(context.Context) ([]byte, localMediaEntry, error) {
		<-oldDone
		return testMediaPNG(), localMediaEntry{Name: "cancelled"}, nil
	})
	a.cancelLocalMediaJob()
	a.runLocalMediaJob(func(context.Context) ([]byte, localMediaEntry, error) {
		<-newDone
		return testMediaPNG(), localMediaEntry{Name: "new"}, nil
	})
	close(oldDone)
	deadline := time.Now().Add(5 * time.Second)
	for len(a.updates) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a.drainUpdates()
	if !a.localMedia.busy || len(a.localMedia.entries) != 0 {
		t.Fatal("cancelled callback completed new job")
	}
	close(newDone)
	tt := localRefreshUI(a, 360)
	awaitPrivateUI(t, tt, func() bool { return !a.localMedia.busy })
	if len(a.localMedia.entries) != 1 || a.localMedia.entries[0].Name != "new" {
		t.Fatal("replacement job lost")
	}
}

func TestLocalMediaAnimatedWebPThumbnailBound(t *testing.T) {
	data := bytes.Clone(animatedFixture(t, "webp"))
	// VP8X canvas dimensions are 24-bit little endian, minus one. Keep the
	// original small frames in a larger valid canvas to exercise downscaling.
	if string(data[12:16]) != "VP8X" {
		t.Fatal("fixture has no extended header")
	}
	copy(data[24:27], []byte{255, 3, 0}) // 1024
	copy(data[27:30], []byte{255, 1, 0}) // 512
	if err := validateLocalMedia(data); err != nil {
		t.Fatal(err)
	}
	src, err := localMediaBitmap(data)
	if err != nil {
		t.Fatal(err)
	}
	w, h := ui.ImageSize(src)
	if w != 512 || h != 256 {
		t.Fatal("animated thumbnail exceeded static thumbnail budget", w, h)
	}
}

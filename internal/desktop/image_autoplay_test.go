package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func awaitAutoPlayer(t *testing.T, tt *ui.Tester, a *desktop) *ui.VideoPlayer {
	t.Helper()
	var player *ui.VideoPlayer
	awaitPrivateUI(t, tt, func() bool {
		for _, p := range a.autoAnimations {
			if p.animation.player != nil {
				player = p.animation.player
				return true
			}
		}
		return false
	})
	return player
}

func TestAutoplayStopBackgroundAndReplacement(t *testing.T) {
	imageTestCache(t)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearImageMedia()
	source := server.URL + "/first"
	visible := true
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		ui.Column(c).Fill().Children(func() {
			if visible {
				a.imageMessage(c, source, sekaiPart{})
			}
		})
	}, 360, 400)
	p := awaitAutoPlayer(t, tt, a)
	click(t, tt, "停止列表动图")
	tt.Advance(time.Second)
	if p.Playing() || len(a.autoAnimations) != 0 || !tt.HasText("播放列表动图") {
		t.Fatal("stop was undone by autoplay")
	}
	click(t, tt, "播放列表动图")
	awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
	p = a.inlineAnimation.animation.player
	a.setWindowAway(true) // No frame is needed to release a hidden window's decoders.
	if p.Playing() || a.inlineAnimation != nil || len(a.autoAnimations) != 0 {
		t.Fatal("background retained playback")
	}
	tt.Frame()
	source = server.URL + "/second"
	a.setWindowAway(false)
	p = awaitAutoPlayer(t, tt, a)
	source = server.URL + "/third"
	tt.Frame()
	if p.Playing() {
		t.Fatal("replacement retained old decoder")
	}
	p = awaitAutoPlayer(t, tt, a)
	visible = false
	tt.Frame()
	if p.Playing() || len(a.autoAnimations) != 0 {
		t.Fatal("unmounted image retained player")
	}
}

func TestAutoplayUsesPreviewBytesAndBoundsPlayers(t *testing.T) {
	imageTestCache(t)
	var previews, originals atomic.Int32
	data := animatedFixture(t, "apng")
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			originals.Add(1)
		} else {
			previews.Add(1)
		}
		w.Write(data)
	})
	a := newDesktop()
	defer a.clearImageMedia()
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		ui.Row(c).Fill().Children(func() {
			for i := 0; i < 8; i++ {
				ui.Box(c.Key(i)).Width(190).Height(160).Children(func() { a.imageMessage(c, originalFixtureURL, sekaiPart{}) })
			}
		})
	}, 1600, 400)
	awaitAutoPlayer(t, tt, a)
	tt.Advance(time.Second)
	if previews.Load() != 1 || originals.Load() != 0 || len(a.autoAnimations) != maxAutoAnimations {
		t.Fatal("autoplay downloaded originals or exceeded limit", previews.Load(), originals.Load(), len(a.autoAnimations))
	}
	players := []*ui.VideoPlayer{}
	for _, p := range a.autoAnimations {
		if p.animation.player != nil {
			players = append(players, p.animation.player)
		}
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if len(a.autoAnimations) != 0 {
		t.Fatal("reduced motion retained players")
	}
	for _, p := range players {
		if p.Playing() {
			t.Fatal("reduced motion left decoder running")
		}
	}
}

func TestAutoplayCustomStickerPrivateLifecycle(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			root := imageTestCache(t)
			data := animatedFixture(t, format)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
			defer server.Close()
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			body := fmt.Sprintf("<$SEKAI:Stamp:custom=true:%s>", server.URL)
			tt := ui.NewTester(func(c *ui.Context) {
				a.beginImageMediaFrame(c)
				ui.Column(c).Fill().Children(func() { a.managedMessageBody(c, dmMessage{Seq: 2, Text: body}) })
			}, 360, 400)
			p := awaitAutoPlayer(t, tt, a)
			waitForImage(t, tt, "消息中的动态贴纸")
			deadline := time.Now().Add(5 * time.Second)
			for imagePixel(t, tt, "消息中的动态贴纸").R == 255 {
				if time.Now().After(deadline) {
					t.Fatal("sticker did not advance")
				}
				time.Sleep(time.Millisecond)
				tt.Advance(100 * time.Millisecond)
			}
			capturePrivateRound(t, tt, "autoplay-sticker-"+format)
			if _, err := os.Stat(filepath.Join(root, "nightcord-desktop/images", imageCacheName(server.URL))); !os.IsNotExist(err) {
				t.Fatal("private sticker persisted", err)
			}
			a.failManaged(&roomsError{Code: "not_found"})
			if p.Playing() || len(a.autoAnimations) != 0 || len(a.imageMedia) != 0 {
				t.Fatal("revocation retained private animation")
			}
		})
	}
}

func TestAutoplayPendingDecodeCancelledWithoutFrame(t *testing.T) {
	a := newDesktop()
	defer a.clearImageMedia()
	data := animatedFixture(t, "gif")
	source := "https://fixture.invalid/held.gif"
	a.imageMedia = map[imageMediaKey]*imageMedia{
		{source, false}: {imageMediaResult: decodeImageMedia(data, false), cancel: func() {}},
	}
	// Occupy the shared decoder workers, then cancel while autoplay is queued.
	for i := 0; i < cap(imageMediaWorkers); i++ {
		imageMediaWorkers <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(imageMediaWorkers); i++ {
			<-imageMediaWorkers
		}
	}()
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		a.imageMessage(c, source, sekaiPart{})
	}, 360, 400)
	tt.Frame()
	if len(a.autoAnimations) != 1 {
		t.Fatal("missing queued animation")
	}
	var pending <-chan imageAnimationResult
	for _, p := range a.autoAnimations {
		pending = p.animation.pending
	}
	a.setWindowAway(true)
	select {
	case r, ok := <-pending:
		if ok || r.player != nil {
			t.Fatal("cancelled decode created a player")
		}
	case <-time.After(time.Second):
		t.Fatal("queued decode did not cancel")
	}
	tt.Frame()
	if len(a.autoAnimations) != 0 {
		t.Fatal("hidden view restarted decode")
	}
}

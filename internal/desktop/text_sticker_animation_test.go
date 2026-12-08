package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func awaitTextSticker(t *testing.T, tt *ui.Tester, a *desktop) *textStickerAnimation {
	t.Helper()
	var found *textStickerAnimation
	awaitPrivateUI(t, tt, func() bool {
		for _, p := range a.textAnimations {
			if len(p.frames) > 1 {
				found = p
				return true
			}
		}
		return false
	})
	return found
}

func TestTextStickerPlaybackCopyAndScope(t *testing.T) {
	for _, mode := range []string{"public", "rich", "managed", "dm"} {
		for _, format := range []string{"gif", "apng", "webp"} {
			t.Run(mode+"/"+format, func(t *testing.T) {
				data := animatedFixture(t, format)
				var requests atomic.Int32
				root := stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) })
				a := mainDMFixture()
				if mode == "managed" {
					a = mainManagedFixture()
				} else if mode != "dm" {
					a.panel = "chat"
				}
				defer a.closeAccountFeatures()
				defer a.clearImageMedia()
				body := "前文 [fixture_animated] 后文"
				if mode == "rich" {
					body = "**前文** [fixture_animated] 后文"
				}
				width := map[string]int{"gif": 360, "apng": 760, "webp": 1200}[format]
				tt := ui.NewTester(func(c *ui.Context) {
					a.beginImageMediaFrame(c)
					c.SetTheme(a.theme)
					ui.Column(c).Fill().Background(a.colors.canvas).Padding(12).Children(func() {
						switch mode {
						case "dm":
							a.privateMessageBody(c, dmMessage{Seq: 1, Text: body}, false)
						case "managed":
							a.managedMessageBody(c, dmMessage{Seq: 1, Text: body})
						default:
							a.messageBody(c, body)
						}
					})
				}, width, 180)
				awaitTextSticker(t, tt, a)
				first := bytes.Clone(tt.Image().Pix)
				tt.Advance(110 * time.Millisecond)
				if bytes.Equal(first, tt.Image().Pix) {
					t.Fatal("inline sticker pixels did not advance")
				}
				capturePrivateRound(t, tt, "text-sticker-"+mode+"-"+format)
				tt.ClickAt(18, 35)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(ui.Cmd, ui.KeyC)
				want := strings.ReplaceAll(body, "**", "")
				if tt.Clipboard() != want {
					t.Fatalf("animated text lost selection: %q, want %q", tt.Clipboard(), want)
				}
				tt.Advance(150 * time.Millisecond)
				tt.Key(ui.Cmd, ui.KeyC)
				if tt.Clipboard() != want || requests.Load() != 1 {
					t.Fatal("playback rebuilt selection or reloaded bytes", tt.Clipboard(), requests.Load())
				}
				if mode == "dm" || mode == "managed" {
					for _, dir := range []string{"nightcord-desktop/images", "mygo-netimage"} {
						if _, err := os.Stat(filepath.Join(root, dir, imageCacheName(privateStickerURL("fixture/animated")))); !os.IsNotExist(err) {
							t.Fatal("private inline sticker entered public cache", err)
						}
					}
				}
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				if len(a.textAnimations) != 0 {
					t.Fatal("reduced motion retained inline players")
				}
				tt.SetPreferences(ui.Preferences{})
				awaitTextSticker(t, tt, a)
				a.setWindowAway(true)
				if len(a.textAnimations) != 0 {
					t.Fatal("background retained inline players without another frame")
				}
				a.setWindowAway(false)
				awaitTextSticker(t, tt, a)
				if mode == "dm" {
					a.closeDM()
				} else if mode == "managed" {
					a.failManaged(&roomsError{Code: "not_found"})
				} else {
					a.panel = "settings"
					tt.Frame()
				}
				if len(a.textAnimations) != 0 {
					t.Fatal("invalid scope retained inline players")
				}
			})
		}
	}
}

func TestTextStickerMixedPlayerLimitAndUnmount(t *testing.T) {
	data := animatedFixture(t, "gif")
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	a := newDesktop()
	defer a.clearImageMedia()
	body := strings.Repeat("[fixture_animated] ", 6)
	visible := true
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		ui.Column(c).Fill().Children(func() {
			if visible {
				a.messageBody(c.Key("block"), "[fixture_animated]")
				a.messageBody(c.Key("inline"), body)
			}
		})
	}, 1200, 400)
	awaitAutoPlayer(t, tt, a)
	awaitTextSticker(t, tt, a)
	if len(a.textAnimations)+len(a.autoAnimations) != maxAutoAnimations {
		t.Fatal("mixed inline and block players exceeded shared limit")
	}
	visible = false
	tt.Frame()
	if len(a.textAnimations)+len(a.autoAnimations) != 0 {
		t.Fatal("unmount retained players")
	}
}

func TestTextStickerCustomViewerAndReplacement(t *testing.T) {
	data := animatedFixture(t, "apng")
	imageTestCache(t)
	var originals atomic.Int32
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			originals.Add(1)
		}
		w.Write(data)
	})
	a := newDesktop()
	defer a.clearImageMedia()
	body := fmt.Sprintf("前文 <$SEKAI:Stamp:custom=true:%s> 后文", originalFixtureURL)
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		ui.Column(c).Fill().Children(func() { a.messageBody(c, body) })
		a.imageDialog(c)
	}, 360, 400)
	awaitTextSticker(t, tt, a)
	if originals.Load() != 0 {
		t.Fatal("inline autoplay fetched original")
	}
	click(t, tt, "预览自定义表情")
	if !a.imageOpen || len(a.textAnimations) != 0 {
		t.Fatal("viewer failed to suspend inline animation")
	}
	tt.Key(0, ui.KeyEscape)
	awaitTextSticker(t, tt, a)
	body = "前文 <$SEKAI:Stamp:custom=true:" + originalFixtureURL + "?v=2> 后文"
	tt.Frame()
	for _, p := range a.textAnimations {
		if !strings.Contains(p.source, "v=2") {
			t.Fatal("replacement retained old player")
		}
	}
	awaitTextSticker(t, tt, a)
}

func TestTextStickerDecodeCancellationAndFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if frames, err := decodeTextSticker(ctx, animatedFixture(t, "gif")); err == nil || len(frames) != 0 {
		t.Fatal("cancelled decoder produced frames")
	}
	if frames, err := decodeTextSticker(context.Background(), []byte("broken")); err == nil || len(frames) != 0 {
		t.Fatal("broken animation accepted")
	}
}

func TestTextStickerOffscreenWithinParagraph(t *testing.T) {
	data := animatedFixture(t, "gif")
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { w.Write(data) })
	a := newDesktop()
	defer a.clearImageMedia()
	var scroll ui.ScrollState
	body := "[fixture_animated]\n" + strings.Repeat("文字继续占据可见区域\n", 40)
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		ui.Scroll(c).Fill().TrackScroll(&scroll).Children(func() { a.messageBody(c, body) })
	}, 360, 180)
	awaitTextSticker(t, tt, a)
	scroll.Y = 250
	for i := 0; i < 4; i++ {
		tt.Frame()
	}
	if len(a.textAnimations) != 0 {
		t.Fatal("clipped object retained player in visible paragraph")
	}
	scroll.Y = 0
	awaitTextSticker(t, tt, a)
}

func TestTextStickerPrivatePendingCancelled(t *testing.T) {
	started, cancelled := make(chan struct{}), make(chan struct{})
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
		close(cancelled)
	})
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		a.privateMessageBody(c, dmMessage{Text: "私信 [fixture_held] 文字"}, false)
	}, 360, 180)
	tt.Frame()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("no inline download")
	}
	a.closeDM()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("closed conversation retained download")
	}
	if len(a.imageMedia) != 0 {
		t.Fatal("closed conversation retained inline media")
	}
}

func TestTextStickerPublicToPrivateAndFailure(t *testing.T) {
	data := animatedFixture(t, "gif")
	var fail atomic.Bool
	var requests atomic.Int32
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if fail.Load() {
			http.Error(w, "missing", 404)
			return
		}
		w.Write(data)
	})
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.panel = "chat"
	body := "文字 [fixture_animated] 保持"
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		if a.panel == "chat" {
			a.messageBody(c, body)
		} else {
			a.privateMessageBody(c, dmMessage{Seq: 1, Text: body}, false)
		}
	}, 360, 180)
	awaitTextSticker(t, tt, a)
	a.panel = "dm"
	tt.Frame()
	awaitTextSticker(t, tt, a)
	if requests.Load() != 2 {
		t.Fatal("private text reused public image bytes")
	}
	for _, p := range a.textAnimations {
		if p.scope == nil || p.scope.dm != a.dm.selected {
			t.Fatal("private text lost scope")
		}
	}
	fail.Store(true)
	body = "文字 [fixture_missing] 保持"
	awaitPrivateUI(t, tt, func() bool {
		entry := a.imageMedia[imageMediaKey{privateStickerURL("fixture/missing"), false}]
		return entry != nil && entry.err != nil
	})
	if len(a.textAnimations) != 0 {
		t.Fatal("failed replacement retained old animation")
	}
	click(t, tt, body)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != body {
		t.Fatal("failed image lost literal fallback", tt.Clipboard())
	}
}

func TestTextStickerFrameBudget(t *testing.T) {
	// Valid compressed GIF, within the shared 32M paletted-pixel limit, but
	// larger than the additional 32 MiB RGBA budget for inline playback.
	frame := image.NewPaletted(image.Rect(0, 0, 256, 256), color.Palette{color.Black})
	g := &gif.GIF{Config: image.Config{Width: 256, Height: 256}}
	for i := 0; i < 129; i++ {
		g.Image = append(g.Image, frame)
		g.Delay = append(g.Delay, 1)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, g); err != nil {
		t.Fatal(err)
	}
	if _, err := animationFormat(data.Bytes()); err != nil {
		t.Fatal("invalid budget fixture", err)
	}
	if frames, err := decodeTextSticker(context.Background(), data.Bytes()); err == nil || len(frames) != 0 {
		t.Fatal("oversized inline animation retained partial frame buffers")
	}
}

func TestTextStickerResponsiveSizes(t *testing.T) {
	src := decodeImageMedia(animatedFixture(t, "gif"), false).poster
	for _, width := range []int{360, 480, 481, 600, 601, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				for _, library := range []bool{false, true} {
					w, h := textStickerSize(c, src, false, library)
					limit := 600
					if library {
						limit = 480
					}
					want := float32(60)
					if width <= limit {
						want = 48
					}
					if h != want || w != want*1.5 {
						t.Fatal("main inline dimensions", library, w, h)
					}
				}
				w, h := textStickerSize(c, src, true, true)
				want := float32(120)
				if width <= 480 {
					want = 80
				}
				if h != want || w != want*1.5 {
					t.Fatal("main standalone text-sticker dimensions", w, h)
				}
			}, width, 180)
			tt.Frame()
		})
	}
}

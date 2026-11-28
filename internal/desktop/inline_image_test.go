package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func imageTestCache(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", root)
	t.Setenv("LOCALAPPDATA", root)
	return root
}

func imagePixel(t *testing.T, tt *ui.Tester, label string) color.RGBA {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatal("missing picture", label)
	}
	return tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
}

func TestInlineImagePlaybackAndSharedPreview(t *testing.T) {
	imageTestCache(t)
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := animatedFixture(t, format)
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) }))
			defer server.Close()
			for _, width := range []int{360, 760} {
				a := newDesktop()
				defer a.clearImageMedia()
				defer a.clearImageAnimation()
				// An extensionless URL exercises byte-based animation detection.
				url := fmt.Sprintf("%s/asset-%d", server.URL, width)
				p := sekaiPart{kind: "image", text: url, raw: url, desc: map[string]string{"alt": "动态图片预览"}}
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(a.theme)
					a.beginImageMediaFrame(c)
					ui.Column(c).Fill().Padding(12).Children(func() { a.messageBlock(c, p, "inline") })
					a.imageDialog(c)
				}, width, 540)
				waitForImage(t, tt, "消息中的图片")
				tt.Advance(200 * time.Millisecond)
				if pixel := imagePixel(t, tt, "消息中的图片"); pixel.R != 255 || pixel.G != 0 {
					t.Fatal("missing first poster", format, pixel)
				}
				click(t, tt, "播放列表动图")
				awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
				player := a.inlineAnimation.animation.player
				deadline := time.Now().Add(5 * time.Second)
				for imagePixel(t, tt, "消息中的动图").R == 255 {
					if time.Now().After(deadline) {
						t.Fatal("list did not advance")
					}
					time.Sleep(time.Millisecond)
					tt.Advance(100 * time.Millisecond)
				}
				click(t, tt, "暂停列表动图")
				pixel := imagePixel(t, tt, "消息中的动图")
				tt.Advance(time.Second)
				if player.Playing() || pixel != imagePixel(t, tt, "消息中的动图") {
					t.Fatal("list pause moved")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("inline-%s-%d", format, width))
				click(t, tt, "继续列表动图")
				if !player.Playing() {
					t.Fatal("resume did not play")
				}
				click(t, tt, "预览图片")
				if a.inlineAnimation != nil || player.Playing() {
					t.Fatal("viewer left list player running")
				}
				waitForImage(t, tt, "查看中的图片")
				click(t, tt, "图片选项")
				click(t, tt, "播放动图")
				awaitPrivateUI(t, tt, func() bool { return a.imageView.animation != nil && a.imageView.animation.player != nil })
				if !a.imageView.more {
					click(t, tt, "图片选项")
				}
				click(t, tt, "图片原尺寸")
				click(t, tt, "关闭图片")
				tt.Advance(250 * time.Millisecond)
				click(t, tt, "播放列表动图")
				awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				if a.inlineAnimation != nil || imagePixel(t, tt, "消息中的图片").R != 255 || !tt.HasText("已减少动画") {
					t.Fatal("reduced motion lost poster")
				}
				click(t, tt, "播放列表动图")
				if a.inlineAnimation != nil {
					t.Fatal("reduced motion started playback")
				}
			}
			if requests.Load() != 2 {
				t.Fatal("preview/play/viewer/original downloaded again", requests.Load())
			}
		})
	}
}

func TestWebPFirstPreviewWithReducedMotion(t *testing.T) {
	imageTestCache(t)
	data := animatedFixture(t, "webp")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearImageMedia()
	a.openImage(server.URL, false)
	tt := ui.NewTester(a.view, 760, 540)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	waitForImage(t, tt, "查看中的图片")
	if a.imageView.animation != nil || imagePixel(t, tt, "查看中的图片").R != 255 {
		t.Fatal("WebP poster required playback")
	}
	capturePrivateRound(t, tt, "webp-first-reduced")
}

func TestInlineImageStopsOutsideList(t *testing.T) {
	imageTestCache(t)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearImageMedia()
	a.messages = nil
	for i := 0; i < 40; i++ {
		body := "普通消息"
		if i == 0 || i == 39 {
			body = "<$SEKAI:Image::" + server.URL + ">"
		}
		a.messages = append(a.messages, message{id: i + 1, body: body, author: member{name: "雪"}})
	}
	tt := ui.NewTester(a.view, 760, 540)
	a.list.ScrollTo(0, ui.Start)
	tt.Frame()
	waitForImage(t, tt, "播放列表动图")
	click(t, tt, "播放列表动图")
	awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
	player := a.inlineAnimation.animation.player
	a.list.ScrollToEnd()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	if a.inlineAnimation != nil || player.Playing() {
		t.Fatal("offscreen player remained active")
	}
	waitForImage(t, tt, "播放列表动图")
	click(t, tt, "播放列表动图")
	awaitPrivateUI(t, tt, func() bool { return a.inlineAnimation != nil && a.inlineAnimation.animation.player != nil })
	a.panel = "tasks"
	tt.Frame()
	if a.inlineAnimation != nil {
		t.Fatal("hidden chat retained playback")
	}
}

func TestImageSpoilerAndScopeCancellation(t *testing.T) {
	imageTestCache(t)
	arrived, cancelled := make(chan struct{}, 2), make(chan struct{}, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
		cancelled <- struct{}{}
	}))
	defer server.Close()
	a := newDesktop()
	defer a.clearImageMedia()
	p := sekaiPart{kind: "image", text: server.URL, raw: server.URL, desc: map[string]string{"spoiler": "true"}}
	tt := ui.NewTester(func(c *ui.Context) { a.messageBlock(c, p, "secret") }, 400, 300)
	if len(a.imageMedia) != 0 || len(arrived) != 0 {
		t.Fatal("spoiler downloaded before reveal")
	}
	click(t, tt, "点击显示图片")
	select {
	case <-arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("request missing")
	}
	a.activateIdentity("another-user")
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("scope did not cancel image")
	}
	if len(a.imageMedia) != 0 {
		t.Fatal("scope retained image data")
	}
}

func TestImageCacheOfflineAndPolicy(t *testing.T) {
	root := t.TempDir()
	data := animatedFixture(t, "webp")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Cache-Control", "max-age=0")
		w.Header().Set("ETag", "\"one\"")
		if r.Header.Get("If-None-Match") == "\"one\"" {
			w.WriteHeader(304)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	load := func() imageMediaResult {
		return fetchImageMedia(context.Background(), server.Client(), server.URL, false, root)
	}
	if result := load(); result.err != nil || result.poster == nil {
		t.Fatal("first load", result.err)
	}
	if result := load(); result.err != nil || result.format != "webp" || requests.Load() != 2 {
		t.Fatal("conditional refresh", result.err, requests.Load())
	}
	server.Close()
	if result := load(); result.err != nil || result.poster == nil {
		t.Fatal("offline cache lost", result.err)
	}
	for _, policy := range []string{"no-store", "private", "no-cache, max-age=123"} {
		meta, store := imageCachePolicy(http.Header{"Cache-Control": {policy}}, imageCacheMeta{})
		if policy != "no-cache, max-age=123" && store {
			t.Fatal("private cache persisted")
		}
		if policy == "no-cache, max-age=123" && time.Now().Before(meta.FreshUntil) {
			t.Fatal("no-cache ignored")
		}
	}
	// Existing toolkit entries are read without requiring a new download.
	legacyURL := "http://127.0.0.1:1/legacy"
	writeImageCache(filepath.Join(root, "mygo-netimage"), imageCacheName(legacyURL), testMediaPNG(), imageCacheMeta{FreshUntil: time.Now().Add(time.Hour)})
	if result := fetchImageMedia(context.Background(), server.Client(), legacyURL, false, root); result.err != nil || result.poster == nil {
		t.Fatal("legacy offline cache lost", result.err)
	}
	forgetImageDisk(legacyURL, root)
	if _, err := os.Stat(filepath.Join(root, "mygo-netimage", imageCacheName(legacyURL))); !os.IsNotExist(err) {
		t.Fatal("retry retained old disk entry")
	}
}

func TestImageMediaRejectsUnsafeCacheEntries(t *testing.T) {
	for _, test := range []struct {
		name, policy string
		body         []byte
		valid        bool
	}{
		{"not-image", "public, max-age=600", []byte("<html>not an image</html>"), false},
		{"private-image", "private, max-age=600", testMediaPNG(), true},
		{"no-store-image", "no-store", testMediaPNG(), true},
		{"oversize-canvas", "public, max-age=600", []byte("GIF89a\xff\xff\xff\xff\x00\x00\x00"), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", test.policy)
				w.Write(test.body)
			}))
			defer server.Close()
			result := fetchImageMedia(context.Background(), server.Client(), server.URL, false, root)
			if test.valid != (result.err == nil) {
				t.Fatal("wrong decode outcome", result.err)
			}
			if _, err := os.Stat(filepath.Join(root, "nightcord-desktop", "images", imageCacheName(server.URL))); !os.IsNotExist(err) {
				t.Fatal("unvalidated or private response written", err)
			}
		})
	}
}

func TestAnimatedOriginalKeepsFullDimensions(t *testing.T) {
	imageTestCache(t)
	g := &gif.GIF{Config: image.Config{Width: 3200, Height: 1}, LoopCount: 0}
	for _, col := range []color.Color{color.Black, color.White} {
		g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 3200, 1), color.Palette{col}))
		g.Delay = append(g.Delay, 10)
	}
	var data bytes.Buffer
	if err := gif.EncodeAll(&data, g); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data.Bytes()) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearImageMedia()
	a.openImage(server.URL, false)
	tt := ui.NewTester(a.view, 760, 540)
	waitForImage(t, tt, "查看中的图片")
	if w, _ := ui.ImageSize(a.imageMedia[imageMediaKey{server.URL, false}].poster); w != 2048 {
		t.Fatal("unbounded preview", w)
	}
	if !a.imageView.more {
		click(t, tt, "图片选项")
	}
	click(t, tt, "图片原尺寸")
	awaitPrivateUI(t, tt, func() bool {
		entry := a.imageMedia[imageMediaKey{server.URL, true}]
		if entry == nil || entry.poster == nil {
			return false
		}
		w, _ := ui.ImageSize(entry.poster)
		return w == 3200
	})
}

package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func animatedFixture(t *testing.T, format string) []byte {
	t.Helper()
	if format == "webp" {
		return webpTestBytes(t, webpTestAnimation)
	}
	colors := []color.RGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}}
	var b bytes.Buffer
	if format == "gif" {
		g := &gif.GIF{Config: image.Config{Width: 24, Height: 16}, LoopCount: 0}
		for _, c := range colors {
			g.Image = append(g.Image, image.NewPaletted(image.Rect(0, 0, 24, 16), color.Palette{c}))
			g.Delay = append(g.Delay, 10)
		}
		if err := gif.EncodeAll(&b, g); err != nil {
			t.Fatal(err)
		}
		return b.Bytes()
	}
	b.WriteString("\x89PNG\r\n\x1a\n")
	chunk := func(kind string, data []byte) {
		binary.Write(&b, binary.BigEndian, uint32(len(data)))
		b.WriteString(kind)
		b.Write(data)
		binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
	}
	sequence := uint32(0)
	for i, c := range colors {
		var p bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 24, 16))
		for j := 0; j < len(img.Pix); j += 4 {
			copy(img.Pix[j:j+4], []byte{c.R, c.G, c.B, c.A})
		}
		png.Encode(&p, img)
		data := p.Bytes()[8:]
		var idat []byte
		for len(data) >= 12 {
			n := int(binary.BigEndian.Uint32(data))
			kind := string(data[4:8])
			if kind == "IHDR" && i == 0 {
				chunk(kind, data[8:8+n])
				chunk("acTL", []byte{0, 0, 0, 3, 0, 0, 0, 0})
			}
			if kind == "IDAT" {
				idat = append(idat, data[8:8+n]...)
			}
			data = data[12+n:]
		}
		control := make([]byte, 26)
		binary.BigEndian.PutUint32(control, sequence)
		sequence++
		binary.BigEndian.PutUint32(control[4:], 24)
		binary.BigEndian.PutUint32(control[8:], 16)
		binary.BigEndian.PutUint16(control[20:], 1)
		binary.BigEndian.PutUint16(control[22:], 10)
		chunk("fcTL", control)
		if i == 0 {
			chunk("IDAT", idat)
		} else {
			f := make([]byte, 4)
			binary.BigEndian.PutUint32(f, sequence)
			sequence++
			chunk("fdAT", append(f, idat...))
		}
	}
	chunk("IEND", nil)
	return b.Bytes()
}

func TestAnimatedViewerPlayback(t *testing.T) {
	imageTestCache(t) // Loopback ports can be reused; never read a previous fixture from the persistent app cache.
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := animatedFixture(t, format)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
			defer server.Close()
			defer netimage.Forget(server.URL)
			for _, width := range []int{760, 1200} {
				a := newDesktop()
				a.openImage(server.URL, false)
				defer a.clearImageAnimation()
				tt := ui.NewTester(a.view, width, 540)
				waitForImage(t, tt, "查看中的图片")
				tt.Advance(500 * time.Millisecond) // Let the viewer entrance finish before comparing decoded frames.
				click(t, tt, "图片选项")
				click(t, tt, "播放动图")
				awaitPrivateUI(t, tt, func() bool { return a.imageView.animation != nil && a.imageView.animation.player != nil })
				p := a.imageView.animation.player
				pixel := func() color.RGBA {
					r, _ := tt.Find("查看中的图片")
					return tt.Image().RGBAAt(int(r.X+r.W/2), int(r.Y+r.H/2))
				}
				deadline := time.Now().Add(5 * time.Second)
				for pixel().R == 255 {
					if time.Now().After(deadline) {
						t.Fatal("animation stayed on first frame")
					}
					time.Sleep(time.Millisecond)
					tt.Advance(100 * time.Millisecond)
				}
				click(t, tt, "暂停动图")
				before := pixel()
				tt.Advance(time.Second)
				if p.Playing() || pixel() != before {
					t.Fatal("pause moved")
				}
				if !a.imageView.more {
					click(t, tt, "图片选项")
				}
				click(t, tt, "图片原尺寸")
				tt.Key(0, ui.KeyR)
				if w, h := p.Size(); w != 24 || h != 16 || a.imageView.turns != 1 {
					t.Fatal("animation geometry")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("%s-paused-%d", format, width))
				click(t, tt, "循环播放")
				if p.Loop() {
					t.Fatal("loop toggle")
				}
				click(t, tt, "重播动图")
				if !p.Playing() {
					t.Fatal("replay")
				}
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				tt.Advance(time.Second)
				if pixel().R != 255 || !tt.HasText("已按系统设置减少动画") {
					t.Fatal("reduced motion did not freeze first frame", pixel())
				}
				if format == "webp" {
					click(t, tt, "停止动图")
					tt.Frame()
					if a.imageView.animation != nil || !tt.HasText("查看中的图片") || a.imageView.poster == nil {
						t.Fatal("stopped WebP lost first frame")
					}
				}
				tt.Key(0, ui.KeyEscape)
				if !a.imageOpen || a.imageView.more {
					t.Fatal("Escape did not close options first")
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.imageOpen || a.imageView.animation != nil || p.Playing() {
					t.Fatal("close leaked player")
				}
			}
		})
	}
}

func TestAnimationBoundsAndInvalidData(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		b := animatedFixture(t, format)
		if got, err := animationFormat(b); err != nil || got != format {
			t.Fatal(got, err)
		}
		for _, n := range []int{0, 12, len(b) / 2, len(b) - 4} {
			if _, err := animationFormat(b[:n]); err == nil {
				t.Fatal("truncated animation", format, n)
			}
		}
	}
	huge := animatedFixture(t, "gif")
	binary.LittleEndian.PutUint16(huge[6:], 65535)
	binary.LittleEndian.PutUint16(huge[8:], 65535)
	if _, err := animationFormat(huge); err == nil {
		t.Fatal("unbounded canvas")
	}
	if _, err := animationFormat(make([]byte, animationBytes+1)); err == nil {
		t.Fatal("unbounded bytes")
	}
	many := &gif.GIF{Config: image.Config{Width: 24, Height: 16}}
	for i := 0; i < 301; i++ {
		many.Image = append(many.Image, image.NewPaletted(image.Rect(0, 0, 24, 16), color.Palette{color.Black}))
		many.Delay = append(many.Delay, 10)
	}
	var encoded bytes.Buffer
	if err := gif.EncodeAll(&encoded, many); err != nil {
		t.Fatal(err)
	}
	if _, err := animationFormat(encoded.Bytes()); err == nil {
		t.Fatal("unbounded frame count")
	}
	corrupt := animatedFixture(t, "apng")
	corrupt[20] ^= 1
	if _, err := animationFormat(corrupt); err == nil {
		t.Fatal("bad CRC")
	}
}

func TestAnimationCancellationAndRetry(t *testing.T) {
	arrived, cancelled := make(chan struct{}, 1), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
		cancelled <- struct{}{}
	}))
	defer server.Close()
	a := newDesktop()
	a.imageURL = server.URL
	a.startImageAnimation()
	select {
	case <-arrived:
	case <-time.After(3 * time.Second):
		t.Fatal("no request")
	}
	a.clearImageAnimation()
	select {
	case <-cancelled:
	case <-time.After(3 * time.Second):
		t.Fatal("request not cancelled")
	}
	if a.imageView.animation != nil {
		t.Fatal("task retained")
	}
	data := animatedFixture(t, "gif")
	server2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/fail" {
			w.WriteHeader(503)
			return
		}
		w.Write(data)
	}))
	defer server2.Close()
	if _, err := loadImageAnimation(context.Background(), server2.Client(), server2.URL+"/fail"); err == nil {
		t.Fatal("HTTP failure ignored")
	}
	p, err := loadImageAnimation(context.Background(), server2.Client(), server2.URL)
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
}

func TestAnimationRetryAndLateResult(t *testing.T) {
	imageTestCache(t) // A reused loopback port must not supply a previously cached successful GIF.
	var fail atomic.Bool
	fail.Store(true)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(503)
			return
		}
		w.Write(data)
	}))
	defer server.Close()
	defer netimage.Forget(server.URL)
	a := newDesktop()
	defer a.clearImageAnimation()
	a.openImage(server.URL, false)
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "图片选项")
	click(t, tt, "播放动图")
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("重试动图") })
	fail.Store(false)
	click(t, tt, "重试动图")
	awaitPrivateUI(t, tt, func() bool { return a.imageView.animation.player != nil })
	p := a.imageView.animation.player
	a.closePrivateImage("")
	if p.Playing() || a.imageView.animation != nil {
		t.Fatal("scope close retained animation")
	}
	// Completion has reached the queue but has not yet been consumed by a view.
	a.imageURL = server.URL
	a.startImageAnimation()
	old := a.imageView.animation
	deadline := time.Now().Add(3 * time.Second)
	for len(old.pending) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no queued result")
		}
		time.Sleep(time.Millisecond)
	}
	a.openImage(server.URL+"/new", false)
	tt.Frame()
	if a.imageView.animation != nil {
		t.Fatal("late result attached to new image")
	}
}

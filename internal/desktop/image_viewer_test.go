package desktop

import (
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func waitForImage(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !tt.HasText(label) {
		if time.Now().After(deadline) {
			t.Fatal("image did not reach state", label)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}

func TestImageViewerRetryZoomAndNaturalSize(t *testing.T) {
	imageTestCache(t) // A reused loopback URL must not bypass the fixture's initial 503.
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "temporarily unavailable", 503)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Write(testMediaPNG())
	}))
	defer server.Close()
	for _, width := range []int{760, 1200} {
		a := newDesktop()
		defer a.clearImageMedia()
		url := fmt.Sprintf("%s/image-%d.png", server.URL, width)
		defer netimage.Forget(url)
		a.openImage(url, false)
		height := 780
		if width == 760 {
			height = 540
		}
		tt := ui.NewTester(a.view, width, height)
		if fail.Load() {
			waitForImage(t, tt, "重试加载图片")
			fail.Store(false)
			click(t, tt, "重试加载图片")
		}
		waitForImage(t, tt, "查看中的图片")
		click(t, tt, "放大图片")
		if a.imageView.zoom != 1.2 {
			t.Fatal("zoom button")
		}
		tt.Key(0, ui.KeyEqual)
		if math.Abs(float64(a.imageView.zoom)-1.4) > .0001 {
			t.Fatal("zoom shortcut")
		}
		viewport, _ := tt.Find("图片查看区域")
		x, y := viewport.X+viewport.W/2, viewport.Y+viewport.H/2
		tt.Wheel(x, y, 0, -120)
		if a.imageView.zoom <= 1.4 {
			t.Fatal("wheel did not zoom")
		}
		before := a.imageView.zoom
		tt.Pinch(x, y, 1.1)
		if a.imageView.zoom <= before {
			t.Fatal("touchpad pinch did not zoom")
		}
		a.setImageZoom(5)
		tt.Frame()
		tt.Key(0, ui.KeyRight)
		tt.Advance(250 * time.Millisecond)
		if a.imageView.pan.X >= 0 {
			t.Fatal("keyboard pan")
		}
		prior := a.imageView.pan.X
		tt.Press(x, y)
		tt.Move(x+40, y)
		tt.Release(x+40, y)
		tt.Advance(250 * time.Millisecond)
		if a.imageView.pan.X <= prior {
			t.Fatal("image drag did not pan")
		}
		capturePrivateRound(t, tt, fmt.Sprintf("image-zoom-%d", width))
		tt.Key(0, ui.Key0)
		tt.Advance(250 * time.Millisecond)
		if a.imageView.zoom != 1 || a.imageView.pan != (ui.Point{}) {
			t.Fatal("fit did not reset position")
		}
		capturePrivateRound(t, tt, fmt.Sprintf("image-fit-%d", width))
		click(t, tt, "旋转图片")
		tt.Frame()
		if a.imageView.turns != 1 {
			t.Fatal("rotation button")
		}
		box, _ := tt.Find("图片平移区域")
		if box.W != 120 || box.H != 240 {
			t.Fatal("rotated image bounds", box)
		}
		capturePrivateRound(t, tt, fmt.Sprintf("image-rotate-%d", width))
		tt.Key(ui.Shift, ui.KeyR)
		if a.imageView.turns != 0 {
			t.Fatal("counterclockwise shortcut")
		}
		tt.Key(0, ui.KeyR)
		tt.Key(0, ui.Key0)
		if a.imageView.turns != 0 {
			t.Fatal("reset retained rotation")
		}
		tt.Key(0, ui.KeyEscape)
		tt.Advance(250 * time.Millisecond)
		if a.imageOpen {
			t.Fatal("viewer Escape")
		}
		// Actual decoded dimensions correct dishonest/stale descriptor sizes.
		body := "<$SEKAI:Image:" + url + ":w=9,h=9000>"
		// Use the parsed block directly to isolate descriptor layout from syntax.
		p := sekaiPart{kind: "image", text: url, raw: body, desc: map[string]string{"w": "9", "h": "9000"}}
		thumb := ui.NewTester(func(c *ui.Context) { a.messageBlock(c, p, "natural") }, 500, 500)
		deadline := time.Now().Add(5 * time.Second)
		for {
			r, ok := thumb.Find("预览图片")
			if ok && r.W == 200 && r.H == 100 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("natural size not applied", r)
			}
			time.Sleep(10 * time.Millisecond)
			thumb.Frame()
		}
	}
}

func TestPrivateImageScope(t *testing.T) {
	for _, source := range []string{"dm", "room-chat"} {
		a := privateFixture(source)
		defer a.closeAccountFeatures()
		url := privateStickerURL("knd/你好")
		a.openImage(url, true)
		if !a.validPrivateImage() {
			t.Fatal("valid private image rejected")
		}
		a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
		tt := ui.NewTester(a.view, 760, 540)
		if a.imageOpen || a.imageURL != "" || tt.HasText("图片查看区域") {
			t.Fatal("viewer crossed accounts")
		}
	}
	a := privateFixture("dm")
	defer a.closeAccountFeatures()
	a.openImage(privateStickerURL("knd/你好"), true)
	a.dm.conversations[0].Hidden = true
	ui.NewTester(a.view, 760, 540)
	if a.imageOpen || a.imageURL != "" {
		t.Fatal("hidden conversation image retained")
	}
}

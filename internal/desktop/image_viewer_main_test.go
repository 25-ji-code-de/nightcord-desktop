package desktop

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"image"
	"image/color"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func viewerFixturePNG(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 960, 640))
	for y := 0; y < 640; y++ {
		for x := 0; x < 960; x++ {
			c := color.NRGBA{uint8(48 + x/8), uint8(32 + y/7), uint8(95 + (x+y)/20), 255}
			if x > 80 && x < 880 && y > 100 && y < 540 {
				if (x/80+y/80)%2 == 0 {
					c = color.NRGBA{160, 139, 207, 255}
				} else {
					c = color.NRGBA{88, 80, 130, 255}
				}
			}
			im.SetNRGBA(x, y, c)
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, im); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
func viewerFixtureServer(t *testing.T) (*httptest.Server, []byte) {
	t.Helper()
	data := viewerFixturePNG(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("image received account credentials")
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	return server, data
}
func TestImageViewerMainLayoutAndCapture(t *testing.T) {
	server, data := viewerFixtureServer(t)
	if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "viewer-fixture.png"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, width := range []int{320, 360, 600, 601, 760, 1200} {
		for _, state := range []string{"fit", "zoom", "rotated", "idle"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := navigationFixture()
				a.openImage(server.URL+"/fixture.png", false)
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				waitForImage(t, tt, "查看中的图片")
				tt.Move(float32(width-1), 0)
				if state == "zoom" {
					a.setImageZoom(1.8)
				}
				if state == "rotated" {
					a.rotateImage(1)
				}
				tt.Frame()
				picture, _ := tt.Find("查看中的图片")
				fit := math.Min(1, math.Min(float64(width)*.9/960, 640*.9/640))
				if width <= 600 {
					fit = math.Min(float64(width)*.95/960, .85)
				}
				expectedW, expectedH := float32(960*fit), float32(640*fit)
				if state == "zoom" {
					expectedW *= 1.8
					expectedH *= 1.8
				}
				if state == "rotated" {
					expectedW, expectedH = expectedH, expectedW
				}
				expectedW = min(float32(width), expectedW)
				expectedH = min(float32(640), expectedH)
				if math.Abs(float64(picture.W-expectedW)) > 1 || math.Abs(float64(picture.H-expectedH)) > 1 {
					t.Fatal("image does not use main unrotated fit", picture, expectedW, expectedH)
				}
				for _, label := range []string{"关闭图片", "图片选项", "缩小图片", "放大图片", "旋转图片", "重置图片", "下载原图", "关闭预览"} {
					r, ok := tt.Find(label)
					if !ok || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 640 {
						t.Fatal("viewer control outside window", label, r)
					}
				}
				bar, _ := tt.Find("图片工具栏")
				expectedHeight, expectedBottom := float32(64), float32(30)
				if width <= 600 {
					expectedHeight, expectedBottom = 60, 20
				}
				if width < 352 {
					expectedHeight = 108
				}
				if bar.H != expectedHeight || 640-bar.Y-bar.H != expectedBottom {
					t.Fatal("toolbar metrics", bar)
				}
				if state == "idle" {
					tt.Advance(3100 * time.Millisecond)
					tt.Advance(350 * time.Millisecond)
					if !a.imageView.hidden {
						t.Fatal("pointer idle did not hide toolbar")
					}
				}
				if width == 320 || width == 360 || width == 760 || width == 1200 {
					capturePrivateRound(t, tt, fmt.Sprintf("viewer-%s-%d", state, width))
				}
			})
		}
	}
}
func TestImageViewerMainKeyboardPointerAndIdle(t *testing.T) {
	server, _ := viewerFixtureServer(t)
	a := navigationFixture()
	a.openImage(server.URL+"/keyboard.png", false)
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	tt.Move(759, 0)
	tt.Advance(3100 * time.Millisecond)
	tt.Advance(350 * time.Millisecond)
	if !a.imageView.hidden {
		t.Fatal("initial focus prevented idle")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if a.imageView.hidden {
		t.Fatal("keyboard did not reveal controls")
	}
	tt.Advance(4 * time.Second)
	if a.imageView.hidden {
		t.Fatal("keyboard focused button disappeared")
	}
	tt.Move(10, 300)
	tt.Advance(3100 * time.Millisecond)
	tt.Advance(350 * time.Millisecond)
	if !a.imageView.hidden {
		t.Fatal("pointer did not release keyboard pin")
	}
	tt.Move(11, 300)
	tt.Frame()
	if a.imageView.hidden {
		t.Fatal("pointer did not reveal")
	}
	tt.ClickAt(380, 320)
	tt.Advance(80 * time.Millisecond)
	tt.ClickAt(380, 320)
	tt.Frame()
	if a.imageView.zoom != 2.5 {
		t.Fatal("double click did not zoom", a.imageView.zoom)
	}
	tt.Advance(time.Second)
	tt.ClickAt(380, 320)
	tt.Advance(80 * time.Millisecond)
	tt.ClickAt(380, 320)
	tt.Frame()
	if a.imageView.zoom != 1 {
		t.Fatal("double click did not reset", a.imageView.zoom)
	}
	tt.Wheel(500, 320, 0, -120)
	want := float32(math.Exp(.12))
	if math.Abs(float64(a.imageView.zoom-want)) > .0001 || math.Abs(float64(a.imageView.pan.X-(120-120*want))) > .01 {
		t.Fatal("wheel anchor differs", a.imageView.zoom, a.imageView.pan)
	}
	a.setImageZoom(2)
	a.imageView.pan = ui.Point{X: 73, Y: -91}
	tt.Frame()
	tt.Key(0, ui.KeyR)
	if a.imageView.turns != 1 || a.imageView.pan != (ui.Point{X: 73, Y: -91}) {
		t.Fatal("rotation lost pan")
	}
	tt.Key(ui.Shift, ui.KeyR)
	if a.imageView.turns != 0 {
		t.Fatal("reverse rotation")
	}
	tt.ClickAt(10, 300)
	tt.Key(0, ui.KeySpace)
	if a.imageView.zoom != 1 || a.imageView.pan != (ui.Point{}) {
		t.Fatal("Space on canvas did not reset")
	}
	r, _ := tt.Find("放大图片")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Advance(350 * time.Millisecond)
	click(t, tt, "放大图片")
	if math.Abs(float64(a.imageView.zoom)-1.2) > .0001 {
		t.Fatal("visible zoom button did not activate", a.imageView.zoom, a.imageView.hidden)
	}
	for i := 0; i < 12; i++ {
		node, _ := tt.AccessByRole(ui.RoleButton, "放大图片")
		if node.Focused {
			break
		}
		tt.Key(0, ui.KeyTab)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if math.Abs(float64(a.imageView.zoom)-1.4) > .0001 {
		t.Fatal("Space on button incorrectly reset image", a.imageView.zoom)
	}
	a.setImageZoom(100)
	if a.imageView.zoom != 8 {
		t.Fatal("max zoom")
	}
	a.setImageZoom(-10)
	if a.imageView.zoom != .1 {
		t.Fatal("min zoom")
	}
	click(t, tt, "图片选项")
	click(t, tt, "图片原尺寸")
	tt.Key(0, ui.KeyEscape)
	if !a.imageOpen || a.imageView.more {
		t.Fatal("nested escape")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.imageOpen {
		t.Fatal("close focus", a.imageOpen)
	}
}
func TestImageViewerScopedSave(t *testing.T) {
	server, data := viewerFixtureServer(t)
	for _, source := range []string{"public", "dm", "room-chat"} {
		t.Run(source, func(t *testing.T) {
			a := navigationFixture()
			if source != "public" {
				a = privateFixture(source)
				defer a.closeAccountFeatures()
			}
			defer a.clearFileDownloads()
			target := filepath.Join(t.TempDir(), "saved.png")
			a.fileSaves.picker = func(name string) (string, error) {
				if name != "save.png" {
					t.Error("wrong suggested name", name)
				}
				return target, nil
			}
			a.openImage(server.URL+"/save.png", source != "public")
			tt := ui.NewTester(a.view, 760, 640)
			waitForImage(t, tt, "查看中的图片")
			tt.Key(0, ui.KeyD)
			awaitPrivateUI(t, tt, func() bool {
				for _, d := range a.fileSaves.items {
					return d.saved
				}
				return false
			})
			got, err := os.ReadFile(target)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("image save failed", err)
			}
		})
	}
	for _, change := range []string{"account", "hidden", "selected", "server"} {
		t.Run("late-"+change, func(t *testing.T) {
			a := privateFixture("dm")
			defer a.closeAccountFeatures()
			defer a.clearFileDownloads()
			a.openImage(server.URL+"/late.png", true)
			target := filepath.Join(t.TempDir(), "saved.png")
			release := make(chan struct{})
			defer close(release)
			started := make(chan struct{})
			a.fileSaves.picker = func(string) (string, error) { close(started); <-release; return target, nil }
			tt := ui.NewTester(a.view, 760, 640)
			waitForImage(t, tt, "查看中的图片")
			tt.Key(0, ui.KeyD)
			select {
			case <-started:
			case <-time.After(time.Second):
				t.Fatal("save dialog not opened")
			}
			switch change {
			case "account":
				a.pass = dmTestSession("http://127.0.0.1:1", "sekai:new")
			case "hidden":
				a.dm.conversations[0].Hidden = true
			case "selected":
				a.dm.selected = "other"
			case "server":
				a.serverURL = "http://127.0.0.1:2"
			}
			tt.Frame()
			release <- struct{}{}
			awaitPrivateUI(t, tt, func() bool { return len(a.fileSaves.items) == 0 })
			if _, err := os.Stat(target); !os.IsNotExist(err) {
				t.Fatal("late private picker wrote file")
			}
		})
	}
}

func TestImageViewerMotionAndBackgroundDrag(t *testing.T) {
	server, _ := viewerFixtureServer(t)
	a := navigationFixture()
	a.openImage(server.URL+"/motion.png", false)
	tt := ui.NewTester(a.view, 1200, 640)
	waitForImage(t, tt, "查看中的图片")
	initial, _ := tt.Find("查看中的图片")
	tt.Advance(100 * time.Millisecond)
	entering, _ := tt.Find("查看中的图片")
	tt.Advance(400 * time.Millisecond)
	settled, _ := tt.Find("查看中的图片")
	if !(initial.W < entering.W && entering.W < settled.W) {
		t.Fatal("image entrance did not interpolate", initial, entering, settled)
	}
	a.setImageZoom(1.1)
	tt.Frame()
	before, _ := tt.Find("查看中的图片")
	tt.Advance(50 * time.Millisecond)
	during, _ := tt.Find("查看中的图片")
	tt.Advance(200 * time.Millisecond)
	after, _ := tt.Find("查看中的图片")
	if !(before.W < during.W && during.W < after.W) {
		t.Fatal("zoom transition missing", before, during, after)
	}
	a.rotateImage(1)
	tt.Frame()
	tt.Advance(40 * time.Millisecond)
	turning, _ := tt.Find("查看中的图片")
	tt.Advance(220 * time.Millisecond)
	turned, _ := tt.Find("查看中的图片")
	if turning == turned {
		t.Fatal("rotation snapped")
	}
	// Main allows a drag starting on empty canvas, not only the image itself.
	a.resetImageView()
	a.setImageZoom(1.1)
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Press(10, 220)
	tt.Move(70, 250)
	tt.Release(70, 250)
	tt.Frame()
	if a.imageView.pan != (ui.Point{X: 60, Y: 30}) {
		t.Fatal("empty canvas drag", a.imageView.pan)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.resetImageView()
	tt.Frame()
	instant, _ := tt.Find("查看中的图片")
	if instant.W != settled.W || instant.H != settled.H {
		t.Fatal("reduced motion did not finish transform", instant, settled)
	}
	a.setImageZoom(1.1)
	tt.Frame()
	instant, _ = tt.Find("查看中的图片")
	if math.Abs(float64(instant.W-settled.W*1.1)) > 1 {
		t.Fatal("reduced motion zoom lagged", instant)
	}
}
func TestImageViewerShortOptionsAndFocusReturn(t *testing.T) {
	server, _ := viewerFixtureServer(t)
	for _, width := range []int{320, 760} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.browser = &recordingBrowser{}
			var trigger ui.Handle
			tt := ui.NewTesterWith(func(c *ui.Context) {
				ui.Button(c, "打开夹具图片").Bind(&trigger).OnClick(func() { a.openImage(server.URL+"/short.png", false, trigger) })
				a.imageDialog(c)
			}, width, 220, ui.TesterOptions{})
			tt.Key(0, ui.KeyTab)
			click(t, tt, "打开夹具图片")
			waitForImage(t, tt, "查看中的图片")
			tt.Advance(500 * time.Millisecond)
			click(t, tt, "图片选项")
			reached := false
			for i := 0; i < 20; i++ {
				n, ok := tt.AccessByRole(ui.RoleButton, "播放动图")
				if ok && n.Focused {
					reached = true
					break
				}
				tt.Key(0, ui.KeyTab)
			}
			if !reached {
				t.Fatal("short options cannot reach playback with Tab")
			}
			r, ok := tt.Find("播放动图")
			if !ok || r.Y < 0 || r.Y+r.H > 220 {
				t.Fatal("focused option outside short viewport", r)
			}
			tt.Key(0, ui.KeyEscape)
			if a.imageView.more || !a.imageOpen {
				t.Fatal("options escape")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.imageOpen || !tt.Focused("打开夹具图片") {
				t.Fatal("trigger focus not restored")
			}
		})
	}
}
func TestImageViewerAnimationCompletesWithOptionsHidden(t *testing.T) {
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data) }))
	defer server.Close()
	a := newDesktop()
	a.openImage(server.URL+"/animated.gif", false)
	defer a.clearImageAnimation()
	tt := ui.NewTester(a.view, 760, 640)
	waitForImage(t, tt, "查看中的图片")
	a.startImageAnimation()
	a.imageView.more = false
	awaitPrivateUI(t, tt, func() bool { return a.imageView.animation != nil && a.imageView.animation.player != nil })
	if a.imageView.more || !tt.HasText("查看中的图片") {
		t.Fatal("hidden options lost animation result")
	}
}

func TestImageViewerLoadingAndReducedMotion(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(testMediaPNG())
	}))
	defer server.Close()
	defer close(release)
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := navigationFixture()
			a.openImage(server.URL+"/fixture.png", false)
			tt := ui.NewTester(a.view, width, 640)
			r, ok := tt.Find("正在加载图片…")
			if !ok || r.W != 58 || r.H != 58 || r.X != float32(width)/2-29 || r.Y != 291 {
				t.Fatal("main loading indicator geometry", r)
			}
			tt.Advance(100 * time.Millisecond)
			moving := tt.Image()
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			still := tt.Image()
			if bytes.Equal(moving.Pix, still.Pix) {
				t.Fatal("loading indicator did not rotate")
			}
			tt.Move(float32(width-1), 0)
			capturePrivateRound(t, tt, fmt.Sprintf("viewer-loading-%d", width))
			tt.Advance(100 * time.Millisecond)
			if r, _ := tt.Find("正在加载图片…"); r.W != 58 {
				t.Fatal("loading moved under reduced motion")
			}
			a.imageOpen = false
			tt.Frame()
		})
	}
}
func TestImageViewerFocusDoesNotCrossRooms(t *testing.T) {
	server, _ := viewerFixtureServer(t)
	a := newDesktop()
	var trigger, other ui.Handle
	show := true
	tt := ui.NewTester(func(c *ui.Context) {
		if show {
			ui.Button(c.Key("trigger"), "图片触发").Bind(&trigger).OnClick(func() { a.openImage(server.URL+"/focus.png", false, trigger) })
		}
		ui.Button(c.Key("other"), "其它房间").Bind(&other)
		a.imageDialog(c)
	}, 760, 640)
	click(t, tt, "图片触发")
	waitForImage(t, tt, "查看中的图片")
	a.roomName = "另一个房间"
	show = false
	a.imageOpen = false
	other.Focus()
	tt.Frame()
	tt.Frame()
	show = true
	tt.Frame()
	if tt.Focused("图片触发") {
		t.Fatal("old room opener stole focus")
	}
}

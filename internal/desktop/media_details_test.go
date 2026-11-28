package desktop

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func TestViewerOriginalPixels(t *testing.T) {
	imageTestCache(t) // Loopback ports can be reused; never read a previous fixture from the persistent app cache.
	bitmap := image.NewNRGBA(image.Rect(0, 0, 3200, 100))
	for x := 0; x < 3200; x++ {
		for y := 0; y < 100; y++ {
			bitmap.SetNRGBA(x, y, color.NRGBA{uint8(x % 256), uint8(y * 2), 170, 255})
		}
	}
	var body bytes.Buffer
	png.Encode(&body, bitmap)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(body.Bytes())
	}))
	defer server.Close()
	defer netimage.Forget(server.URL)
	for _, width := range []int{760, 1200} {
		a := newDesktop()
		a.openImage(server.URL, false)
		tt := ui.NewTester(a.view, width, 540)
		waitForImage(t, tt, "查看中的图片")
		if !a.imageView.more {
			click(t, tt, "图片选项")
		}
		click(t, tt, "图片原尺寸")
		awaitPrivateUI(t, tt, func() bool {
			entry := a.imageMedia[imageMediaKey{server.URL, true}]
			if entry == nil {
				return false
			}
			src := entry.poster
			if src == nil {
				return false
			}
			w, h := ui.ImageSize(src)
			return w == 3200 && h == 100 && tt.HasText("查看中的图片")
		})
		if a.imageView.zoom != 1 || !a.imageView.original {
			t.Fatal("original mode")
		}
		capturePrivateRound(t, tt, fmt.Sprintf("image-original-%d", width))
		tt.Key(0, ui.KeyRight)
		if a.imageView.pan.X >= 0 {
			t.Fatal("original cannot pan at 100 percent")
		}
		tt.Key(0, ui.KeyR)
		r, _ := tt.Find("图片平移区域")
		if r.W != 100 || r.H <= 100 {
			t.Fatal("original rotation lost dimensions", r)
		}
		click(t, tt, "适应窗口")
		r, _ = tt.Find("图片平移区域")
		if a.imageView.original || r.H > float32(width)*.9+1 {
			t.Fatal("fit original")
		}
		tt.Key(0, ui.Key1)
		tt.Key(0, ui.Key0)
		if a.imageView.original || a.imageView.turns != 0 {
			t.Fatal("reset original")
		}
	}
}

func TestFileCardMetadataAndCopy(t *testing.T) {
	for _, size := range []string{"NaN", "+Inf", "-1", "garbage"} {
		if got := fileCardMeta(map[string]string{"size": size}, "test.zip"); got != "ZIP" {
			t.Fatal("invalid size rendered", got)
		}
	}
	if got := fileCardMeta(map[string]string{"size": "1024"}, "音轨.wav"); got != "1.0 MB" {
		t.Fatal(got)
	}
	for _, width := range []int{360, 760} {
		a := newDesktop()
		name := strings.Repeat("混音记录非常长的文件名", 6) + ".zip"
		p := sekaiPart{kind: "files", text: "https://example.com/test.zip", desc: map[string]string{"name": name, "size": "1024", "type": "application/zip", "desc": "保存本次作业的分轨和说明。"}}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Column(c).Fill().Padding(12).Children(func() { a.fileCard(c, p) })
		}, width, 260)
		card, _ := tt.Find("文件附件 " + name)
		tt.RightClickAt(card.X+8, card.Y+8)
		if err := tt.ChooseMenuItem("复制文件链接 " + name); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.Clipboard() != p.text || !tt.HasText("1.0 MB") {
			t.Fatal("file metadata or link", tt.Clipboard(), tt.Texts())
		}
		if r, ok := tt.Find("文件附件 " + name); !ok || r.X < 0 || r.X+r.W > float32(width) {
			t.Fatal("long filename overflow", r)
		}
		capturePrivateRound(t, tt, fmt.Sprintf("file-card-%d", width))
	}
}

func TestFileCardMainMessageLayoutAndLinks(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := newDesktop()
			a.messages = nil
			a.roomName = "nightcord-default"
			a.members = []member{memberFor(serverUser{ID: "guest:fixture", Name: "K"})}
			browser := &recordingBrowser{}
			a.browser = browser
			var saves atomic.Int32
			a.fileSaves.picker = func(string) (string, error) { saves.Add(1); return "", nil }
			name := strings.Repeat("混音记录非常长的文件名", 6) + ".zip"
			body := "<$SEKAI:Files:name=" + url.QueryEscape(name) + ";size=1024;type=application/zip:https://fixture.invalid/test.zip>"
			a.receive(serverEvent{User: serverUser{ID: "guest:fixture", Name: "K"}, Message: body, Timestamp: 1795003200000})
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("file-message-%dx%d", size[0], size[1]))
			for _, label := range []string{"打开文件 " + name, "下载 " + name} {
				click(t, tt, label)
			}
			awaitPrivateUI(t, tt, func() bool { return saves.Load() == 1 && len(a.fileSaves.items) == 0 })
			if len(browser.urls) != 1 || browser.urls[0] != "https://fixture.invalid/test.zip" {
				t.Fatal("file actions must open exactly once", browser.urls)
			}
		})
	}
}

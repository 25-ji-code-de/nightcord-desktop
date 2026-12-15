package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

const originalFixtureID = "550e8400-e29b-41d4-a716-446655440000"
const originalFixtureURL = mediaurl.DefaultBase + "/images/" + originalFixtureID

type originalFixtureTransport struct{ target *url.URL }

func (f originalFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "r2.nightcord.de5.net" {
		return nil, fmt.Errorf("unexpected fixture host: %s", r.URL.Host)
	}
	clone := r.Clone(r.Context())
	address := *r.URL
	address.Scheme, address.Host = f.target.Scheme, f.target.Host
	clone.URL, clone.Host = &address, f.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}
func originalFixture(t *testing.T, handler http.HandlerFunc) {
	t.Helper()
	imageTestCache(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("resource received account credentials")
		}
		w.Header().Set("Cache-Control", "no-store")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	old := mediaClient
	mediaClient = &http.Client{Transport: originalFixtureTransport{target}, Timeout: 5 * time.Second}
	netimage.SetClient(mediaClient)
	t.Cleanup(func() { mediaClient = old; netimage.SetClient(old) })
	for _, kind := range []string{"images", "stickers"} {
		for _, width := range []int{480, 960, 1600} {
			source := mediaurl.Preview(mediaurl.DefaultBase+"/"+kind+"/"+originalFixtureID, width)
			netimage.Forget(source)
			t.Cleanup(func() { netimage.Forget(source) })
		}
	}
}
func originalFixtureSVG(w http.ResponseWriter, width int) {
	w.Header().Set("Content-Type", "image/svg+xml")
	fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d"><rect width="100%%" height="100%%" fill="#a08bcf"/><path d="M0 0L%d %d" stroke="#585082" stroke-width="20"/></svg>`, width, width*5/8, width, width*5/8, width, width*5/8)
}
func imageCondition(t *testing.T, tt *ui.Tester, condition func() bool, description string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal(description)
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}
func TestImageOriginalPreviewRetainedUntilDecode(t *testing.T) {
	var release chan struct{} = make(chan struct{})
	var originalRequests atomic.Int32
	var mu sync.Mutex
	var queries []string
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		queries = append(queries, r.URL.RawQuery)
		mu.Unlock()
		if r.URL.Query().Get("download") == "1" {
			originalRequests.Add(1)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			originalFixtureSVG(w, 3200)
			return
		}
		switch r.URL.Query().Get("w") {
		case "960":
			originalFixtureSVG(w, 960)
		case "1600":
			originalFixtureSVG(w, 1600)
		default:
			t.Error("wrong preview query", r.URL.RawQuery)
		}
	})
	defer close(release)
	a := navigationFixture()
	defer a.clearImageMedia()
	p := sekaiPart{kind: "image", text: originalFixtureURL, desc: map[string]string{"alt": "照片"}}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.beginImageMediaFrame(c)
		a.imageMessage(c, originalFixtureURL, p)
		a.imageDialog(c)
	}, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "消息中的图片")
	click(t, tt, "预览图片")
	waitForImage(t, tt, "查看中的图片")
	if a.imageURL != mediaurl.Preview(originalFixtureURL, 1600) || a.imageView.width != 1600 || a.imageView.media.filename != "照片" {
		t.Fatal("viewer did not use 1600px preview", a.imageURL, a.imageView.width)
	}
	a.imageView.poster = decodeImageMedia(testMediaPNG(), false).poster
	a.setImageZoom(2)
	a.rotateImage(1)
	tt.Frame()
	click(t, tt, "查看原图")
	imageCondition(t, tt, func() bool { return originalRequests.Load() == 1 }, "original request did not start")
	if !tt.HasText("查看中的图片") || a.imageView.media.pendingURL == "" {
		t.Fatal("preview removed while original pending")
	}
	tt.Move(750, 0)
	tt.Advance(4 * time.Second)
	if a.imageView.hidden {
		t.Fatal("loading controls hidden")
	}
	release <- struct{}{}
	imageCondition(t, tt, func() bool { return a.imageView.media.loadedOriginal }, "original did not decode")
	if a.imageView.poster != nil || a.imageView.hidden || a.imageView.width != 3200 || a.imageView.zoom != 1 || a.imageView.turns != 0 || !strings.Contains(a.imageURL, "download=1") {
		t.Fatal("original swap did not reset view", a.imageView.width, a.imageURL)
	}
	node, ok := tt.AccessByRole(ui.RoleButton, "查看原图")
	if !ok || !node.Disabled {
		t.Fatal("loaded original action enabled")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(queries) != 3 || queries[0] != "preview=1&w=960" || queries[1] != "preview=1&w=1600" || queries[2] != "download=1" {
		t.Fatal("unexpected media requests", queries)
	}
}
func TestImageOriginalDecodeFailureRetryAndSwitch(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	var requests atomic.Int32
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			requests.Add(1)
			if fail.Load() {
				w.Header().Set("Content-Type", "image/heic")
				fmt.Fprint(w, "not-decodable HEIC fixture")
				return
			}
			originalFixtureSVG(w, 3200)
			return
		}
		originalFixtureSVG(w, 1600)
	})
	a := navigationFixture()
	defer a.clearImageMedia()
	a.openImage(originalFixtureURL, false)
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	click(t, tt, "查看原图")
	imageCondition(t, tt, func() bool { return a.imageView.media.failed }, "decode failure missing")
	if !tt.HasText("原图暂时无法显示，可重试或下载原图。") || a.imageView.width != 1600 || !tt.HasText("查看中的图片") {
		t.Fatal("failure lost usable preview")
	}
	tt.Move(750, 0)
	tt.Advance(4 * time.Second)
	if a.imageView.hidden {
		t.Fatal("error hidden")
	}
	fail.Store(false)
	click(t, tt, "查看原图")
	imageCondition(t, tt, func() bool { return a.imageView.media.loadedOriginal }, "retry did not decode")
	if requests.Load() != 2 {
		t.Fatal("failed original reused", requests.Load())
	}
	a.openImage(originalFixtureURL+"?other=1", false)
	tt.Frame()
	if a.imageView.media.loadedOriginal || a.imageView.media.failed || a.imageView.media.pendingURL != "" {
		t.Fatal("old original state crossed images")
	}
	waitForImage(t, tt, "查看中的图片")
}
func TestImageOriginalCancelOnSwitchAndClose(t *testing.T) {
	for _, action := range []string{"switch", "close"} {
		t.Run(action, func(t *testing.T) {
			started, canceled := make(chan struct{}), make(chan struct{})
			originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("download") == "1" {
					close(started)
					<-r.Context().Done()
					close(canceled)
					return
				}
				originalFixtureSVG(w, 1600)
			})
			a := navigationFixture()
			defer a.clearImageMedia()
			a.openImage(originalFixtureURL, false)
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			waitForImage(t, tt, "查看中的图片")
			click(t, tt, "查看原图")
			imageCondition(t, tt, func() bool {
				select {
				case <-started:
					return true
				default:
					return false
				}
			}, "request not started")
			if action == "switch" {
				a.openImage(originalFixtureURL+"?new=1", false)
			} else {
				tt.Key(0, ui.KeyEscape)
			}
			tt.Frame()
			imageCondition(t, tt, func() bool {
				select {
				case <-canceled:
					return true
				default:
					return false
				}
			}, "pending request not canceled")
			if a.imageView.media.pendingURL != "" || a.imageView.media.loadedOriginal {
				t.Fatal("canceled original retained")
			}
			if action == "switch" {
				waitForImage(t, tt, "查看中的图片")
				if !strings.Contains(a.imageURL, "new=1") {
					t.Fatal("late original replaced new preview")
				}
			}
		})
	}
}

func TestImageOriginalCustomStampKeyboardAndProtocol(t *testing.T) {
	for _, inline := range []bool{false, true} {
		for _, key := range []ui.Key{ui.KeyEnter, ui.KeySpace} {
			t.Run(fmt.Sprintf("inline=%t/key=%v", inline, key), func(t *testing.T) {
				var previews, viewers atomic.Int32
				originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Query().Get("w") {
					case "480":
						previews.Add(1)
						originalFixtureSVG(w, 480)
					case "1600":
						viewers.Add(1)
						originalFixtureSVG(w, 1600)
					default:
						t.Error("custom stamp unexpected source", r.URL)
					}
				})
				source := mediaurl.DefaultBase + "/stickers/" + originalFixtureID
				body := "<$SEKAI:Stamp:custom=true:" + originalFixtureID + ">"
				if inline {
					body = "前面 " + body + " 后面"
				}
				a := navigationFixture()
				defer a.clearImageMedia()
				tt := ui.NewTesterWith(func(c *ui.Context) {
					c.SetTheme(a.theme)
					a.beginImageMediaFrame(c)
					a.messageBody(c, body)
					a.imageDialog(c)
				}, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				imageCondition(t, tt, func() bool { return previews.Load() == 1 }, "custom stamp did not load 480px")
				tt.Frame()
				node, ok := tt.AccessByRole(ui.RoleButton, "预览自定义表情")
				if !ok {
					t.Fatal("custom stamp has no accessible action")
				}
				_ = node
				for i := 0; i < 6; i++ {
					node, _ = tt.AccessByRole(ui.RoleButton, "预览自定义表情")
					if node.Focused {
						break
					}
					tt.Key(0, ui.KeyTab)
				}
				tt.Key(0, key)
				tt.Frame()
				waitForImage(t, tt, "查看中的图片")
				if a.imageURL != mediaurl.Preview(source, 1600) || a.imageView.media.filename != "自定义表情" || viewers.Load() != 1 {
					t.Fatal("custom stamp viewer mismatch", a.imageURL, a.imageView.media.filename)
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				node, _ = tt.AccessByRole(ui.RoleButton, "预览自定义表情")
				if !node.Focused {
					t.Fatal("custom stamp focus not restored")
				}
				parsed := sekaiParts(body)
				for _, p := range parsed {
					if p.kind == "stamp" && (p.text != originalFixtureID || stampResource(p) != source) {
						t.Fatal("preview contaminated protocol", p)
					}
				}
			})
		}
	}
}

func TestImageOriginalPrivateCleanupAndExternalIdentity(t *testing.T) {
	for _, scope := range []string{"dm", "room-chat"} {
		t.Run(scope, func(t *testing.T) {
			originalFixture(t, func(w http.ResponseWriter, r *http.Request) { originalFixtureSVG(w, 1600) })
			a := privateFixture(scope)
			defer a.closeAccountFeatures()
			a.openImage(originalFixtureURL, true)
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			waitForImage(t, tt, "查看中的图片")
			click(t, tt, "查看原图")
			imageCondition(t, tt, func() bool { return a.imageView.media.loadedOriginal }, "private original missing")
			if len(a.imageMedia) < 2 {
				t.Fatal("preview/original not tracked independently")
			}
			a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
			tt.Frame()
			if a.imageOpen || a.imageURL != "" || len(a.imageMedia) != 0 {
				t.Fatal("private preview/original crossed identity")
			}
		})
	}
	server, _ := viewerFixtureServer(t)
	a := navigationFixture()
	defer a.clearImageMedia()
	source := server.URL + "/external.png?preview=1&w=777&token=keep"
	a.openImage(source, false)
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	if a.imageURL != source || a.viewerOriginalURL() != source || tt.HasText("查看原图") {
		t.Fatal("external image rewritten", a.imageURL)
	}
}

func TestImageOriginalLayoutAndCapture(t *testing.T) {
	for _, width := range []int{320, 375, 600, 800, 1200} {
		for _, state := range []string{"preview", "loading", "failure", "original"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Query().Get("download") == "1" {
						switch state {
						case "loading":
							<-r.Context().Done()
							return
						case "failure":
							w.Header().Set("Content-Type", "image/heic")
							fmt.Fprint(w, "undecodable HEIC")
							return
						}
						originalFixtureSVG(w, 3200)
						return
					}
					originalFixtureSVG(w, 1600)
				})
				a := navigationFixture()
				defer a.clearImageMedia()
				a.openImage(originalFixtureURL, false)
				a.imageView.media.filename = "测试图片.svg"
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				waitForImage(t, tt, "查看中的图片")
				if state != "preview" {
					click(t, tt, "查看原图")
				}
				switch state {
				case "failure":
					imageCondition(t, tt, func() bool { return a.imageView.media.failed }, "missing failure")
				case "original":
					imageCondition(t, tt, func() bool { return a.imageView.media.loadedOriginal }, "missing original")
				}
				tt.Move(float32(width-1), 0)
				tt.Frame()
				for _, name := range []string{"查看原图", "关闭图片", "缩小图片", "放大图片", "旋转图片", "重置图片", "下载原图", "关闭预览"} {
					bounds, ok := tt.Find(name)
					if !ok || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > float32(width)+1 || bounds.Y+bounds.H > 641 || width <= 600 && (bounds.W < 44 || bounds.H < 44) {
						t.Fatal("original viewer inaccessible bounds", name, bounds)
					}
				}
				bar, _ := tt.Find("图片工具栏")
				button, _ := tt.Find("查看原图")
				if width <= 800 && bar.Y+bar.H > button.Y {
					t.Fatal("toolbar overlaps original action", bar, button)
				}
				if state == "loading" || state == "failure" {
					tt.Advance(4 * time.Second)
					if a.imageView.hidden {
						t.Fatal("pending/error controls hidden")
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("original-%s-%d", state, width))
			})
		}
	}
}

package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type stickerFixtureTransport struct{ target *url.URL }

func (f stickerFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != "sticker.nightcord.de5.net" {
		return nil, fmt.Errorf("unexpected sticker host: %s", r.URL.Host)
	}
	clone := r.Clone(r.Context())
	address := *r.URL
	address.Scheme, address.Host = f.target.Scheme, f.target.Host
	clone.URL, clone.Host = &address, f.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func stickerFixture(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	root := imageTestCache(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("sticker request leaked credentials")
		}
		w.Header().Set("Cache-Control", "public, max-age=3600")
		handler(w, r)
	}))
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	old := mediaClient
	mediaClient = &http.Client{Transport: stickerFixtureTransport{target}, Timeout: 5 * time.Second}
	t.Cleanup(func() { mediaClient = old })
	return root
}

func awaitStickerFrameChange(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	first := imagePixel(t, tt, label)
	awaitPrivateUI(t, tt, func() bool {
		tt.Advance(100 * time.Millisecond)
		return imagePixel(t, tt, label) != first
	})
}

func TestStickerAutoplayDMFormatsAndViewer(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			data := animatedFixture(t, format)
			var requests atomic.Int32
			root := stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) })
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			a.dm.messages = []dmMessage{{Seq: 1, Kind: "sticker", Text: "fixture/animated", SenderID: "sekai:peer", Timestamp: 1795910400000}}
			width := map[string]int{"gif": 360, "apng": 760, "webp": 1200}[format]
			tt := ui.NewTester(a.view, width, 640)
			player := awaitAutoPlayer(t, tt, a)
			awaitStickerFrameChange(t, tt, "私信中的动态贴纸")
			iw, ih := player.Size()
			box, ok := tt.Find("贴纸 fixture/animated")
			if !ok || box.W != 120 || box.H != min(float32(180), 120*float32(ih)/float32(iw)) {
				t.Fatal("DM sticker differs from main's fixed width/height cap", box)
			}
			capturePrivateRound(t, tt, "dm-animated-"+format)
			if requests.Load() != 1 {
				t.Fatal("sticker decoded by downloading twice", requests.Load())
			}
			a.dm.ready = false // A reconnect keeps already visible conversation media.
			tt.Frame()
			if !player.Playing() || requests.Load() != 1 {
				t.Fatal("reconnect discarded already loaded sticker")
			}
			a.dm.ready = true
			for _, dir := range []string{"nightcord-desktop/images", "mygo-netimage"} {
				if _, err := os.Stat(filepath.Join(root, dir, imageCacheName(privateStickerURL("fixture/animated")))); !os.IsNotExist(err) {
					t.Fatal("private sticker written to public cache", err)
				}
			}
			click(t, tt, "贴纸 fixture/animated")
			waitForImage(t, tt, "查看中的图片")
			if player.Playing() || len(a.autoAnimations) != 0 || requests.Load() != 1 {
				t.Fatal("viewer failed to suspend/reuse sticker")
			}
			tt.Key(0, ui.KeyEscape)
			player = awaitAutoPlayer(t, tt, a)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			if player.Playing() || len(a.autoAnimations) != 0 {
				t.Fatal("reduced motion retained sticker")
			}
			tt.SetPreferences(ui.Preferences{})
			player = awaitAutoPlayer(t, tt, a)
			if requests.Load() != 2 {
				t.Fatal("closed viewer repeatedly evicted the sticker", requests.Load())
			}
			a.setWindowAway(true)
			if player.Playing() || len(a.autoAnimations) != 0 {
				t.Fatal("background retained sticker without another frame")
			}
			a.setWindowAway(false)
			player = awaitAutoPlayer(t, tt, a)
			cv := *a.dmSelected()
			cv.Hidden = true
			a.dmChanged(cv, cv.Revision+1, false)
			if player.Playing() || len(a.autoAnimations) != 0 || len(a.imageMedia) != 0 {
				t.Fatal("hidden conversation retained media")
			}
		})
	}
}

func TestStickerAutoplayPendingRequestCancelled(t *testing.T) {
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
		a.privateMessageBody(c, dmMessage{Kind: "sticker", Text: "fixture/held"}, false)
	}, 360, 400)
	tt.Frame()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("sticker request did not start")
	}
	a.closeDM() // Closing the account must cancel even without another UI frame.
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("sticker request outlived account")
	}
	if len(a.imageMedia) != 0 || len(a.autoAnimations) != 0 {
		t.Fatal("closed account retained pending media")
	}
}

func TestStickerAutoplayDMRetryAndScope(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	data := animatedFixture(t, "gif")
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			http.Error(w, "retry", 503)
			return
		}
		w.Write(data)
	})
	for _, change := range []string{"conversation", "account", "page", "off", "close"} {
		t.Run(change, func(t *testing.T) {
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(func(c *ui.Context) {
				a.beginImageMediaFrame(c)
				a.privateMessageBody(c, dmMessage{Kind: "sticker", Text: "fixture/animated"}, false)
			}, 360, 400)
			if fail.Load() {
				waitForImage(t, tt, "重试加载贴纸图片")
				fail.Store(false)
				click(t, tt, "重试加载贴纸图片")
			}
			player := awaitAutoPlayer(t, tt, a)
			switch change {
			case "conversation":
				a.dm.selected = a.dm.conversations[1].ID
			case "account":
				a.pass = nil
			case "page":
				a.panel = "chat"
			case "off":
				a.dm.mode = "off"
			case "close":
				a.closeDM()
			}
			tt.Frame()
			if player.Playing() {
				t.Fatal("old sticker survived scope change")
			}
		})
	}
}

func TestStickerAutoplayLibraryBlock(t *testing.T) {
	data := animatedFixture(t, "apng")
	var requests atomic.Int32
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) })
	for _, managed := range []bool{false, true} {
		t.Run(fmt.Sprint(managed), func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			if !managed {
				a.panel = "chat"
			}
			body := "[fixture_animated]"
			tt := ui.NewTester(func(c *ui.Context) {
				a.beginImageMediaFrame(c)
				ui.Column(c).Fill().Children(func() {
					if managed {
						a.managedMessageBody(c, dmMessage{Seq: 1, Text: body})
					} else {
						a.messageBody(c, body)
					}
				})
			}, 360, 400)
			awaitAutoPlayer(t, tt, a)
			awaitStickerFrameChange(t, tt, "消息中的动态贴纸")
			capturePrivateRound(t, tt, fmt.Sprintf("library-animated-%t", managed))
		})
	}
	if requests.Load() != 2 {
		t.Fatal("private library sticker reused public disk cache", requests.Load())
	}
}

func TestStickerAutoplaySameURLAcrossScopes(t *testing.T) {
	data := animatedFixture(t, "gif")
	var requests atomic.Int32
	stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) })
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.panel = "chat"
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		if a.panel == "chat" {
			a.messageBody(c, "[fixture_animated]")
		} else {
			a.privateMessageBody(c, dmMessage{Kind: "sticker", Text: "fixture/animated"}, false)
		}
	}, 360, 400)
	old := awaitAutoPlayer(t, tt, a)
	a.panel = "dm"
	tt.Frame()
	awaitAutoPlayer(t, tt, a)
	if old.Playing() || requests.Load() != 2 {
		t.Fatal("DM reused public media/player", requests.Load())
	}
	for _, entry := range a.imageMedia {
		if entry.scope == nil || entry.scope.dm != a.dm.selected {
			t.Fatal("private media has no owning conversation")
		}
	}
	a.closeDM()
	if len(a.imageMedia) != 0 || len(a.autoAnimations) != 0 {
		t.Fatal("scope handover retained private media")
	}
}

package desktop

import (
	"bytes"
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

func awaitThumbnail(t *testing.T, tt *ui.Tester, a *desktop) *mediaThumbnail {
	t.Helper()
	var result *mediaThumbnail
	awaitPrivateUI(t, tt, func() bool {
		for _, p := range a.thumbnails {
			if p.animation != nil && len(p.animation.frames) > 1 {
				result = p
				return true
			}
		}
		return false
	})
	return result
}

func TestThumbnailPickerFormatsAndInsertion(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		for _, destination := range []string{"public", "dm", "room-chat"} {
			t.Run(format+"/"+destination, func(t *testing.T) {
				var requests atomic.Int32
				data := animatedFixture(t, format)
				root := stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.Write(data) })
				a := mediaLibraryFixture(t)
				if destination == "dm" {
					a.shutdown()
					a = mainDMFixture()
				}
				if destination == "room-chat" {
					a.shutdown()
					a = mainManagedFixture()
				}
				defer a.shutdown()
				a.ensureLocalMedia()
				source := privateStickerURL("fixture/animated")
				a.stickers = []sticker{{code: "fixture_animated", label: "动态预览", category: "fixture", url: source, search: "animated"}}
				width := map[string]int{"gif": 360, "apng": 760, "webp": 1200}[format]
				tt := ui.NewTester(a.view, width, 640)
				input := "消息输入框"
				if destination == "dm" {
					input = "私信输入框"
				}
				if destination == "room-chat" {
					input = "用户房消息输入"
				}
				click(t, tt, input)
				if destination == "public" {
					tt.Type("[")
				} else if destination == "room-chat" {
					tt.Type("保留草稿 [")
				} else {
					tt.Type("保留草稿")
					click(t, tt, "选择贴纸")
				}
				awaitThumbnail(t, tt, a)
				awaitStickerFrameChange(t, tt, "媒体缩略图")
				capturePrivateRound(t, tt, fmt.Sprintf("thumbnail-%s-%s-%d", destination, format, width))
				if requests.Load() != 1 {
					t.Fatal("preview fetched repeatedly", requests.Load())
				}
				if destination != "public" {
					if _, err := os.Stat(filepath.Join(root, "nightcord-desktop/images", imageCacheName(source))); !os.IsNotExist(err) {
						t.Fatal("private preview in public cache", err)
					}
				}
				choice := "贴纸 [fixture_animated]"
				if destination == "room-chat" {
					choice = "补全 动态预览"
				}
				click(t, tt, choice)
				tt.Frame()
				if len(a.thumbnails) != 0 {
					t.Fatal("choosing retained thumbnail")
				}
				draft := a.draft
				if destination == "dm" {
					draft = a.dmDraft().Text
				}
				if destination == "room-chat" {
					draft = a.managedDraft().Text
				}
				want := "[fixture_animated] "
				if destination != "public" {
					want = "保留草稿" + want
					if destination == "room-chat" {
						want = "保留草稿 [fixture_animated] "
					}
				}
				if draft != want || !tt.Focused(input) {
					t.Fatal("insertion/focus changed", draft)
				}
			})
		}
	}
}

func thumbnailLibraryUI(a *desktop, width int) *ui.Tester {
	a.settingsOpen, a.settingsPage = true, "local-media"
	return ui.NewTester(func(c *ui.Context) {
		a.drainUpdates()
		a.beginImageMediaFrame(c)
		c.SetTheme(a.theme)
		ui.Scroll(c).Fill().Padding(16).Children(func() { a.localMediaSettings(c) })
	}, width, 640)
}

func TestThumbnailLibraryOfflineLifecycleAndUpdate(t *testing.T) {
	for _, format := range []string{"gif", "apng", "webp"} {
		t.Run(format, func(t *testing.T) {
			imageTestCache(t)
			a := mediaLibraryFixture(t)
			defer a.shutdown()
			if err := a.localMedia.store(animatedFixture(t, format), localMediaEntry{Name: "离线动画", Group: "常用"}); err != nil {
				t.Fatal(err)
			}
			tt := thumbnailLibraryUI(a, 760)
			awaitThumbnail(t, tt, a)
			awaitStickerFrameChange(t, tt, "媒体缩略图")
			capturePrivateRound(t, tt, "thumbnail-library-"+format)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			for _, p := range a.thumbnails {
				if p.animation != nil {
					t.Fatal("reduced motion retained animation")
				}
			}
			first := bytes.Clone(tt.Image().Pix)
			tt.Advance(time.Second)
			if !bytes.Equal(first, tt.Image().Pix) {
				t.Fatal("reduced thumbnail changed")
			}
			tt.SetPreferences(ui.Preferences{})
			awaitThumbnail(t, tt, a)
			a.setWindowAway(true)
			if len(a.thumbnails) != 0 {
				t.Fatal("background did not release immediately")
			}
			a.setWindowAway(false)
			awaitThumbnail(t, tt, a)
			click(t, tt, "删除本地副本")
			tt.Frame()
			if len(a.thumbnails) != 0 || len(a.localMedia.entries) != 0 {
				t.Fatal("delete retained local pixels")
			}
			if err := a.localMedia.store(animatedFixture(t, format), localMediaEntry{Name: "另一个动画"}); err != nil {
				t.Fatal(err)
			}
			awaitThumbnail(t, tt, a)
			a.serverURL = "https://different.invalid"
			tt.Frame()
			if len(a.thumbnails) != 0 {
				t.Fatal("new owner retained old pixels")
			}
		})
	}
}

func TestThumbnailScrollBudgetAndUnmount(t *testing.T) {
	imageTestCache(t)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer server.Close()
	a := mediaLibraryFixture(t)
	defer a.shutdown()
	a.completion.kind = "sticker"
	var scroll ui.ScrollState
	visible := true
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginImageMediaFrame(c)
		if !visible {
			return
		}
		ui.Scroll(c).Fill().TrackScroll(&scroll).Children(func() {
			for i := 0; i < 20; i++ {
				ui.Box(c.Key(i)).Height(60).Children(func() { a.mediaThumbnail(c, fmt.Sprintf("%s/%d", server.URL, i), nil, 56, "[贴纸]") })
			}
		})
	}, 360, 400)
	awaitThumbnail(t, tt, a)
	awaitPrivateUI(t, tt, func() bool {
		playing := 0
		for _, p := range a.thumbnails {
			if p.animation != nil && p.animation.pending == nil {
				playing++
			}
		}
		return playing == maxThumbnailAnimations
	})
	if len(a.thumbnails) > 8 {
		t.Fatal("offscreen rows loaded", len(a.thumbnails))
	}
	old := make(map[uint64]bool)
	for id := range a.thumbnails {
		old[id] = true
	}
	scroll.Y = 650
	tt.Frame()
	tt.Frame()
	awaitThumbnail(t, tt, a)
	for id := range a.thumbnails {
		if old[id] {
			t.Fatal("scrolled rows retained")
		}
	}
	visible = false
	tt.Frame()
	if len(a.thumbnails) != 0 {
		t.Fatal("unmount retained decoders")
	}
}

func TestThumbnailPrivatePendingCancelled(t *testing.T) {
	for _, change := range []string{"close", "account", "conversation", "background"} {
		t.Run(change, func(t *testing.T) {
			started, cancelled := make(chan struct{}), make(chan struct{})
			stickerFixture(t, func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done(); close(cancelled) })
			a := mainDMFixture()
			defer a.shutdown()
			a.privatePicker = privatePickerState{open: true, auth: a.pass, source: "dm", id: a.dm.selected, state: completionState{kind: "sticker"}}
			tt := ui.NewTester(func(c *ui.Context) {
				a.beginImageMediaFrame(c)
				if a.privatePicker.open && a.pickerDraft() != nil && !a.windowAway {
					a.mediaThumbnail(c, privateStickerURL("fixture/held"), nil, 38, "[贴纸]")
				}
			}, 360, 200)
			tt.Frame()
			tt.Frame()
			select {
			case <-started:
			case <-time.After(5 * time.Second):
				t.Fatal("request not started")
			}
			switch change {
			case "close":
				a.closePrivatePicker()
			case "account":
				a.closeDM()
			case "conversation":
				a.dm.selected = a.dm.conversations[1].ID
				tt.Frame()
			case "background":
				a.setWindowAway(true)
			}
			select {
			case <-cancelled:
			case <-time.After(5 * time.Second):
				t.Fatal("request outlived scope")
			}
			if len(a.thumbnails) != 0 {
				t.Fatal("old thumbnail retained")
			}
		})
	}
}

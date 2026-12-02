package desktop

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestImageDownloadMainFilenameOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/image-download-names.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct{ Display, Type, Disposition, Expected string }
	}
	if err = json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "7883ba7640452e166f7f71ddbeb5aa08421f9fb7" || len(fixture.Cases) < 60 {
		t.Fatal("wrong main filename reference")
	}
	for _, sample := range fixture.Cases {
		want := fileSaveName(sample.Expected)
		if got := originalDownloadName(sample.Display, sample.Disposition, sample.Type); got != want {
			t.Errorf("%+v: got %q want %q", sample, got, want)
		}
	}
}
func TestImageDownloadOriginalBytesNameAndPreview(t *testing.T) {
	for _, sample := range []struct{ kind, disposition, name string }{
		{"image/heic", "inline; filename*=UTF-8''%E5%8E%9F%E5%9B%BE.heic; filename=preview.png", "原图.heic"},
		{"image/heic", "", "预览.heic"},
		{"image/svg+xml", "attachment; filename=original.svg", "original.svg"},
	} {
		t.Run(sample.name, func(t *testing.T) {
			var gets atomic.Int32
			raw := []byte("original untouched bytes; unsupported fixture format\x00\xff")
			originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Query().Get("download") == "1" {
					gets.Add(1)
					if r.Method != "GET" || r.URL.RawQuery != "download=1" {
						t.Error("wrong original request", r.Method, r.URL.RawQuery)
					}
					w.Header().Set("Content-Type", sample.kind)
					w.Header().Set("Content-Disposition", sample.disposition)
					w.Write(raw)
					return
				}
				originalFixtureSVG(w, 1600)
			})
			a := navigationFixture()
			defer a.clearImageMedia()
			defer a.clearFileDownloads()
			target := filepath.Join(t.TempDir(), sample.name)
			a.fileSaves.picker = func(name string) (string, error) {
				if name != sample.name {
					t.Error("suggested name", name)
				}
				return target, nil
			}
			a.openImage(originalFixtureURL+"?format=webp&preview=1&w=960", false)
			a.imageView.media.filename = "预览.png"
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			waitForImage(t, tt, "查看中的图片")
			preview := a.imageURL
			click(t, tt, "下载原图")
			imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.saved }, "original did not save")
			actual, err := os.ReadFile(target)
			if err != nil || string(actual) != string(raw) || gets.Load() != 1 || a.imageURL != preview || a.imageView.width != 1600 {
				t.Fatal("download changed preview or original", err, gets.Load(), a.imageURL)
			}
			if !tt.HasText("原图已下载") {
				t.Fatal("missing original saved status")
			}
			noDownloadTemps(t, filepath.Dir(target))
		})
	}
}
func TestImageDownloadHTTPFailureRetryAndNoStaleStatus(t *testing.T) {
	var fail atomic.Bool
	fail.Store(true)
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			if fail.Load() {
				http.Error(w, "missing original", 404)
				return
			}
			w.Header().Set("Content-Type", "image/heic")
			fmt.Fprint(w, "original HEIC")
			return
		}
		originalFixtureSVG(w, 1600)
	})
	a := navigationFixture()
	defer a.clearImageMedia()
	defer a.clearFileDownloads()
	target := filepath.Join(t.TempDir(), "saved.heic")
	var pickers atomic.Int32
	a.fileSaves.picker = func(name string) (string, error) { pickers.Add(1); return target, nil }
	a.openImage(originalFixtureURL, false)
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	click(t, tt, "下载原图")
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.problem != "" }, "HTTP failure missing")
	if pickers.Load() != 0 || !tt.HasText("原图下载失败，请重试。") {
		t.Fatal("HTTP error prompted save or lost status")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("HTTP error wrote file")
	}
	tt.Move(750, 0)
	tt.Advance(4 * time.Second)
	if a.imageView.hidden {
		t.Fatal("failed download hidden")
	}
	fail.Store(false)
	click(t, tt, "下载原图")
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.saved }, "download retry failed")
	if pickers.Load() != 1 {
		t.Fatal("unexpected picker count", pickers.Load())
	}
	a.openImage(originalFixtureURL+"?other=1", false)
	tt.Frame()
	waitForImage(t, tt, "查看中的图片")
	if _, status := a.viewerDownloadState(); status != "" || tt.HasText("原图已下载") {
		t.Fatal("old download status leaked to new image")
	}
}
func TestImageDownloadCancelHeaderAndScope(t *testing.T) {
	for _, action := range []string{"cancel", "account", "room"} {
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
			a := privateFixture("room-chat")
			defer a.closeAccountFeatures()
			defer a.clearFileDownloads()
			a.fileSaves.picker = func(string) (string, error) { t.Error("canceled original opened picker"); return "", nil }
			a.openImage(originalFixtureURL, true)
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			waitForImage(t, tt, "查看中的图片")
			click(t, tt, "下载原图")
			imageCondition(t, tt, func() bool {
				select {
				case <-started:
					return true
				default:
					return false
				}
			}, "header request not started")
			if action == "cancel" {
				d, _ := a.viewerDownloadState()
				a.dismissFileDownload(nil, d)
			} else if action == "account" {
				a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
			} else {
				a.managedChat.room.ID = "other"
			}
			tt.Frame()
			imageCondition(t, tt, func() bool {
				select {
				case <-canceled:
					return true
				default:
					return false
				}
			}, "header request not canceled")
			if len(a.fileSaves.items) != 0 {
				t.Fatal("download crossed scope")
			}
		})
	}
}
func TestImageDownloadUnsupportedOriginalStillSaves(t *testing.T) {
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			w.Header().Set("Content-Type", "image/heic")
			fmt.Fprint(w, "not-decodable HEIC")
			return
		}
		originalFixtureSVG(w, 1600)
	})
	a := navigationFixture()
	defer a.clearImageMedia()
	defer a.clearFileDownloads()
	target := filepath.Join(t.TempDir(), "original.heic")
	a.fileSaves.picker = func(name string) (string, error) {
		if !strings.HasSuffix(name, ".heic") {
			t.Error("wrong MIME extension", name)
		}
		return target, nil
	}
	a.openImage(originalFixtureURL, false)
	tt := ui.NewTesterWith(a.view, 375, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	click(t, tt, "查看原图")
	imageCondition(t, tt, func() bool { return a.imageView.media.failed }, "HEIC decode did not fail")
	click(t, tt, "下载原图")
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.saved }, "unsupported original not saved")
	actual, err := os.ReadFile(target)
	if err != nil || string(actual) != "not-decodable HEIC" || a.imageView.width != 1600 {
		t.Fatal("unsupported original bytes changed", err)
	}
}

func TestImageDownloadSingleRequestBusyCancelAndRetry(t *testing.T) {
	var requests atomic.Int32
	var block atomic.Bool
	block.Store(true)
	started, canceled := make(chan struct{}), make(chan struct{})
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			requests.Add(1)
			w.Header().Set("Content-Type", "image/heic")
			w.Header().Set("Content-Disposition", "attachment; filename=original.heic")
			if block.Load() {
				w.(http.Flusher).Flush()
				close(started)
				<-r.Context().Done()
				close(canceled)
				return
			}
			fmt.Fprint(w, "original bytes")
			return
		}
		originalFixtureSVG(w, 1600)
	})
	a := navigationFixture()
	defer a.clearImageMedia()
	defer a.clearFileDownloads()
	target := filepath.Join(t.TempDir(), "keep.heic")
	if err := os.WriteFile(target, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	a.fileSaves.picker = func(string) (string, error) { return target, nil }
	a.openImage(originalFixtureURL, false)
	tt := ui.NewTesterWith(a.view, 375, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	tt.Key(0, ui.KeyD)
	tt.Key(0, ui.KeyD)
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.busy }, "body transfer not started")
	node, ok := tt.AccessByRole(ui.RoleButton, "下载原图")
	if !ok || !node.Disabled || requests.Load() != 1 {
		t.Fatal("duplicate original download", requests.Load())
	}
	tt.Move(370, 0)
	tt.Advance(4 * time.Second)
	if a.imageView.hidden || !tt.HasText("正在下载原图…") {
		t.Fatal("busy original controls hidden")
	}
	d, _ := a.viewerDownloadState()
	a.dismissFileDownload(nil, d)
	tt.Frame()
	imageCondition(t, tt, func() bool {
		select {
		case <-canceled:
			return true
		default:
			return false
		}
	}, "body not canceled")
	waitFileWorker(t, d)
	raw, err := os.ReadFile(target)
	if err != nil || string(raw) != "existing" {
		t.Fatal("cancel overwrote existing file", err)
	}
	noDownloadTemps(t, filepath.Dir(target))
	block.Store(false)
	tt.Key(0, ui.KeyD)
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.saved }, "retry after cancel failed")
	raw, err = os.ReadFile(target)
	if err != nil || string(raw) != "original bytes" || requests.Load() != 2 {
		t.Fatal("retry did not save unchanged bytes", err, requests.Load())
	}
}

func TestImageDownloadLateResultDoesNotReplaceNewLoadStatus(t *testing.T) {
	var downloads atomic.Int32
	release := make(chan struct{})
	defer close(release)
	originalFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("download") == "1" {
			if downloads.Add(1) == 1 {
				select {
				case <-release:
				case <-r.Context().Done():
					return
				}
				http.Error(w, "old download failed", 503)
				return
			}
			originalFixtureSVG(w, 3200)
			return
		}
		originalFixtureSVG(w, 1600)
	})
	a := navigationFixture()
	defer a.clearImageMedia()
	defer a.clearFileDownloads()
	a.fileSaves.picker = func(string) (string, error) { t.Error("failed download requested target"); return "", nil }
	a.openImage(originalFixtureURL, false)
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	waitForImage(t, tt, "查看中的图片")
	click(t, tt, "下载原图")
	imageCondition(t, tt, func() bool { return downloads.Load() == 1 }, "download not started")
	click(t, tt, "查看原图")
	imageCondition(t, tt, func() bool { return a.imageView.media.loadedOriginal }, "new load did not finish")
	release <- struct{}{}
	imageCondition(t, tt, func() bool { d, _ := a.viewerDownloadState(); return d != nil && d.problem != "" }, "old failure missing")
	if _, status := a.viewerDownloadState(); status != "" || tt.HasText("原图下载失败，请重试。") {
		t.Fatal("late result replaced newer load status")
	}
	if a.imageView.width != 3200 {
		t.Fatal("late download changed decoded image")
	}
	tt.Move(750, 0)
	tt.Advance(4 * time.Second)
	tt.Advance(350 * time.Millisecond)
	if !a.imageView.hidden {
		t.Fatal("ignored old failure pinned viewer controls")
	}
}

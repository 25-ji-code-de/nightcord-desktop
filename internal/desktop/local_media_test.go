package desktop

import (
	"context"
	"fmt"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mediaLibraryFixture(t *testing.T) *desktop {
	t.Helper()
	a := newDesktop()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.ensureLocalMedia()
	return a
}
func TestLocalMediaImportIsolationOfflineAndDelete(t *testing.T) {
	a := mediaLibraryFixture(t)
	l := &a.localMedia
	data := testMediaPNG()
	entry := localMediaEntry{Name: "本地贴纸", Group: "工作", Token: "[knd_你好]", URL: "https://example.invalid/sticker.png"}
	if err := l.store(data, entry); err != nil {
		t.Fatal(err)
	}
	id := l.entries[0].ID
	src, err := l.image(l.entries[0])
	if err != nil || src == nil {
		t.Fatal(err)
	}
	root := l.root
	a.localMedia = localMediaLibrary{}
	a.ensureLocalMedia()
	if len(a.localMedia.entries) != 1 {
		t.Fatal("restart lost data")
	}
	tt := ui.NewTester(func(c *ui.Context) {
		src, err := a.localOrNetworkImage(c, entry.URL, 256)
		if err != nil || src == nil {
			t.Fatal("offline preview failed", err)
		}
		ui.Image(c, src).Size(60, 60)
	}, 120, 120)
	tt.Frame()
	a.serverURL = "https://other.invalid"
	a.ensureLocalMedia()
	if len(a.localMedia.entries) != 0 || a.localMedia.root == root {
		t.Fatal("server isolation failed")
	}
	if _, err = os.Stat(filepath.Join(root, id)); err != nil {
		t.Fatal("switch deleted other data")
	}
	rows, problem := readLocalMedia(root)
	if problem != "" || len(rows) != 1 {
		t.Fatal(problem)
	}
	lib := localMediaLibrary{root: root, entries: rows, bitmaps: map[string]ui.ImageSource{}}
	if err = lib.remove(id); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(root, id)); !os.IsNotExist(err) {
		t.Fatal("delete left blob")
	}
}
func TestLocalMediaCorruptionQuotaAndImportValidation(t *testing.T) {
	a := mediaLibraryFixture(t)
	l := &a.localMedia
	if l.store([]byte("<svg/>"), localMediaEntry{}) == nil {
		t.Fatal("unsupported import")
	}
	if l.store(make([]byte, localMediaItemLimit+1), localMediaEntry{}) == nil {
		t.Fatal("oversize accepted")
	}
	if err := l.store(testMediaPNG(), localMediaEntry{Name: "safe"}); err != nil {
		t.Fatal(err)
	}
	e := l.entries[0]
	if err := os.WriteFile(filepath.Join(l.root, e.Hash), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := l.image(e); err == nil {
		t.Fatal("corruption accepted")
	}
	l.entries = make([]localMediaEntry, 512)
	for i := range l.entries {
		l.entries[i] = localMediaEntry{ID: fmt.Sprint(i)}
	}
	if l.store(testMediaPNG(), localMediaEntry{}) == nil {
		t.Fatal("count limit ignored")
	}
	l.entries = []localMediaEntry{{ID: "other", Size: localMediaDiskLimit}}
	if l.store(testMediaPNG(), localMediaEntry{}) == nil {
		t.Fatal("byte limit ignored")
	}
}
func TestLocalMediaFetchNoCredentialsAndLateAccount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("credentials leaked")
		}
		w.Write(testMediaPNG())
	}))
	defer server.Close()
	raw, err := fetchLocalMedia(context.Background(), server.Client(), server.URL)
	if err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
	if _, err = fetchLocalMedia(context.Background(), server.Client(), "https://user:pass@example.invalid/test"); err == nil {
		t.Fatal("userinfo accepted")
	}
	a := mediaLibraryFixture(t)
	started := make(chan struct{})
	finish := make(chan struct{})
	a.runLocalMediaJob(func(context.Context) ([]byte, localMediaEntry, error) {
		close(started)
		<-finish
		return testMediaPNG(), localMediaEntry{Name: "old owner"}, nil
	})
	<-started
	a.serverURL = "https://new.invalid"
	a.ensureLocalMedia()
	close(finish)
	deadline := time.Now().Add(time.Second)
	for len(a.updates) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	a.drainUpdates()
	if len(a.localMedia.entries) != 0 {
		t.Fatal("late old account import")
	}
}
func TestLocalMediaAsyncCompletesAndCancel(t *testing.T) {
	a := mediaLibraryFixture(t)
	a.runLocalMediaJob(func(context.Context) ([]byte, localMediaEntry, error) {
		return testMediaPNG(), localMediaEntry{Name: "完成", Group: "常用", Token: ":smile:"}, nil
	})
	deadline := time.Now().Add(time.Second)
	for a.localMedia.busy && time.Now().Before(deadline) {
		a.drainUpdates()
		time.Sleep(time.Millisecond)
	}
	if a.localMedia.busy || len(a.localMedia.entries) != 1 {
		t.Fatal("job did not commit", a.localMedia.problem)
	}
	a.insertLocalMedia(a.localMedia.entries[0])
	if !strings.Contains(a.draft, ":smile:") {
		t.Fatal("token changed")
	}
	before := a.draft
	a.insertLocalMedia(localMediaEntry{Name: "local only"})
	if a.draft != before {
		t.Fatal("local path inserted")
	}
}
func TestLocalMediaSettingsCapture(t *testing.T) {
	for _, width := range []int{360, 760} {
		a := mediaLibraryFixture(t)
		if err := a.localMedia.store(testMediaPNG(), localMediaEntry{Name: "离线夹具", Group: "常用", Token: "[knd_你好]"}); err != nil {
			t.Fatal(err)
		}
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Scroll(c).Fill().Padding(16).Children(func() { a.localMediaSettings(c) })
		}, width, 640)
		tt.Frame()
		capturePrivateRound(t, tt, fmt.Sprintf("local-media-%d", width))
		click(t, tt, "删除本地副本")
		if len(a.localMedia.entries) != 0 {
			t.Fatal("delete UI failed")
		}
	}
}

func TestLocalMediaViewerReadsSavedBytes(t *testing.T) {
	a := mediaLibraryFixture(t)
	source := "https://example.invalid/offline.png"
	if err := a.localMedia.store(testMediaPNG(), localMediaEntry{Name: "离线原图", URL: source}); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		entry := a.loadImageMedia(c, source, true)
		if entry.pending != nil || entry.poster == nil || entry.err != nil {
			t.Fatal("viewer attempted network", entry.err)
		}
		ui.Image(c, entry.poster).Size(60, 60)
	}, 120, 120)
	tt.Frame()
	a.shutdown()
}

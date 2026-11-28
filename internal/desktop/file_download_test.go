package desktop

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func noDownloadTemps(t *testing.T, dir string) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, ".nightcord-download-*.tmp"))
	if err != nil || len(paths) != 0 {
		t.Fatal("temporary downloads retained", paths, err)
	}
}
func waitFileWorker(t *testing.T, d *fileDownload) {
	t.Helper()
	select {
	case <-d.done:
	case <-time.After(5 * time.Second):
		t.Fatal("download worker did not finish")
	}
}
func localFileDownload(a *desktop, source, target string) *fileDownload {
	key := a.fileDownloadKey(source, nil)
	d := &fileDownload{key: key, source: source, name: "资料.zip", auth: a.pass, public: a.activeScope, room: a.roomName, server: a.serverURL, target: target}
	if a.fileSaves.items == nil {
		a.fileSaves.items = map[string]*fileDownload{}
	}
	a.fileSaves.items[key] = d
	a.startFileDownload(d)
	return d
}
func TestFileDownloadStageAndAtomicCommit(t *testing.T) {
	body := strings.Repeat("本机虚构附件\x00", 1000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("attachment received account data")
		}
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/file", http.StatusFound)
			return
		}
		if r.URL.Path == "/unknown" {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write([]byte(body))
	}))
	defer server.Close()
	for _, route := range []string{"/file", "/redirect", "/unknown"} {
		t.Run(route, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "saved.zip")
			if err := os.WriteFile(target, []byte("已有文件"), 0600); err != nil {
				t.Fatal(err)
			}
			a := newDesktop()
			defer a.clearFileDownloads()
			jar, _ := cookiejar.New(nil)
			u, _ := http.NewRequest(http.MethodGet, server.URL, nil)
			jar.SetCookies(u.URL, []*http.Cookie{{Name: "account", Value: "must-not-send"}})
			a.fileSaves.client = &http.Client{Jar: jar}
			d := localFileDownload(a, server.URL+route, target)
			waitFileWorker(t, d)
			data, _ := os.ReadFile(target)
			if string(data) != "已有文件" {
				t.Fatal("worker overwrote destination before UI validation")
			}
			tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
			tt.Frame()
			data, _ = os.ReadFile(target)
			if !d.saved || d.busy || string(data) != body {
				t.Fatal("complete transfer not committed", d.problem, len(data))
			}
			if d.received != int64(len(body)) {
				t.Fatal("progress lost final size")
			}
			noDownloadTemps(t, dir)
		})
	}
}
func TestFileDownloadFailuresPreserveExistingFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/error":
			w.WriteHeader(403)
		case "/short":
			w.Header().Set("Content-Length", "100")
			_, _ = w.Write([]byte("short"))
		case "/bad-redirect":
			w.Header().Set("Location", "file:///private")
			w.WriteHeader(302)
		case "/credentials":
			w.Header().Set("Location", "http://user:password@127.0.0.1/private")
			w.WriteHeader(302)
		default:
			_, _ = w.Write([]byte("fixture"))
		}
	}))
	defer server.Close()
	for _, route := range []string{"/error", "/short", "/bad-redirect", "/credentials"} {
		t.Run(route, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "saved")
			_ = os.WriteFile(target, []byte("old"), 0600)
			a := newDesktop()
			defer a.clearFileDownloads()
			d := localFileDownload(a, server.URL+route, target)
			waitFileWorker(t, d)
			tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
			tt.Frame()
			data, _ := os.ReadFile(target)
			if d.saved || d.problem == "" || string(data) != "old" {
				t.Fatal("failed transfer replaced destination", d.problem, string(data))
			}
			noDownloadTemps(t, dir)
		})
	}
	t.Run("rename fails", func(t *testing.T) {
		dir := t.TempDir()
		target := filepath.Join(dir, "folder")
		_ = os.Mkdir(target, 0700)
		a := newDesktop()
		defer a.clearFileDownloads()
		d := localFileDownload(a, server.URL, target)
		waitFileWorker(t, d)
		tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
		tt.Frame()
		if d.saved || d.problem == "" {
			t.Fatal("rename failure presented as success")
		}
		noDownloadTemps(t, dir)
	})
	t.Run("unwritable location", func(t *testing.T) {
		dir := t.TempDir()
		a := newDesktop()
		defer a.clearFileDownloads()
		d := localFileDownload(a, server.URL, filepath.Join(dir, "missing", "file"))
		waitFileWorker(t, d)
		tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
		tt.Frame()
		if d.saved || d.problem == "" {
			t.Fatal("missing directory presented as success")
		}
		noDownloadTemps(t, dir)
	})
}
func TestFileDownloadCancellationAndLatePublication(t *testing.T) {
	started := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			_, _ = w.Write([]byte("partial"))
			w.(http.Flusher).Flush()
			started <- struct{}{}
			<-r.Context().Done()
			return
		}
		_, _ = w.Write([]byte("complete"))
	}))
	defer server.Close()
	for _, stage := range []string{"during", "published", "identity", "server", "shutdown"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "saved")
			_ = os.WriteFile(target, []byte("old"), 0600)
			a := newDesktop()
			defer a.clearFileDownloads()
			route := "/done"
			if stage == "during" {
				route = "/slow"
			}
			d := localFileDownload(a, server.URL+route, target)
			if stage == "during" {
				select {
				case <-started:
				case <-time.After(3 * time.Second):
					t.Fatal("request did not start")
				}
				a.clearFileDownloads()
			} else {
				waitFileWorker(t, d)
				switch stage {
				case "published":
					a.clearFileDownloads()
				case "identity":
					a.activeScope = "next-account"
				case "server":
					a.serverURL = "http://127.0.0.1:1"
				case "shutdown":
					a.shutdown()
				}
			}
			waitFileWorker(t, d)
			tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
			tt.Frame()
			data, _ := os.ReadFile(target)
			if string(data) != "old" || len(a.fileSaves.items) != 0 {
				t.Fatal("cancelled/stale download committed", stage, string(data))
			}
			noDownloadTemps(t, dir)
		})
	}
	// Exercise cancellation on both sides of the worker's publication lock.
	for range 25 {
		dir := t.TempDir()
		a := newDesktop()
		d := localFileDownload(a, server.URL, filepath.Join(dir, "file"))
		a.clearFileDownloads()
		waitFileWorker(t, d)
		noDownloadTemps(t, dir)
	}
}
func TestFileSaveNames(t *testing.T) {
	for _, input := range []string{"", "..", "../档案.zip", `C:\folder\CON.txt`, "AUX", "LPT9.txt", "a\x00b:?.zip", strings.Repeat("名😀", 100) + ".zip"} {
		name := fileSaveName(input)
		if name == "" || !utf8.ValidString(name) || len(name) > 220 || strings.ContainsAny(name, "/\\\x00<>:\"|?*") || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
			t.Fatal("invalid suggested name", input, name)
		}
	}
	if fileSaveName(`C:\folder\CON.txt`) != "_CON.txt" {
		t.Fatal("reserved file name")
	}
	if !strings.HasSuffix(fileSaveName(strings.Repeat("名", 200)+".zip"), ".zip") {
		t.Fatal("lost file extension")
	}
}
func TestFileDownloadUIRetryCancelAndReveal(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte("fixture"))
	}))
	defer server.Close()
	dir := t.TempDir()
	target := filepath.Join(dir, "result.zip")
	a := newDesktop()
	defer a.clearFileDownloads()
	a.fileSaves.picker = func(name string) (string, error) {
		if name != "资料.zip" {
			t.Error("wrong suggested name", name)
		}
		return target, nil
	}
	revealed := ""
	a.fileSaves.reveal = func(path string) error { revealed = path; return nil }
	p := sekaiPart{kind: "files", text: server.URL, desc: map[string]string{"name": "资料.zip"}}
	tt := ui.NewTester(func(c *ui.Context) {
		a.servicesMu.Lock()
		a.services = c.Services()
		a.servicesMu.Unlock()
		for {
			select {
			case update := <-a.updates:
				update()
			default:
				goto drained
			}
		}
	drained:
		a.pollFileDownloads(c)
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Padding(12).Children(func() { a.fileCard(c, p) })
	}, 360, 320)
	click(t, tt, "下载 资料.zip")
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("重试下载 资料.zip") })
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("failed download left a target")
	}
	click(t, tt, "重试下载 资料.zip")
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("显示已保存文件 资料.zip") })
	click(t, tt, "显示已保存文件 资料.zip")
	if revealed != target {
		t.Fatal("reveal changed target")
	}
	click(t, tt, "关闭下载提示 资料.zip")
	if !tt.Focused("下载 资料.zip") {
		t.Fatal("dismissal lost download trigger focus")
	}
	if len(a.fileSaves.items) != 0 {
		t.Fatal("status not dismissed")
	}
	data, _ := os.ReadFile(target)
	if string(data) != "fixture" {
		t.Fatal("wrong saved content")
	}
	noDownloadTemps(t, dir)

	a.fileSaves.picker = func(string) (string, error) { return "", nil }
	click(t, tt, "下载 资料.zip")
	awaitPrivateUI(t, tt, func() bool { return len(a.fileSaves.items) == 0 })
	if !tt.Focused("下载 资料.zip") {
		t.Fatal("cancelled native save dialog lost trigger focus")
	}
}
func TestFileDownloadSaveDialogScopeAndDuplicate(t *testing.T) {
	for _, mode := range []string{"cancel", "error", "late", "managed-late", "duplicate"} {
		t.Run(mode, func(t *testing.T) {
			a := newDesktop()
			if mode == "managed-late" {
				a = mainManagedFixture()
				defer a.closeAccountFeatures()
			}
			defer a.clearFileDownloads()
			release := make(chan struct{})
			defer close(release)
			var calls atomic.Int32
			a.fileSaves.picker = func(string) (string, error) {
				calls.Add(1)
				<-release
				if mode == "error" {
					return "", errors.New("fixture error")
				}
				return "", nil
			}
			var scope *messageRenderScope
			if mode == "managed-late" {
				scope = &messageRenderScope{auth: a.pass, room: a.managedChat.room.ID}
			}
			tt := ui.NewTester(func(c *ui.Context) {
				for {
					select {
					case update := <-a.updates:
						update()
					default:
						goto drained
					}
				}
			drained:
				a.pollFileDownloads(c)
				ui.Button(c, "保存").OnClick(func() { a.chooseFileDownload(c, "http://127.0.0.1:1/file", "file", scope) })
			}, 320, 100)
			click(t, tt, "保存")
			awaitPrivateUI(t, tt, func() bool { return calls.Load() == 1 })
			if mode == "duplicate" {
				click(t, tt, "保存")
				if calls.Load() != 1 || len(a.fileSaves.items) != 1 {
					t.Fatal("duplicate save dialog")
				}
			}
			if mode == "late" {
				a.activeScope = "changed"
				tt.Frame()
			}
			if mode == "managed-late" {
				a.managedChat.room.ID = "other"
				tt.Frame()
			}
			// Release via a send; deferred close also frees a failed fixture.
			release <- struct{}{}
			awaitPrivateUI(t, tt, func() bool {
				if mode == "error" {
					for _, d := range a.fileSaves.items {
						return !d.choosing && d.problem != ""
					}
				}
				return len(a.fileSaves.items) == 0
			})
		})
	}
}
func TestFileDownloadStatusSnapshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"progress", "error", "saved"} {
			t.Run(fmt.Sprintf("%s/%d", state, width), func(t *testing.T) {
				a := newDesktop()
				defer a.clearFileDownloads()
				name := "作业资料.zip"
				source := "https://fixture.invalid/资料.zip"
				key := a.fileDownloadKey(source, nil)
				d := &fileDownload{key: key, name: name, source: source, target: "/local/作业资料.zip", server: a.serverURL, room: a.roomName, public: a.activeScope, received: 1048576, total: 4194304, cancel: func() {}, done: make(chan struct{})}
				switch state {
				case "progress":
					d.busy = true
				case "error":
					d.problem = "下载中断，已有文件未被覆盖，可重试。"
				case "saved":
					d.saved = true
				}
				a.fileSaves.items = map[string]*fileDownload{key: d}
				tt := ui.NewTester(func(c *ui.Context) {
					c.SetTheme(a.theme)
					ui.Column(c).Fill().Padding(16).Background(a.colors.canvas).Children(func() { a.fileCard(c, sekaiPart{text: source, desc: map[string]string{"name": name, "size": "4096"}}) })
				}, width, 240)
				capturePrivateRound(t, tt, fmt.Sprintf("download-%s-%d", state, width))
			})
		}
	}
}

func TestFileDownloadConcurrencyAndDestinationLimits(t *testing.T) {
	a := newDesktop()
	defer a.clearFileDownloads()
	var selected atomic.Int32
	a.fileSaves.picker = func(string) (string, error) { selected.Add(1); return "", nil }
	a.fileSaves.items = map[string]*fileDownload{}
	for i := range 4 {
		key := fmt.Sprint(i)
		a.fileSaves.items[key] = &fileDownload{key: key, busy: true, target: fmt.Sprintf("/target/%d", i), cancel: func() {}}
	}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Button(c, "download").OnClick(func() { a.chooseFileDownload(c, "http://127.0.0.1:1/test", "test", nil) })
	}, 320, 100)
	click(t, tt, "download")
	if selected.Load() != 0 || len(a.fileSaves.items) != 4 {
		t.Fatal("save dialog bypassed concurrency limit")
	}
	d := &fileDownload{key: "retry", name: "retry", source: "http://127.0.0.1:1/test", server: a.serverURL, room: a.roomName, public: a.activeScope, target: "/target/new"}
	a.fileSaves.items[d.key] = d
	a.startFileDownload(d)
	if d.busy || !strings.Contains(d.problem, "4 个") {
		t.Fatal("retry bypassed concurrency limit", d.problem)
	}
	delete(a.fileSaves.items, "3")
	d.target = "/target/1"
	d.problem = ""
	a.startFileDownload(d)
	if d.busy || !strings.Contains(d.problem, "此位置") {
		t.Fatal("two jobs allowed to overwrite same destination", d.problem)
	}
}
func TestManagedFileDownloadSurvivesToolsButNotRevocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("private fixture")) }))
	defer server.Close()
	for _, mode := range []string{"tools", "revoked", "new-room"} {
		t.Run(mode, func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			dir := t.TempDir()
			target := filepath.Join(dir, "private")
			scope := &messageRenderScope{auth: a.pass, room: a.managedChat.room.ID}
			key := a.fileDownloadKey(server.URL, scope)
			d := &fileDownload{key: key, source: server.URL, name: "private", auth: a.pass, server: a.serverURL, scope: scope, room: scope.room, target: target}
			a.fileSaves.items = map[string]*fileDownload{key: d}
			a.startFileDownload(d)
			waitFileWorker(t, d)
			switch mode {
			case "tools":
				a.panel = "search"
			case "revoked":
				a.failManaged(&roomsError{Code: "not_found"})
			case "new-room":
				a.managedChat.room.ID = "different-room"
			}
			tt := ui.NewTester(func(c *ui.Context) { a.pollFileDownloads(c) }, 320, 100)
			tt.Frame()
			data, err := os.ReadFile(target)
			if mode == "tools" {
				if err != nil || string(data) != "private fixture" || !d.saved {
					t.Fatal("tool navigation cancelled requested save", err)
				}
			} else if !os.IsNotExist(err) || len(a.fileSaves.items) != 0 {
				t.Fatal("private file saved after leaving scope", mode, err)
			}
			noDownloadTemps(t, dir)
		})
	}
}

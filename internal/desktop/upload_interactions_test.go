package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func uploadFixture(t *testing.T, hold string) (*httptest.Server, <-chan struct{}, chan struct{}, string) {
	t.Helper()
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == hold {
			arrived <- struct{}{}
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
		}
		switch r.URL.Path {
		case "/v2/upload/init":
			json.NewEncoder(w).Encode(map[string]any{"upload": map[string]any{"url": server.URL + "/signed"}, "complete_token": "complete"})
		case "/signed":
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(204)
		case "/v2/upload/complete":
			json.NewEncoder(w).Encode(map[string]string{"uuid": "12345678-1234-4123-8123-123456789abc"})
		default:
			w.WriteHeader(404)
		}
	}))
	path := filepath.Join(t.TempDir(), "曲目.txt")
	if err := os.WriteFile(path, []byte(strings.Repeat("test", 1<<18)), 0600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	return server, arrived, release, path
}

func TestUploadProgressAndCancellation(t *testing.T) {
	for _, stage := range []string{"/v2/upload/init", "/signed", "/v2/upload/complete", ""} {
		t.Run(stage, func(t *testing.T) {
			server, arrived, release, path := uploadFixture(t, stage)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var mu sync.Mutex
			var progress []uploadProgress
			done := make(chan error, 1)
			go func() {
				_, err := uploadFileProgress(ctx, server.Client(), server.URL, path, "文件", "", func(p uploadProgress) { mu.Lock(); progress = append(progress, p); mu.Unlock() })
				done <- err
			}()
			if stage != "" {
				select {
				case <-arrived:
				case <-time.After(5 * time.Second):
					t.Fatal("upload did not reach stage")
				}
				cancel()
				close(release)
			}
			select {
			case err := <-done:
				if (stage != "") != (err != nil) {
					t.Fatal("unexpected cancellation result", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("cancel left upload blocked")
			}
			mu.Lock()
			defer mu.Unlock()
			previous := int64(0)
			for _, p := range progress {
				if p.sent < previous || p.sent > p.total {
					t.Fatal("invalid progress", progress)
				}
				previous = p.sent
				if stage != "" && p.stage == "done" {
					t.Fatal("cancelled upload reported success")
				}
			}
			if stage == "" && (len(progress) < 3 || progress[len(progress)-1].stage != "done" || previous != 1<<20) {
				t.Fatal("progress not complete", progress)
			}
		})
	}
}

func TestUploadDraftChangesAndScope(t *testing.T) {
	for _, mode := range []string{"selection", "edited", "cancel", "identity"} {
		t.Run(mode, func(t *testing.T) {
			server, arrived, release, path := uploadFixture(t, "/v2/upload/complete")
			a := newDesktop()
			defer a.clearUpload()
			a.activeScope = "original"
			a.draft = "前😀选中后"
			a.completionStart = 2
			a.completionEnd = 4
			u := a.newUpload("文件")
			a.startUpload(u, path, server.Client(), server.URL)
			tt := ui.NewTester(a.view, 760, 540)
			select {
			case <-arrived:
			case <-time.After(5 * time.Second):
				t.Fatal("upload not finalized")
			}
			tt.Frame()
			if !tt.HasText("传输完成，正在确认保存…") {
				t.Fatal("premature success or missing progress", tt.Texts())
			}
			capturePrivateRound(t, tt, "upload-"+mode)
			switch mode {
			case "edited":
				a.draft = "后来编辑的草稿"
			case "cancel":
				click(t, tt, "取消上传")
			case "identity":
				a.activateIdentity("sekai:changed")
				a.draft = "新身份草稿"
			}
			close(release)
			if mode == "cancel" || mode == "identity" {
				// Drain the late callback explicitly before checking the new draft.
				select {
				case <-u.done:
				case <-time.After(5 * time.Second):
					t.Fatal("upload did not finish cancellation")
				}
				tt.Frame()
				if a.upload != nil {
					t.Fatal("old upload returned")
				}
				expected := "前😀选中后"
				if mode == "identity" {
					expected = "新身份草稿"
				}
				if a.draft != expected || tt.Clipboard() != "" {
					t.Fatal("late upload crossed scope", a.draft)
				}
				return
			}
			awaitPrivateUI(t, tt, func() bool { return !u.busy })
			if mode == "selection" {
				if a.draft != "前😀"+u.result+"后" || !u.inserted {
					t.Fatal("upload lost selection", a.draft)
				}
			} else {
				if a.draft != "后来编辑的草稿" || u.inserted {
					t.Fatal("overwrote edited draft")
				}
				click(t, tt, "插入附件")
				if !u.inserted || !strings.Contains(a.draft, u.result) || !tt.Focused("消息输入框") {
					t.Fatal("manual insertion/focus")
				}
			}
			click(t, tt, "复制附件代码")
			if tt.Clipboard() != u.result {
				t.Fatal("attachment copy")
			}
			capturePrivateRound(t, tt, "upload-done-"+mode)
		})
	}
}

func TestUploadedAttachmentLengthLimit(t *testing.T) {
	a := newDesktop()
	defer a.clearUpload()
	a.draft = strings.Repeat("字", 256)
	u := a.newUpload("文件")
	u.busy = false
	u.result = "<$SEKAI:Files:name=test:12345678-1234-4123-8123-123456789abc>"
	a.insertUploaded(u, false, nil)
	if u.inserted || len([]rune(a.draft)) != 256 || u.problem == "" {
		t.Fatal("overlength upload changed draft")
	}
	for _, width := range []int{760, 1200} {
		tt := ui.NewTester(a.view, width, 780)
		capturePrivateRound(t, tt, fmt.Sprintf("upload-length-%d", width))
	}
}

func TestUploadFailureAndRetry(t *testing.T) {
	var attempts atomic.Int32
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/upload/init":
			if attempts.Add(1) == 1 {
				http.Error(w, "unavailable", 503)
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"upload": map[string]any{"url": server.URL + "/signed"}, "complete_token": "complete"})
		case "/signed":
			io.Copy(io.Discard, r.Body)
			w.WriteHeader(204)
		case "/v2/upload/complete":
			json.NewEncoder(w).Encode(map[string]string{"uuid": "12345678-1234-4123-8123-123456789abc"})
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "retry.txt")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	a := newDesktop()
	defer a.clearUpload()
	a.draft = "草稿"
	u := a.newUpload("文件")
	a.startUpload(u, path, server.Client(), server.URL)
	tt := ui.NewTester(a.view, 760, 540)
	awaitPrivateUI(t, tt, func() bool { return !u.busy })
	if a.draft != "草稿" || !tt.HasText("重新上传") {
		t.Fatal("failure lost draft or retry")
	}
	capturePrivateRound(t, tt, "upload-error")
	click(t, tt, "重新上传")
	next := a.upload
	if next == u {
		t.Fatal("retry retained stale task identity")
	}
	awaitPrivateUI(t, tt, func() bool { return !next.busy })
	if !next.inserted || next.result == "" || attempts.Load() != 2 {
		t.Fatal("retry not completed")
	}
}

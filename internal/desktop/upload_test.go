package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestUploadThreeStageProtocol(t *testing.T) {
	var steps []string
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		steps = append(steps, r.URL.Path)
		switch r.URL.Path {
		case "/v2/upload/init":
			if r.Header.Get("Authorization") != "Bearer account-test-token" {
				t.Error("init missing authorization")
			}
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			if body["kind"] != "file" || body["size"] != float64(5) {
				t.Error("incorrect file metadata")
			}
			json.NewEncoder(w).Encode(map[string]any{"upload": map[string]any{"url": server.URL + "/signed", "method": "POST", "fields": map[string]string{"key": "signed-key"}}, "complete_token": "complete-test-token"})
		case "/signed":
			if r.Header.Get("Authorization") != "" {
				t.Error("account bearer leaked to signed upload host")
			}
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			defer r.MultipartForm.RemoveAll()
			f, header, err := r.FormFile("file")
			if err != nil {
				t.Error(err)
				return
			}
			defer f.Close()
			body, _ := io.ReadAll(f)
			if string(body) != "hello" || header.Filename != "雪+任务.txt" || r.FormValue("key") != "signed-key" {
				t.Error("multipart upload corrupted")
			}
			w.WriteHeader(204)
		case "/v2/upload/complete":
			var body map[string]string
			json.NewDecoder(r.Body).Decode(&body)
			if body["token"] != "complete-test-token" || r.Header.Get("Authorization") != "" {
				t.Error("completion capability not isolated")
			}
			json.NewEncoder(w).Encode(map[string]string{"uuid": "12345678-1234-4123-8123-123456789abc"})
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "雪+任务.txt")
	if err := os.WriteFile(path, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	token, err := uploadFile(context.Background(), server.Client(), server.URL, path, "文件", "account-test-token")
	if err != nil {
		t.Fatal(err)
	}
	p, n := sekaiAt(token)
	if n != len(token) || p.kind != "files" || p.desc["name"] != "雪+任务.txt" || p.desc["type"] == "" {
		t.Fatalf("attachment token: %s", token)
	}
	if !reflect.DeepEqual(steps, []string{"/v2/upload/init", "/signed", "/v2/upload/complete"}) {
		t.Fatalf("steps: %v", steps)
	}
}

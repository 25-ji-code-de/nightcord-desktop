package desktop

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

func TestUploadMessageMainOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/upload-messages.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference string
		Cases     []struct {
			Kind, Name, Type, Expected string
			W, H                       int
			Duration                   float64
			Result                     uploadResult
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "21b13ec14292c7ada34e30b6c53932bc8dbbd69d" || len(fixture.Cases) < 30 {
		t.Fatal("stale reference")
	}
	for i, tc := range fixture.Cases {
		kind := map[string]string{"file": "文件", "image": "图片", "music": "音乐"}[tc.Kind]
		got := uploadMessage(kind, tc.Name, tc.Type, tc.W, tc.H, math.Round(tc.Duration*10)/10, tc.Result)
		if got != tc.Expected {
			t.Errorf("case %d %s: got %s\nwant %s", i, tc.Kind, got, tc.Expected)
		}
		part, n := sekaiAt(got)
		if n != len(got) || part.text != tc.Result.UUID || utf16Length(got) > 256 || !utf8.ValidString(got) {
			t.Fatalf("invalid token %q", got)
		}
	}
}

func TestUploadMessagePreservesPlusAndEscapes(t *testing.T) {
	name := "雪+任务% ;:=<>.txt"
	result := uploadResult{UUID: "12345678-1234-4123-8123-123456789abc"}
	got := uploadMessage("文件", name, "text/plain", 0, 0, 0, result)
	p, _ := sekaiAt(got)
	if p.desc["name"] != name || !strings.Contains(got, "%2B") {
		t.Fatal("filename corrupted", got, p.desc)
	}
	for n := 1; n < 300; n++ {
		got = uploadMessage("文件", strings.Repeat("😀界%+", n), "application/zip", 0, 0, 0, result)
		p, end := sekaiAt(got)
		if end != len(got) || utf16Length(got) > 256 || !utf8.ValidString(p.desc["name"]) || !strings.HasPrefix(strings.Repeat("😀界%+", n), p.desc["name"]) {
			t.Fatalf("split character/escape at %d: %s", n, got)
		}
	}
}

func TestUploadAudioMetadata(t *testing.T) {
	mp3, err := base64.StdEncoding.DecodeString(audioTestMP3)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		data []byte
		want float64
	}{
		{"wav", attachmentWAVFixture(), 1}, {"mp3", mp3, .3}, {"broken", []byte("ID3invalid"), 0}, {"truncated", attachmentWAVFixture()[:20], 0}, {"unsupported", []byte("OggSunknown"), 0},
		{"huge-tag", []byte{'I', 'D', '3', 4, 0, 0, 127, 127, 127, 127}, 0},
		{"invalid-tag-size", []byte{'I', 'D', '3', 4, 0, 0, 255, 0, 0, 0}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := bytes.NewReader(tc.data)
			r.Seek(3, io.SeekStart)
			if got := uploadAudioDuration(context.Background(), r, int64(len(tc.data))); got != tc.want {
				t.Fatalf("duration %g want %g", got, tc.want)
			}
			if pos, _ := r.Seek(0, io.SeekCurrent); pos != 3 {
				t.Fatal("metadata changed upload cursor")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if uploadAudioDuration(ctx, bytes.NewReader(mp3), int64(len(mp3))) != 0 {
		t.Fatal("cancelled metadata published")
	}
	if uploadAudioDuration(context.Background(), bytes.NewReader(mp3), 64<<20+1) != 0 {
		t.Fatal("oversize probe")
	}
	r := &uploadMetadataReader{ReadSeeker: bytes.NewReader(mp3), ctx: ctx, remaining: 100}
	if _, err := r.Read(make([]byte, 1)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := r.Seek(0, io.SeekStart); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	r.ctx = context.Background()
	r.remaining = 2
	if n, err := r.Read(make([]byte, 10)); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if _, err := r.Read(make([]byte, 1)); err == nil || !r.exhausted {
		t.Fatal("probe read budget ignored")
	}
}

func TestUploadBoundedMessagesThroughComposer(t *testing.T) {
	for _, tc := range []struct {
		name, kind, wantKind, title string
		data                        []byte
	}{
		{strings.Repeat("长名称", 20) + ".txt", "文件", "files", "", []byte("content")},
		{"深夜曲目.WAV", "音乐", "files", "深夜曲目", attachmentWAVFixture()},
		{"无法解码.mp3", "音乐", "files", "无法解码", []byte("invalid audio")},
		{"照片.PNG", "图片", "image", "", attachmentPNG(t)},
		{"原图.PNG", "文件", "files", "", attachmentPNG(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var server *httptest.Server
			server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/v2/upload/init":
					json.NewEncoder(w).Encode(map[string]any{"upload": map[string]any{"url": server.URL + "/signed"}, "complete_token": "complete"})
				case "/signed":
					if err := r.ParseMultipartForm(1 << 20); err != nil {
						t.Error(err)
						w.WriteHeader(400)
						return
					}
					defer r.MultipartForm.RemoveAll()
					f, h, err := r.FormFile("file")
					if err != nil {
						t.Error(err)
						return
					}
					defer f.Close()
					data, _ := io.ReadAll(f)
					if !bytes.Equal(data, tc.data) || h.Filename != tc.name {
						t.Error("upload bytes or filename changed")
					}
					w.WriteHeader(204)
				case "/v2/upload/complete":
					json.NewEncoder(w).Encode(map[string]any{"uuid": "12345678-1234-4123-8123-123456789abc", "size": 2.5})
				}
			}))
			defer server.Close()
			path := filepath.Join(t.TempDir(), tc.name)
			if err := os.WriteFile(path, tc.data, 0600); err != nil {
				t.Fatal(err)
			}
			a := newDesktop()
			defer a.clearUpload()
			u := a.newUpload(tc.kind)
			a.startUpload(u, path, server.Client(), server.URL)
			tt := ui.NewTester(a.view, 760, 540)
			awaitPrivateUI(t, tt, func() bool { return !u.busy })
			p, n := sekaiAt(a.draft)
			if !u.inserted || u.problem != "" || n != len(a.draft) || p.kind != tc.wantKind || utf16Length(a.draft) > 256 {
				t.Fatal("upload not insertable", a.draft, u.problem)
			}
			if tc.kind == "音乐" {
				if p.desc["title"] != tc.title || p.desc["name"] != "" || p.desc["artist"] != "" {
					t.Fatal("music metadata", p.desc)
				}
				if tc.title == "深夜曲目" && p.desc["duration"] != "1" {
					t.Fatal("duration", p.desc)
				}
			} else if tc.kind == "图片" && (p.desc["w"] != "3" || p.desc["h"] != "2") {
				t.Fatal("image dimensions lost", p.desc)
			}
			click(t, tt, "复制附件代码")
			if tt.Clipboard() != a.draft {
				t.Fatal("copy differs from inserted token")
			}
		})
	}
}

func TestUploadMusicResultCard(t *testing.T) {
	for _, width := range []int{320, 760} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.messages = nil
			a.roomName = "nightcord-default"
			user := serverUser{ID: "guest:fixture", Name: "K"}
			a.members = []member{memberFor(user)}
			a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) {
				t.Error("metadata/card opened device")
				return nil, errors.New("unexpected")
			}
			token := uploadMessage("音乐", "深夜曲目.WAV", "audio/wav", 0, 0, 1, uploadResult{UUID: "12345678-1234-4123-8123-123456789abc"})
			a.receive(serverEvent{User: user, Message: token, Timestamp: 1795003200000})
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			r, ok := tt.Find("音乐播放器 深夜曲目")
			if !ok || r.X < 0 || r.X+r.W > float32(width)+1 || !tt.HasText("音频时间 深夜曲目") {
				t.Fatal("uploaded music card", r, tt.Texts())
			}
			capturePrivateRound(t, tt, fmt.Sprintf("upload-music-%dx640", width))
		})
	}
}

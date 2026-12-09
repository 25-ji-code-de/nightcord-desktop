package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func attachmentFiles(t *testing.T, paths ...string) transfer.Data {
	t.Helper()
	d, err := transfer.FileData(paths...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func attachmentPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 3, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestAttachmentPasteAndRetry(t *testing.T) {
	for _, mode := range []string{"png-key", "png-menu", "files"} {
		t.Run(mode, func(t *testing.T) {
			server, _, _, path := uploadFixture(t, "")
			a := newDesktop()
			defer a.clearUpload()
			a.draft = "前😀选中后"
			tt := ui.NewTester(a.view, 760, 540)
			click(t, tt, "消息输入框")
			tt.Key(ui.Ctrl, ui.KeyHome)
			tt.Key(0, ui.KeyRight)
			tt.Key(0, ui.KeyRight)
			tt.Key(ui.Shift, ui.KeyRight)
			tt.Key(ui.Shift, ui.KeyRight)
			picture := attachmentPNG(t)
			if mode == "files" {
				tt.SetClipboardData(attachmentFiles(t, path, filepath.Join(t.TempDir(), "ignored.txt")))
			} else {
				tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, picture), transfer.Bytes(transfer.Text, []byte("do not insert")))))
			}
			if mode == "png-menu" {
				tt.Command("paste")
			} else {
				tt.Key(ui.Ctrl, ui.KeyV)
			}
			u := a.upload
			if u == nil || u.start != 2 || u.end != 4 || (a.draft != "前😀选中后" && a.draft != u.placeholderDraft) || !tt.Focused("消息输入框") {
				t.Fatalf("paste lost selection/draft/focus: upload=%+v draft=%q", u, a.draft)
			}
			// The normal test network denies production. Retry through a local TLS
			// service, retaining the actual clipboard snapshot and UI retry action.
			awaitPrivateUI(t, tt, func() bool { return !u.busy })
			if mode == "files" {
				if u.path != path || u.kind != "文件" {
					t.Fatal("file order/type", u.path, u.kind)
				}
			} else if !bytes.Equal(u.clipboardPNG, picture) || u.kind != "图片" {
				t.Fatal("lost clipboard image")
			}
			tt.SetClipboard("clipboard changed")
			u.client, u.base = server.Client(), server.URL
			click(t, tt, "重新上传")
			next := a.upload
			awaitPrivateUI(t, tt, func() bool { return !next.busy })
			// Retry deliberately captures the still-selected current draft.
			if next.result == "" || !next.inserted || a.draft != "前😀"+next.result+"后" || next.clipboardPNG != nil {
				t.Fatal("retry lost bytes/selection or retained image", a.draft, next.problem)
			}
		})
	}
}

func TestAttachmentTextPaste(t *testing.T) {
	for _, data := range []transfer.Data{
		transfer.TextData("https://example.org/夜"),
		transfer.New(transfer.NewItem(transfer.Bytes(transfer.HTML, []byte("<b>夜</b>")), transfer.Bytes(transfer.Text, []byte("夜")))),
		transfer.New(transfer.NewItem(transfer.Bytes(transfer.URIList, []byte("https://example.org/夜")), transfer.Bytes(transfer.Text, []byte("链接")))),
	} {
		a := newDesktop()
		a.draft = ""
		tt := ui.NewTester(a.view, 760, 540)
		click(t, tt, "消息输入框")
		tt.SetClipboardData(data)
		tt.Key(ui.Ctrl, ui.KeyV)
		want, _ := data.Read(transfer.Text)
		if a.draft != string(want) || a.upload != nil {
			t.Fatal("text became attachment", a.draft)
		}
	}
}

func TestAttachmentDropGuards(t *testing.T) {
	for _, mode := range []string{"chat", "busy", "result", "dm", "room-chat", "help", "login", "settings", "profile", "viewer", "drawer", "format", "hidden", "quit"} {
		t.Run(mode, func(t *testing.T) {
			a := newDesktop()
			defer a.clearUpload()
			a.draft = "保留草稿"
			switch mode {
			case "busy":
				a.newUpload("文件")
			case "result":
				u := a.newUpload("文件")
				u.busy = false
				u.result = "pending"
			case "dm", "room-chat", "help":
				a.panel = mode
			case "login":
				a.loginOpen = true
			case "settings":
				a.settingsOpen = true
			case "profile":
				a.profileOpen = true
			case "viewer":
				a.imageOpen = true
			case "drawer":
				a.drawerOpen = true
			case "format":
				a.formatOpen = true
			case "hidden":
				a.background.hidden = true
			case "quit":
				a.background.quitting = true
			}
			old := a.upload
			tt := ui.NewTester(a.view, 760, 540)
			path := filepath.Join(t.TempDir(), "first.PNG")
			if err := os.WriteFile(path, attachmentPNG(t), 0600); err != nil {
				t.Fatal(err)
			}
			taken := tt.DropFiles(400, 200, path, path+".ignored")
			if mode == "chat" {
				if !taken || a.upload == nil || a.upload.path != path || a.upload.kind != "图片" {
					t.Fatal("drop not received", taken, a.upload)
				}
				u := a.upload
				awaitPrivateUI(t, tt, func() bool { return !u.busy })
			} else if a.upload != old {
				t.Fatal("drop crossed guard", mode)
			}
			if a.draft != "保留草稿" {
				t.Fatal("drop edited draft before upload")
			}
		})
	}
}

func TestAttachmentPendingScopeAndBusyPaste(t *testing.T) {
	a := newDesktop()
	defer a.clearUpload()
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "消息输入框")
	u := a.newUpload("文件")
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, attachmentPNG(t)))))
	tt.Key(ui.Ctrl, ui.KeyV)
	if a.upload != u || !tt.HasText("请先完成或关闭当前附件上传。") {
		t.Fatal("busy paste replaced upload", tt.Texts())
	}
	a.clearUpload()
	a.attachmentInput = &attachmentInput{scope: "previous", data: attachmentFiles(t, filepath.Join(t.TempDir(), "previous.txt"))}
	tt.Frame()
	if a.attachmentInput != nil || a.upload != nil {
		t.Fatal("pending paste crossed scope")
	}
	a.attachmentInput = &attachmentInput{scope: a.activeScope}
	a.activateIdentity("sekai:new")
	if a.attachmentInput != nil {
		t.Fatal("identity retained clipboard")
	}
}

func TestAttachmentClipboardCleanup(t *testing.T) {
	for _, stage := range []string{"", "/v2/upload/init", "/signed", "/v2/upload/complete", "invalid"} {
		t.Run(stage, func(t *testing.T) {
			tmp := t.TempDir()
			t.Setenv("TMPDIR", tmp)
			t.Setenv("TMP", tmp)
			t.Setenv("TEMP", tmp)
			server, arrived, release, _ := uploadFixture(t, stage)
			picture := attachmentPNG(t)
			if stage == "invalid" {
				picture = []byte("invalid PNG")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() {
				token, err := uploadAttachmentSource(ctx, server.Client(), server.URL, "ignored.png", "图片", "", picture, nil)
				part, end := sekaiAt(token)
				if stage == "" && (end != len(token) || part.kind != "image" || part.desc["w"] != "3" || part.desc["h"] != "2" || part.desc["name"] != "粘贴的图片.png") {
					done <- fmt.Errorf("image token: %s", token)
					return
				}
				done <- err
			}()
			if strings.HasPrefix(stage, "/") {
				select {
				case <-arrived:
				case <-time.After(5 * time.Second):
					t.Fatal("upload did not reach stage")
				}
				files, _ := filepath.Glob(filepath.Join(tmp, "nightcord-paste-*", "*.png"))
				if len(files) != 1 {
					t.Fatal("no temporary PNG", files)
				}
				cancel()
				close(release)
			}
			select {
			case err := <-done:
				if (err != nil) != (stage != "") {
					t.Fatal("unexpected upload result", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("cancel left worker running")
			}
			dirs, _ := filepath.Glob(filepath.Join(tmp, "nightcord-paste-*"))
			if len(dirs) != 0 {
				t.Fatal("temporary image leaked", dirs)
			}
		})
	}
}

func TestAttachmentDropMotion(t *testing.T) {
	for _, width := range []int{320, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			over := false
			tt := ui.NewTester(func(c *ui.Context) {
				a.view(c)
				a.attachmentDropOverlay(c, ui.Box(c.Key("motion-fixture")), over)
			}, width, 640)
			over = true
			tt.Frame()
			tt.Advance(250 * time.Millisecond)
			tt.Frame()
			r, ok := tt.Find("附件拖入遮罩")
			if !ok || r.X != 0 || r.Y != 0 || r.W != float32(width) || r.H != 640 {
				t.Fatal("overlay geometry", r)
			}
			up, _ := tt.Find("附件拖入提示")
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			down, _ := tt.Find("附件拖入提示")
			// CSS ease(.5) differs in ascent and descent; this catches reversed easing.
			if math.Abs(float64(down.Y-up.Y)-6.04806) > .1 {
				t.Fatal("bounce timing", up, down)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("attachment-drop-%d", width))
			over = false
			tt.Frame()
			tt.Advance(100 * time.Millisecond)
			if !tt.HasText("释放文件以上传") {
				t.Fatal("fade removed overlay immediately")
			}
			tt.Advance(150 * time.Millisecond)
			if tt.HasText("释放文件以上传") {
				t.Fatal("fade never ended")
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			over = true
			tt.Frame()
			first := bytes.Clone(tt.Image().Pix)
			tt.Advance(time.Second)
			if !bytes.Equal(first, tt.Image().Pix) {
				t.Fatal("reduced motion bounced")
			}
			over = false
			tt.Frame()
			if tt.HasText("释放文件以上传") {
				t.Fatal("reduced motion faded")
			}
		})
	}
}

// Verify the payload itself, not only the upload result or temporary path.
func TestAttachmentClipboardPayload(t *testing.T) {
	picture := attachmentPNG(t)
	var server *httptest.Server
	server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/upload/init":
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			if body["name"] != "粘贴的图片.png" || body["type"] != "image/png" || body["kind"] != "image" || body["w"] != float64(3) || body["h"] != float64(2) {
				t.Error("incorrect clipboard metadata", body)
			}
			json.NewEncoder(w).Encode(map[string]any{"upload": map[string]string{"url": server.URL + "/signed"}, "complete_token": "complete"})
		case "/signed":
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
			got, err := io.ReadAll(f)
			if err != nil || !bytes.Equal(got, picture) || header.Filename != "粘贴的图片.png" {
				t.Error("clipboard payload changed", err)
			}
			w.WriteHeader(204)
		case "/v2/upload/complete":
			json.NewEncoder(w).Encode(map[string]string{"uuid": "12345678-1234-4123-8123-123456789abc"})
		default:
			t.Error("unexpected request", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	if _, err := uploadAttachmentSource(context.Background(), server.Client(), server.URL, "", "图片", "", picture, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAttachmentClipboardFormatNegotiation(t *testing.T) {
	a := newDesktop()
	defer a.clearUpload()
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "消息输入框")
	path := filepath.Join(t.TempDir(), "first.mp3")
	if err := os.WriteFile(path, []byte("local file"), 0600); err != nil {
		t.Fatal(err)
	}
	files, _ := attachmentFiles(t, path).Read(transfer.FileList)
	reads := 0
	tt.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.FileList, files),
		transfer.Lazy(transfer.PNG, func() ([]byte, error) { reads++; return attachmentPNG(t), nil }),
	)))
	tt.Key(ui.Ctrl, ui.KeyV)
	u := a.upload
	if u == nil || u.path != path || u.kind != "音乐" || reads != 0 {
		t.Fatal("did not prefer local file", u, reads)
	}
	awaitPrivateUI(t, tt, func() bool { return !u.busy })
	a.clearUpload()
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Lazy(transfer.PNG, func() ([]byte, error) { return nil, fmt.Errorf("clipboard owner gone") }))))
	tt.Key(ui.Ctrl, ui.KeyV)
	if a.upload != nil || !tt.HasText("无法读取粘贴的附件，图片最大支持 64 MiB。") {
		t.Fatal("clipboard read failure", tt.Texts())
	}
}

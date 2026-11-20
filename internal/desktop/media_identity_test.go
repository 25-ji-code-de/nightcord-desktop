package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func testMediaPNG() []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 240, 120))
	for y := 0; y < 120; y++ {
		for x := 0; x < 240; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x), uint8(y * 2), 180, 255})
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, img)
	return out.Bytes()
}

func TestMediaCacheProcess(t *testing.T) {
	url := os.Getenv("NIGHTCORD_TEST_MEDIA_URL")
	if url == "" {
		t.Skip("subprocess cache reader")
	}
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		src, err := netimage.Load(nil, url)
		if err != nil {
			t.Fatal(err)
		}
		if src != nil {
			w, h := ui.ImageSize(src)
			if w != 240 || h != 120 {
				t.Fatalf("cached image size: %v %v", w, h)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("image load timed out")
}

func TestMediaDiskCacheSurvivesRestartOffline(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(testMediaPNG())
	}))
	t.Cleanup(server.Close)
	cache := t.TempDir()
	read := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestMediaCacheProcess$")
		cmd.Env = append(os.Environ(), "LOCALAPPDATA="+cache, "XDG_CACHE_HOME="+cache, "NIGHTCORD_TEST_MEDIA_URL="+server.URL+"/sticker.png")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cache reader: %s %v", output, err)
		}
	}
	read()
	if requests.Load() != 1 {
		t.Fatalf("first download count %d", requests.Load())
	}
	files, err := os.ReadDir(filepath.Join(cache, "mygo-netimage"))
	if err != nil || len(files) < 2 {
		t.Fatalf("missing disk cache: %v", err)
	}
	server.Close()
	read()
	if requests.Load() != 1 {
		t.Fatal("restart downloaded the image again")
	}
}

func TestStickerCatalogFallbackAndOffline(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.URL.Path == "/gateway" {
			http.Error(w, "offline", 502)
			return
		}
		_, _ = w.Write([]byte(`{"miku":{"Hello大好き":"hello"}}`))
	}))
	dir := t.TempDir()
	endpoints := []string{server.URL + "/gateway", server.URL + "/direct"}
	items, err := loadStickerCatalog(dir, endpoints, server.Client())
	if err != nil || len(items) != 1 {
		t.Fatalf("catalog %v %v", items, err)
	}
	if !strings.Contains(items[0].url, "/miku/Hello") || !strings.Contains(items[0].search, "hello") {
		t.Fatal("case or search metadata lost")
	}
	server.Close()
	items, err = loadStickerCatalog(dir, endpoints, server.Client())
	if err != nil || len(items) != 1 || requests.Load() != 2 {
		t.Fatal("catalog was not reusable offline")
	}
	a := newDesktop()
	a.stickers = items
	a.completion = completionState{kind: "sticker", query: "miku_hello"}
	if len(a.completionOptions()) != 1 {
		t.Fatal("category plus pinyin search failed")
	}
}

func TestStickerInlineSizingAndCopy(t *testing.T) {
	src, err := ui.DecodeImage(testMediaPNG())
	if err != nil {
		t.Fatal(err)
	}
	if w, h := stickerSize(src, true, false); w != 120 || h != 60 {
		t.Fatalf("single distorted: %v %v", w, h)
	}
	if w, h := stickerSize(src, false, false); w != 120 || h != 60 {
		t.Fatalf("inline distorted: %v %v", w, h)
	}
	p := sekaiParts("[MiKu_Hello世界]")[0]
	if got := stampResource(p); !strings.Contains(got, "/miku/Hello") {
		t.Fatal(got)
	}
	a := newDesktop()
	body := "开始 [stamp0042] 中间 :joy: 结束"
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, body) }, 640, 180)
	click(t, tt, body)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != body {
		t.Fatalf("media copy lost source: %q", tt.Clipboard())
	}
}

func TestFullEmojiCatalogGraphemes(t *testing.T) {
	if len(emojis) < 2300 {
		t.Fatal("incomplete catalog")
	}
	a := newDesktop()
	body := ":JoY: 😂 🇯🇵 👩‍💻 👋🏻 :missing:"
	r := a.renderMessage(body)
	if len(r.objects) < 4 || r.selectedText(0, len(r.originals)) != body {
		t.Fatalf("Unicode or copy mapping: %+v", r)
	}
	if r.objects[0].url != r.objects[2].url {
		t.Fatal("shortcode/unicode mismatch")
	}
}

func TestRichEmojiCopyKeepsSource(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, "前文 **表情 :joy:** 后文") }, 600, 100)
	tt.ClickAt(12, 10)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "前文 表情 :joy: 后文" {
		t.Fatalf("rich copy: %q", got)
	}
}

func TestVerifiedBadgeAndMentionAlignment(t *testing.T) {
	a := newDesktop()
	long := memberFor(serverUser{ID: "account:long", Name: "这是一个很长很长的昵称需要省略", Username: "long_username", Authenticated: true})
	a.members = append(a.members, long)
	offline := memberFor(serverUser{ID: "guest:1234567890", Name: "离线成员"})
	a.messages = append(a.messages, message{id: 99, author: offline, body: "历史消息"})
	groups := a.mentionGroups("")
	if len(groups) != 4 || groups[3].members[0].member.id != offline.id {
		t.Fatal("offline member grouping missing")
	}
	for _, c := range a.mentionCandidates() {
		if c.member.id == long.id && c.detail != "账号 · @long_username" {
			t.Fatal(c.detail)
		}
	}
	a.mentionPicker = true
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	name, _ := tt.Find("提及名称 " + long.id)
	detail, _ := tt.Find("提及身份 " + long.id)
	status, _ := tt.Find("提及状态 " + long.id)
	if name.X != detail.X || name.W <= 0 || status.W != 8 || name.X+name.W > status.X {
		t.Fatalf("identity/status alignment: %v %v %v", name, detail, status)
	}
	click(t, tt, "筛选成员")
	tt.Type("离线成员")
	tt.Key(0, ui.KeyEnter)
	if a.draft != "@离线成员 " || a.draftMentions["离线成员"] != offline.id || !tt.Focused("消息输入框") {
		t.Fatalf("offline insert: %q", a.draft)
	}
	for _, authenticated := range []bool{false, true} {
		view := ui.NewTester(func(c *ui.Context) {
			verifiedBadge(c, serverUser{ID: "account:fake", Name: "SEKAI Pass", Authenticated: authenticated})
		}, 60, 40)
		_, exists := view.Find("身份已由 SEKAI Pass 验证")
		if exists != authenticated {
			t.Fatal("badge guessed authentication")
		}
	}
}

func TestMentionPickerKeyboardAndProfileMetadata(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "提及成员")
	if !tt.Focused("筛选成员") {
		t.Fatal("picker did not focus search")
	}
	tt.Key(0, ui.KeyDown)
	if !tt.Focused("提及 everyone") {
		t.Fatal("down did not focus first member")
	}
	tt.Key(0, ui.KeyEnd)
	tt.Key(0, ui.KeyHome)
	if !tt.Focused("提及 everyone") {
		t.Fatal("home did not restore first member")
	}
	tt.Key(0, ui.KeyEscape)
	if a.mentionPicker || !tt.Focused("消息输入框") {
		t.Fatal("escape did not close picker")
	}
	a.receive(serverEvent{User: serverUser{ID: "account:verified", Authenticated: true, Username: "verified"}, Name: "账号", Message: "你好", Timestamp: 123456})
	if !a.messages[len(a.messages)-1].author.profile.Authenticated {
		t.Fatal("fallback display name lost verified metadata")
	}
}

func TestMediaDownloadFailureKeepsLiteralText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) }))
	defer server.Close()
	url := server.URL + "/missing.png"
	deadline := time.Now().Add(3 * time.Second)
	for {
		_, err := netimage.Load(nil, url)
		if err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing image did not fail")
		}
		time.Sleep(10 * time.Millisecond)
	}
	a := newDesktop()
	body := "[sticker:" + url + "]"
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, body) }, 500, 180)
	if !tt.HasText(body) {
		t.Fatal("failed sticker became an empty shell")
	}
}

func TestMediaReferenceSnapshots(t *testing.T) {
	dir := os.Getenv("NIGHTCORD_SNAPSHOTS")
	if dir == "" {
		t.Skip("explicit screenshots")
	}
	fixtures := filepath.Join(dir, "..", "fixtures")
	raw, err := os.ReadFile(filepath.Join(fixtures, "resources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resources map[string]string
	if err = json.Unmarshal(raw, &resources); err != nil {
		t.Fatal(err)
	}
	netimage.SetClient(&http.Client{Transport: fixtureMediaTransport{dir: fixtures, resources: resources}})
	t.Cleanup(func() { netimage.SetClient(mediaClient) })
	for url := range resources {
		netimage.Forget(url)
		deadline := time.Now().Add(3 * time.Second)
		for {
			src, err := netimage.Load(nil, url)
			if err != nil {
				t.Fatal(err)
			}
			if src != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("fixture load timed out")
			}
			time.Sleep(10 * time.Millisecond)
		}
		for {
			src, err := netimage.Load(nil, url, netimage.Options{MaxSide: 256})
			if err != nil {
				t.Fatal(err)
			}
			if src != nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("thumbnail load timed out")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	for _, width := range []int{1200, 900, 760} {
		height := 780
		if width == 760 {
			height = 540
		}
		a := newDesktop()
		a.mentionPicker = true
		for i := range a.members {
			a.members[i].profile = serverUser{ID: a.members[i].id, Name: a.members[i].name, Authenticated: i == 1, Username: []string{"", "yuki", "", ""}[i]}
		}
		if width == 760 {
			a.drawerOpen = true
		}
		tt := ui.NewTester(a.view, width, height)
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		saveReferenceImage(t, dir, fmt.Sprintf("mention-picker-%d", width), tt.Image())
		metrics := map[string]ui.Rect{}
		for _, label := range []string{"提及成员标题", "筛选成员", "所有人", "AI 助手", "在线成员", "提及 everyone", "提及 汤川唯", "提及 雪", "提及名称 everyone", "提及身份 everyone", "提及状态 yuki"} {
			if r, ok := tt.Find(label); ok {
				metrics[label] = r
			}
		}
		data, _ := json.MarshalIndent(metrics, "", "  ")
		_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("mention-picker-%d.json", width)), data, 0600)
		a.mentionPicker = false
		a.drawerOpen = false
		a.messages = nil
		for i, body := range []string{"表情 :joy: :heart: 😂 ❤️", "[stamp0042]", "开始 [stamp0042] 中间 [sticker:https://native-fixture.invalid/wide.png] 结束", "[miku_Hello]", "粗体 **表情 :joy:** 结束"} {
			a.messages = append(a.messages, message{id: i + 1, author: a.members[1], body: body, when: fmt.Sprintf("周三 15:0%d:00", i), date: "2026-11-18"})
		}
		a.list = ui.ListState{}
		tt = ui.NewTester(a.view, width, height)
		tt.Frame()
		tt.Frame()
		a.list.ScrollToEnd()
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		saveReferenceImage(t, dir, fmt.Sprintf("media-badges-%d", width), tt.Image())
		a.stickers, _ = parseStickerCatalog([]byte(`{"miku":{"Hello":"hello"}}`))
		a.draft = "[]"
		a.completion = completionState{kind: "sticker", end: 1}
		a.completionText = a.draft
		a.completionStart = 1
		a.completionEnd = 1
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		saveReferenceImage(t, dir, fmt.Sprintf("sticker-picker-%d", width), tt.Image())
	}
}

type fixtureMediaTransport struct {
	dir       string
	resources map[string]string
}

func TestLiveMediaResources(t *testing.T) {
	if os.Getenv("NIGHTCORD_LIVE_MEDIA") != "1" {
		t.Skip("explicit read-only CDN check")
	}
	client := &http.Client{Timeout: 20 * time.Second}
	items, err := loadStickerCatalog(t.TempDir(), []string{"https://api.nightcord.de5.net/sekai/stickers/autocomplete.json", "https://sticker.nightcord.de5.net/autocomplete.json"}, client)
	if err != nil {
		t.Fatal(err)
	}
	sources := []string{items[0].url, emojiNames["joy"].url}
	for _, source := range sources {
		res, err := client.Get(source)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
		res.Body.Close()
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %d %v", source, res.StatusCode, err)
		}
		if _, err = ui.DecodeImage(data); err != nil {
			t.Fatal(err)
		}
		t.Logf("GET %s: %d bytes, %s", source, len(data), res.Header.Get("Cache-Control"))
	}
	t.Logf("Live sticker catalog: %d entries", len(items))
}

func (f fixtureMediaTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	name := f.resources[r.URL.String()]
	// PathEscape leaves ampersands unescaped while encodeURIComponent escapes them.
	if name == "" {
		name = f.resources[strings.ReplaceAll(r.URL.String(), "&", "%26")]
	}
	if name == "" {
		return nil, fmt.Errorf("missing media fixture: %s", r.URL)
	}
	body, err := os.ReadFile(filepath.Join(f.dir, name))
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"image/png"}, "Cache-Control": []string{"no-store"}}, Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
}

package desktop

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type avatarFixtureTransport struct {
	data            []byte
	old             chan struct{}
	calls, finished *atomic.Int32
}

func (f avatarFixtureTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	// Other fixtures may still have queued public thumbnails in netimage's shared workers.
	// Reject those locally without counting them as this avatar's request.
	if r.URL.Hostname() != "profile.fixture.invalid" {
		return &http.Response{StatusCode: 404, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Referer") != "" {
		return nil, fmt.Errorf("avatar fixture received credentials or referrer")
	}
	if f.calls != nil {
		f.calls.Add(1)
	}
	code := 200
	data := f.data
	if strings.Contains(r.URL.Path, "old") && f.old != nil {
		select {
		case <-f.old:
		case <-r.Context().Done():
			return nil, r.Context().Err()
		}
	}
	if !strings.HasSuffix(r.URL.Path, "current.png") {
		code = 404
		data = nil
	}
	if f.finished != nil {
		f.finished.Add(1)
	}
	return &http.Response{StatusCode: code, Header: http.Header{"Content-Type": []string{"image/png"}, "Cache-Control": []string{"no-store"}}, Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
}
func TestProfileAvatarPolicyAndErrorFallback(t *testing.T) {
	for _, tc := range []struct {
		url string
		ok  bool
	}{
		{"https://profile.fixture.invalid/current.png", true}, {"  https://profile.fixture.invalid/a%20b.png?size=64#portrait  ", true},
		{"https://person:secret@profile.fixture.invalid/a.png", false}, {"https://person@profile.fixture.invalid/a.png", false},
		{"http://profile.fixture.invalid/a.png", false}, {"//profile.fixture.invalid/a.png", false}, {"javascript:alert(1)", false}, {"data:image/png;base64,AA==", false}, {"https:///a.png", false}, {"https://", false}, {"https://bad host/a.png", false}, {"https://profile.fixture.invalid/\nsecret", false},
	} {
		if got := safeAvatarURL(tc.url); (got != "") != tc.ok {
			t.Fatal("avatar URL policy", tc.url, got)
		}
	}
	imageTestCache(t)
	var calls atomic.Int32
	netimage.SetClient(&http.Client{Transport: avatarFixtureTransport{data: testMediaPNG(), calls: &calls}})
	defer netimage.SetClient(mediaClient)
	a := newDesktop()
	m := memberFor(serverUser{ID: "peer", Name: "雪", AvatarURL: "https://secret:token@profile.fixture.invalid/forbidden.png"})
	tt := ui.NewTester(func(c *ui.Context) { a.avatarText(c, m, 64, 24) }, 100, 100)
	if !tt.HasText("文字头像 雪") || calls.Load() != 0 {
		t.Fatal("credential-bearing avatar fetched")
	}
	m.profile.AvatarURL = "https://profile.fixture.invalid/missing-policy.png"
	tt.Frame()
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("文字头像 雪") })
	if calls.Load() != 1 {
		t.Fatal("error fallback did not load fixture", calls.Load())
	}
	m.profile.AvatarURL = "https://profile.fixture.invalid/current.png"
	tt.Frame()
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("图片头像 雪") })
	if calls.Load() != 2 {
		t.Fatal("profile replacement not loaded")
	}
}
func TestProfileAvatarSupersededFailure(t *testing.T) {
	imageTestCache(t)
	release := make(chan struct{})
	defer close(release)
	var calls, finished atomic.Int32
	netimage.SetClient(&http.Client{Transport: avatarFixtureTransport{data: testMediaPNG(), old: release, calls: &calls, finished: &finished}})
	defer netimage.SetClient(mediaClient)
	a := newDesktop()
	m := memberFor(serverUser{ID: "peer", Name: "雪", AvatarURL: "https://profile.fixture.invalid/old.png"})
	tt := ui.NewTester(func(c *ui.Context) { a.avatarText(c, m, 64, 24) }, 100, 100)
	awaitPrivateUI(t, tt, func() bool { return calls.Load() > 0 })
	m.profile.AvatarURL = "https://profile.fixture.invalid/latest/current.png"
	tt.Frame()
	awaitPrivateUI(t, tt, func() bool { return tt.HasText("图片头像 雪") })
	release <- struct{}{}
	awaitPrivateUI(t, tt, func() bool { return finished.Load() == 2 })
	tt.Advance(100 * time.Millisecond)
	if !tt.HasText("图片头像 雪") || tt.HasText("文字头像 雪") {
		t.Fatal("old failure replaced fresh avatar")
	}
}
func TestProfileAvatarMainCapture(t *testing.T) {
	imageTestCache(t)
	data := testMediaPNG()
	netimage.SetClient(&http.Client{Transport: avatarFixtureTransport{data: data}})
	defer netimage.SetClient(mediaClient)
	if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "avatar-fixture.png"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"photo", "failed", "invalid"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := profileFixture("peer")
				u := "https://profile.fixture.invalid/capture/current.png"
				if state == "failed" {
					u = "https://profile.fixture.invalid/capture/missing.png"
				}
				if state == "invalid" {
					u = "https://person:secret@profile.fixture.invalid/capture/current.png"
				}
				a.members[1].profile.AvatarURL = u
				a.showProfile(a.members[1], false)
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				label := "文字头像 雪"
				if state == "photo" {
					label = "图片头像 雪"
				}
				awaitPrivateUI(t, tt, func() bool { return tt.HasText(label) })
				tt.Move(float32(width-1), 0)
				capturePrivateRound(t, tt, fmt.Sprintf("profile-avatar-%s-%d", state, width))
			})
		}
	}
}
func TestProfileRefreshPendingDMPreservesBinding(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	binding := a.pass
	before := binding.profile
	a.accountProfile = serverUser{ID: binding.profile.ID, Name: "更新后的昵称", Bio: "新的签名", Authenticated: true}
	item := &dmOutgoing{conversation: a.dm.selected, draft: dmDraft{ClientID: "pending", Kind: "text", Text: "尚未发送", WireText: "尚未发送"}, problem: "等待重试"}
	tt := ui.NewTester(func(c *ui.Context) { a.dmOutgoingRow(c, item) }, 760, 200)
	if !tt.HasText("更新后的昵称") || !tt.HasText("文字头像 更新后的昵称") || a.pass != binding || binding.profile != before {
		t.Fatal("pending display or immutable auth binding changed")
	}
	a.accountProfile.ID = "sekai:unrelated"
	tt.Frame()
	if tt.HasText("更新后的昵称") || !tt.HasText(before.DisplayName) {
		t.Fatal("stale account presentation leaked")
	}
}
func TestProfileRefreshManagedMentionClassification(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	binding := a.pass
	before := binding.profile
	a.accountProfile = serverUser{ID: binding.profile.ID, Name: "新昵称", Authenticated: true}
	for _, tc := range []struct {
		body    string
		mention bool
	}{{"@新昵称 看这里", true}, {"@" + before.DisplayName + " 旧称", false}, {"<$SEKAI:Mention:type=user;display=旧称:" + binding.profile.ID + ">", true}} {
		m := message{author: member{id: "sekai:peer"}, body: tc.body}
		got := a.messageAlertReasons(m)
		if strings.Contains(strings.Join(got, ","), "mention") != tc.mention {
			t.Fatal("current display-name classification", tc, got)
		}
	}
	if a.pass != binding || binding.profile != before {
		t.Fatal("presentation mutated auth")
	}
}

func TestProfileRefreshDMMessageAvatar(t *testing.T) {
	imageTestCache(t)
	netimage.SetClient(&http.Client{Transport: avatarFixtureTransport{data: testMediaPNG()}})
	defer netimage.SetClient(mediaClient)
	for _, own := range []bool{false, true} {
		t.Run(fmt.Sprint(own), func(t *testing.T) {
			a := mainDMFixture()
			defer a.closeAccountFeatures()
			peer := &a.dm.conversations[0].Peer
			peer.AvatarURL = "https://profile.fixture.invalid/dm/current.png"
			peer.DisplayName = "成员新名字"
			a.accountProfile = serverUser{ID: a.pass.profile.ID, Name: "本人新名字", AvatarURL: "https://profile.fixture.invalid/dm/current.png", Authenticated: true}
			m := a.dm.messages[0]
			name := "成员新名字"
			if own {
				m = a.dm.messages[1]
				name = "本人新名字"
			}
			tt := ui.NewTester(func(c *ui.Context) { a.mainDMMessageRow(c, m, nil, "旧名字", own, true, func() {}, func() {}) }, 760, 200)
			awaitPrivateUI(t, tt, func() bool { return tt.HasText("图片头像 " + name) })
			if tt.HasText("旧名字") || !tt.HasText(name) {
				t.Fatal("message did not resolve current profile")
			}
		})
	}
}

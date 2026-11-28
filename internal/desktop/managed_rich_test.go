package desktop

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const managedRichText = "**一起创作** · <$SEKAI:Mention:type=user;name=雪:sekai:peer>\n> 保留引用\n普通文字 ||秘密||\n<$SEKAI:Code:lang=go;collapse=true:fmt.Println(1)>"

func TestManagedRichBodyKeepsPrivateActionsInRoom(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	a.managedChat.messages[0].Text = "<$SEKAI:Format:color=FF0000:原始消息>"
	body := managedRichText + "\n<$SEKAI:Reply::1>"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.pollPrivateJumps(c)
		ui.Column(c).Fill().Children(func() { a.privateMessageBody(c, dmMessage{Seq: 2, Kind: "text", Text: body}, true) })
	}, 760, 640)
	for _, label := range []string{"一起创作", "引用块", "显示剧透", "展开代码", "引用消息 1", "雪: 原始消息"} {
		if !tt.HasText(label) {
			t.Fatal("missing rendered content", label, tt.Texts())
		}
	}
	if a.messageScope != nil {
		t.Fatal("build scope escaped")
	}
	publicDraft := a.draft
	click(t, tt, "提及 sekai:peer")
	if !a.profileOpen || a.profile.id != "sekai:peer" || !a.profile.profile.Authenticated {
		t.Fatal("mention did not resolve managed roster")
	}
	a.profileOpen = false
	click(t, tt, "引用消息 1")
	if a.managedChat.jump.highlight != 1 || a.highlightID != 0 || a.draft != publicDraft {
		t.Fatal("quote used public history/draft")
	}
	click(t, tt, "显示剧透")
	click(t, tt, "展开代码")
	if !tt.HasText("隐藏剧透") || !tt.HasText("收起代码") {
		t.Fatal("rich controls did not activate")
	}
	a.managedChat.room.ID = "r_22222222222222222222222222222222"
	tt.Frame()
	if !tt.HasText("显示剧透") || !tt.HasText("展开代码") {
		t.Fatal("reveals crossed room boundary")
	}
	body = "<$SEKAI:Mention:type=ai;name=Nako:ai:nako>"
	tt.Frame()
	click(t, tt, "提及 ai:nako")
	if a.draft != publicDraft || a.managedDraft().Text != body+" " {
		t.Fatal("AI mention wrote wrong draft", a.managedDraft().Text)
	}
	// Stale actions cannot target a different account or room.
	scope := &messageRenderScope{auth: a.pass, room: a.managedChat.room.ID}
	a.managedChat.room.ID = "r_33333333333333333333333333333333"
	a.openMessageImage(scope, "http://127.0.0.1/stale")
	if a.imageOpen {
		t.Fatal("stale image opened")
	}
	a.startScopedAttachmentAudio("http://127.0.0.1/stale", 1, 1, scope)
	if a.attachmentAudio != nil {
		t.Fatal("stale audio started")
	}
}

func TestManagedRichImagesAreEphemeral(t *testing.T) {
	root := imageTestCache(t)
	data := animatedFixture(t, "gif")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		w.Write(data)
	}))
	defer server.Close()
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	body := fmt.Sprintf("<$SEKAI:Image:w=100;h=100:%s/private.gif>", server.URL)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.beginImageMediaFrame(c)
		ui.Column(c).Fill().Children(func() { a.privateMessageBody(c, dmMessage{Seq: 2, Text: body}, true) })
		a.imageDialog(c)
	}, 760, 640)
	waitForImage(t, tt, "消息中的图片")
	name := imageCacheName(server.URL + "/private.gif")
	if _, err := os.Stat(filepath.Join(root, "nightcord-desktop", "images", name)); !os.IsNotExist(err) {
		t.Fatal("private attachment persisted", err)
	}
	click(t, tt, "预览图片")
	if a.imageView.source != "room-chat" || a.imageView.auth != a.pass || a.imageView.id != a.managedChat.room.ID {
		t.Fatal("viewer lost private scope")
	}
	waitForImage(t, tt, "查看中的图片")
	if _, err := os.Stat(filepath.Join(root, "nightcord-desktop", "images", name)); !os.IsNotExist(err) {
		t.Fatal("private original persisted", err)
	}
	a.failManaged(&roomsError{Code: "not_found"})
	if a.imageOpen || a.imageURL != "" || len(a.imageMedia) != 0 {
		t.Fatal("revocation retained private media")
	}
}

func TestManagedRichAudioFakeDeviceScopeAndCleanup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
	defer server.Close()
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	device := &testAudioDevice{state: audioPosition{duration: time.Minute}}
	a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) { return device, nil }
	body := fmt.Sprintf("<$SEKAI:Files:name=record.wav;type=audio/wav:%s/record.wav>", server.URL)
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.pollAttachmentAudio(c)
		ui.Column(c).Fill().Children(func() { a.privateMessageBody(c, dmMessage{Seq: 2, Text: body}, true) })
	}, 760, 320)
	click(t, tt, "播放音频 record.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
	p := a.attachmentAudio
	if p.scope == nil || p.scope.auth != a.pass || p.scope.room != a.managedChat.room.ID || p.scope.seq != 2 {
		t.Fatal("audio scope missing")
	}
	a.managedChat.room.ID = "r_44444444444444444444444444444444"
	tt.Frame()
	if a.attachmentAudio != nil {
		t.Fatal("audio crossed room boundary")
	}
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		t.Fatal("audio worker did not stop")
	}
	device.mu.Lock()
	closed := device.closed
	device.mu.Unlock()
	if !closed {
		t.Fatal("fake device not released")
	}
}

func TestManagedRichMentionAndSourceMenu(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	for _, tc := range []struct {
		text string
		want bool
	}{
		{"<$SEKAI:Mention:type=user;name=K:sekai:self>", true},
		{"<$SEKAI:Mention:type=all:everyone>", true},
		{"<$SEKAI:Mention:type=user;name=K:sekai:other>", false},
		{"`<$SEKAI:Mention:type=user;name=K:sekai:self>`", false},
		{"<$SEKAI:Reply::1>", false},
	} {
		if a.managedMessageMentioned(tc.text) != tc.want {
			t.Fatal("mention classification", tc)
		}
	}
	a.managedChat.messages[0].Text = "<$SEKAI:Format:color=FF0000:文本>"
	tt := ui.NewTester(a.view, 760, 640)
	row, _ := tt.Find("用户房消息 1")
	tt.RightClickAt(row.X+5, row.Y+5)
	if err := tt.ChooseMenuItem("复制文本"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "文本" {
		t.Fatal("copy retained token", tt.Clipboard())
	}
	tt.RightClickAt(row.X+5, row.Y+5)
	if err := tt.ChooseMenuItem("复制消息源码"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != a.managedChat.messages[0].Text {
		t.Fatal("copy source changed token")
	}
	click(t, tt, "消息发送者 1")
	if !a.profileOpen || a.profile.id != "sekai:peer" {
		t.Fatal("name did not open sender profile")
	}
}

func TestManagedRichScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			a.managedChat.messages[0].Text = managedRichText
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Advance(200 * time.Millisecond)
			for _, label := range []string{"用户房消息头 1", "消息发送者 1", "用户房消息正文 1", "引用块", "展开代码", "fmt.Println(1)"} {
				if r, ok := tt.Find(label); ok {
					t.Log(label, r)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("managed-rich-%d", width))
			click(t, tt, "显示剧透")
			click(t, tt, "展开代码")
			tt.Advance(200 * time.Millisecond)
			capturePrivateRound(t, tt, fmt.Sprintf("managed-rich-expanded-%d", width))
		})
	}
}

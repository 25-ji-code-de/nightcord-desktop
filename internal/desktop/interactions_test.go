package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestEmojiCompletionAndSend(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "消息输入框")
	tt.Type("新曲 ::joy")
	if a.completion.kind != "emoji" {
		t.Fatalf(":: did not open picker: %+v", a.completion)
	}
	click(t, tt, "表情 :joy:")
	if a.draft != "新曲 :joy: " || !tt.Focused("消息输入框") {
		t.Fatalf("insert/focus: %q", a.draft)
	}
	tt.Type("😂 @")
	click(t, tt, "补全 everyone")
	tt.Type("完成")
	n := len(a.messages)
	tt.Key(0, ui.KeyEnter)
	if len(a.messages) != n+1 || readableMessage(a.messages[n].body) != "新曲 :joy: 😂 @everyone 完成" || !a.messages[n].everyone || a.draft != "" {
		t.Fatalf("send: %#v", a.messages[n:])
	}
	if !a.list.AtEnd() {
		t.Fatal("new message not visible")
	}
	tt.Type("::heart")
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyUp)
	tt.Key(0, ui.KeyEnter)
	if a.draft != ":heart: " || len(a.messages) != n+1 {
		t.Fatalf("Enter should insert, not send: %q", a.draft)
	}
	tt.Type("::")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.completion.kind != "" {
		t.Fatal("Escape reopened picker")
	}
}

func TestMentionCaretKeyboardAndIDs(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "收起成员列表")
	click(t, tt, "消息输入框")
	tt.Type("前文 后文")
	for i := 0; i < 2; i++ {
		tt.Key(0, ui.KeyLeft)
	}
	tt.Type("@")
	tt.Type("雪")
	if a.completion.kind != "mention" {
		t.Fatal("mention not opened with sidebar collapsed")
	}
	tt.Key(0, ui.KeyTab)
	if a.draft != "前文 @雪 后文" {
		t.Fatalf("caret insertion damaged suffix: %q", a.draft)
	}
	tt.Type("追记 ")
	if a.draft != "前文 @雪 追记 后文" {
		t.Fatalf("caret not restored: %q", a.draft)
	}
	tt.Key(0, ui.KeyEnter)
	m := a.messages[len(a.messages)-1]
	if !reflect.DeepEqual(m.mentions, []string{"yuki"}) {
		t.Fatalf("recipient not bound to ID: %#v", m)
	}
	a.members[1].name = "新昵称"
	if m.mentions[0] != "yuki" {
		t.Fatal("rename lost recipient")
	}
	tt.Type("@Na")
	tt.Key(0, ui.KeyEnter)
	if a.draft != "@Nako " {
		t.Fatalf("AI completion: %q", a.draft)
	}
	tt.Key(0, ui.KeyEnter)
	if !reflect.DeepEqual(a.messages[len(a.messages)-1].mentions, []string{"nako"}) {
		t.Fatal("AI ID missing")
	}
	tt.Type("name@example.com")
	if a.completion.kind != "" {
		t.Fatal("email opened completion")
	}
}

func TestProfileAndVoiceControls(t *testing.T) {
	a := newDesktop()
	a.members[1].profile.Bio = "正在听新曲。"
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "查看资料 雪")
	if !a.profileOpen || !tt.HasText("正在听新曲。") {
		t.Fatal("profile missing")
	}
	click(t, tt, "访客身份")
	click(t, tt, "资料卡提及")
	if a.profileOpen || a.draft != "@雪 " {
		t.Fatal("profile mention failed")
	}
	click(t, tt, "查看资料 K")
	click(t, tt, "访客身份")
	click(t, tt, "外观设置")
	if a.profileOpen || !a.settingsOpen {
		t.Fatal("self profile settings failed")
	}
	click(t, tt, "关闭设置")
	click(t, tt, "打开语音房间")
	click(t, tt, "加入语音")
	if a.voiceJoined || !tt.HasText("请先连接文字聊天，再加入语音。") {
		t.Fatal("offline fixture falsely joined voice")
	}
	click(t, tt, "静音输出")
	if a.voiceVolume != 0 {
		t.Fatal("output mute failed")
	}
	click(t, tt, "提高输出音量")
	if a.voiceVolume != 10 {
		t.Fatal("output volume failed")
	}
	click(t, tt, "关闭语音面板")
	if a.voiceOpen {
		t.Fatal("voice panel did not close")
	}
	if a.draft != "@雪 " {
		t.Fatal("dialogs lost draft")
	}
}

func TestEmojiRenderingAndCopy(t *testing.T) {
	a := newDesktop()
	body := "雪 😂 :joy: ❤️ :heart: :unknown:"
	r := a.renderMessage(body)
	if len(r.objects) != 4 || r.selectedText(0, len(r.originals)) != body {
		t.Fatal("emoji source mapping lost text")
	}
	if r.objects[2] != r.objects[4] {
		t.Fatal("shortcode and unicode use different assets")
	}
	if got := r.selectedText(2, 5); got != "😂 :joy:" {
		t.Fatalf("partial copy changed source: %q", got)
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, body) }, 600, 100)
	click(t, tt, body)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != body {
		t.Fatalf("clipboard lost source: %q", tt.Clipboard())
	}
}

func TestAppearanceChangesRenderedUI(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	before := tt.Image().RGBAAt(800, 650)
	click(t, tt, "设置")
	click(t, tt, "靛蓝")
	click(t, tt, "开启圆角")
	click(t, tt, "旧版")
	click(t, tt, "关闭设置")
	after := tt.Image().RGBAAt(800, 650)
	if before == after || !a.classicMembers || tt.HasText("文字聊天") {
		t.Fatal("appearance failed to change rendered chat")
	}
	avatar, _ := tt.Find("查看资料 K")
	corner := tt.Image().RGBAAt(int(avatar.X)+1, int(avatar.Y)+1)
	click(t, tt, "设置")
	click(t, tt, "灰紫")
	click(t, tt, "开启圆角")
	click(t, tt, "新版")
	click(t, tt, "关闭设置")
	roundCorner := tt.Image().RGBAAt(int(avatar.X)+1, int(avatar.Y)+1)
	if corner == roundCorner || !tt.HasText("文字聊天") {
		t.Fatal("rounding/member toggle not rendered")
	}
}

func TestRound3Layouts(t *testing.T) {
	for _, size := range [][2]int{{1200, 780}, {760, 540}} {
		for _, panel := range []string{"emoji", "mentions", "profile", "voice"} {
			t.Run(fmt.Sprintf("%s-%d", panel, size[0]), func(t *testing.T) {
				a := newDesktop()
				a.previewPanel(panel)
				tt := ui.NewTester(a.view, size[0], size[1])
				label := "输入补全"
				if panel == "profile" {
					label = "个人资料卡"
				}
				if panel == "voice" {
					label = "语音房间面板"
				}
				bounds, ok := tt.Find(label)
				if !ok || bounds.X < 0 || bounds.Y < 0 || bounds.X+bounds.W > float32(size[0]) || bounds.Y+bounds.H > float32(size[1]) {
					t.Fatalf("clipped %s: %+v", label, bounds)
				}
				if panel == "emoji" || panel == "mentions" {
					r, ok := tt.Find("消息输入框")
					if !ok || r.Y+r.H > float32(size[1]) || r.W < 80 {
						t.Fatalf("invalid composer: %+v", r)
					}
				}
				if dir := os.Getenv("NIGHTCORD_SNAPSHOTS"); dir != "" {
					path := filepath.Join(dir, fmt.Sprintf("round3-%s-%d.png", panel, size[0]))
					f, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestCompletionBoundaries(t *testing.T) {
	a := newDesktop()
	for _, s := range []string{"@Kite", "mail@K", "@everyoneElse"} {
		ids, all := a.messageMentions(s)
		if len(ids) > 0 || all {
			t.Fatalf("false mention: %s", s)
		}
	}
	ids, all := a.messageMentions("@雪、@Nako @雪 @everyone!")
	if !reflect.DeepEqual(ids, []string{"yuki", "nako"}) || !all {
		t.Fatalf("mentions: %v %v", ids, all)
	}
	r := a.renderMessage("👋🏻 :missing: ❤ ❤️")
	if len(r.objects) != 2 || !strings.Contains(r.selectedText(0, len(r.originals)), "👋🏻") {
		t.Fatal("compound emoji corrupted")
	}
}

func TestMentionSidebarReplacesTypedToken(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "消息输入框")
	tt.Type("前文 @yu 后文")
	for i := 0; i < 3; i++ {
		tt.Key(0, ui.KeyLeft)
	}
	click(t, tt, "提及成员")
	click(t, tt, "提及 雪")
	if a.draft != "前文 @雪  后文" || !tt.Focused("消息输入框") {
		t.Fatalf("sidebar did not replace the typed mention: %q", a.draft)
	}
	tt.Type("追记")
	tt.Key(0, ui.KeyEnter)
	m := a.messages[len(a.messages)-1]
	if readableMessage(m.body) != "前文 @雪 追记 后文" || !reflect.DeepEqual(m.mentions, []string{"yuki"}) {
		t.Fatalf("mention insertion damaged the message: %#v", m)
	}
}

func TestNoCompletionMatchCanStillSend(t *testing.T) {
	for _, draft := range []string{"@unknown", "::unknown"} {
		t.Run(draft, func(t *testing.T) {
			a := newDesktop()
			tt := ui.NewTester(a.view, 1200, 780)
			click(t, tt, "消息输入框")
			tt.Type(draft)
			n := len(a.messages)
			tt.Key(0, ui.KeyEnter)
			if len(a.messages) != n+1 || a.messages[n].body != draft || a.draft != "" {
				t.Fatalf("empty candidate list swallowed Enter: draft=%q", a.draft)
			}
		})
	}
}

func TestStickerButtonReplacesSelection(t *testing.T) {
	a := newDesktop()
	a.stickers, _ = parseStickerCatalog([]byte(`{"miku":{"测试":"ceshi"}}`))
	tt := ui.NewTester(a.view, 760, 540)
	click(t, tt, "消息输入框")
	tt.Type("前文 雪 后文")
	for i := 0; i < 3; i++ {
		tt.Key(0, ui.KeyLeft)
	}
	tt.Key(ui.Shift, ui.KeyLeft)
	click(t, tt, "选择表情")
	click(t, tt, "贴纸 [miku_测试]")
	if a.draft != "前文 [miku_测试]  后文" || !tt.Focused("消息输入框") {
		t.Fatalf("emoji did not replace the selected rune: %q", a.draft)
	}
	tt.Type("追记")
	tt.Key(0, ui.KeyEnter)
	if got := a.messages[len(a.messages)-1].body; got != "前文 [miku_测试] 追记 后文" {
		t.Fatalf("emoji caret not restored: %q", got)
	}
}

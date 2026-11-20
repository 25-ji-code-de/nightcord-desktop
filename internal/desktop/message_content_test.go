package desktop

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestLegacyAndStampResolution(t *testing.T) {
	for _, example := range []struct{ raw, kind, text string }{{"[img:folder/a.png|封面]", "image", "folder/a.png"}, {"[file:folder/a.zip|工程|128]", "files", "folder/a.zip"}, {"[code:go|fmt.Println(1)]", "code", "fmt.Println(1)"}, {"[color:#FF0000|红字]", "format", "红字"}, {"[sticker:12345678-1234-4234-8234-123456789012]", "stamp", "12345678-1234-4234-8234-123456789012"}} {
		parts := sekaiParts(example.raw)
		if len(parts) != 1 || parts[0].kind != example.kind || parts[0].text != example.text {
			t.Fatalf("legacy %s: %+v", example.raw, parts)
		}
	}
	for _, id := range []string{"0042", "stamp0042", "stamp_0042", "STAMP-0042"} {
		if got := stampResource(sekaiPart{text: id}); got != "https://sticker.nightcord.de5.net/stickers/stamp0042.png" {
			t.Fatalf("library code: %s", got)
		}
	}
	if got := safeResource("user/file.png", "image"); got != "https://r2.nightcord.de5.net/user/file.png" {
		t.Fatalf("legacy resource host: %s", got)
	}
	if got := readableMessage("`[img:folder/a.png]` [unknown:keep]"); got != "`[img:folder/a.png]` [unknown:keep]" {
		t.Fatalf("literal text lost: %s", got)
	}
}

func TestMessageQuoteSpoilerCodeAndReply(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Children(func() {
			a.messageBody(c, "> **引用**\n普通文字 ||秘密||")
			a.messageBody(c, "<$SEKAI:Code:lang=go;collapse=true:fmt.Println(1)>")
			a.messageBody(c, "<$SEKAI:Reply::4>")
		})
	}, 760, 540)
	if _, ok := tt.Find("引用块"); !ok || !tt.HasText("引用") {
		t.Fatal("quote not rendered")
	}
	click(t, tt, "显示剧透")
	if _, ok := tt.Find("隐藏剧透"); !ok {
		t.Fatal("spoiler did not reveal")
	}
	click(t, tt, "隐藏剧透")
	if _, ok := tt.Find("显示剧透"); !ok {
		t.Fatal("spoiler did not hide again")
	}
	click(t, tt, "展开代码")
	if !tt.HasText("fmt.Println(1)") {
		t.Fatal("code did not expand")
	}
	code, ok := tt.Find("fmt.Println(1)")
	if !ok {
		t.Fatal("missing code text")
	}
	tt.RightClickAt(code.X+8, code.Y+8)
	if err := tt.ChooseMenuItem("复制代码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != "fmt.Println(1)" {
		t.Fatal("copy code lost payload")
	}
	click(t, tt, "查看回复 4")
	if a.highlightID != 4 {
		t.Fatal("reply did not jump")
	}
	literal := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); a.messageBody(c, "```\n> literal\n```") }, 400, 200)
	if _, ok := literal.Find("引用块"); ok {
		t.Fatal("fenced code treated as quote")
	}
}

func TestMessageColorsAndImageDimensions(t *testing.T) {
	if got := formatTextColor("112233", false); got != ui.Hex("#A0A7AD") {
		t.Fatalf("web brightness adjustment: %+v", got)
	}
	if got := formatTextColor("112233", true); got != ui.Hex("#112233") {
		t.Fatal("truecolor adjusted source")
	}
	for _, test := range []struct {
		w, h         string
		wantW, wantH float32
	}{{"100", "100", 100, 100}, {"300", "600", 200, 400}, {"800", "200", 400, 100}, {"800", "1600", 200, 400}, {"NaN", "NaN", 400, 225}} {
		w, h := imageBox(map[string]string{"w": test.w, "h": test.h})
		if w != test.wantW || h != test.wantH {
			t.Fatalf("image %s×%s → %v×%v", test.w, test.h, w, h)
		}
	}
	a := newDesktop()
	browser := &recordingBrowser{}
	a.browser = browser
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.messageBody(c, "<$SEKAI:Embed:title=Example;domain=来源:https://example.org>")
	}, 600, 240)
	click(t, tt, "打开链接 Example")
	if got := browser.urls; len(got) != 1 || got[0] != "https://example.org" || len(tt.OpenedURLs()) != 0 {
		t.Fatalf("card link did not open: %v", got)
	}
}

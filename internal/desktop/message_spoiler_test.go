package desktop

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

func TestSpoilerWrappingKeyboardAndCopy(t *testing.T) {
	for _, quoted := range []bool{false, true} {
		t.Run(fmt.Sprint(quoted), func(t *testing.T) {
			a := newDesktop()
			text := "秘密👩‍💻" + strings.Repeat("長い内容", 12)
			body := "前文 ||" + text + "|| 后文"
			if quoted {
				body = "> " + body
			}
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				ui.Column(c).Fill().Padding(12).Children(func() { ui.Column(c).Label("富文本测试内容").Children(func() { a.messageBody(c, body) }) })
			}, 220, 320)
			hidden, ok := tt.Find("显示剧透")
			if !ok || hidden.W > 196 {
				t.Fatal("spoiler did not wrap", hidden)
			}
			after, ok := tt.Find("富文本测试内容")
			if !ok || after.H < 90 {
				t.Fatal("long spoiler did not wrap", after, tt.Texts())
			}
			// Hidden tape has both diagonal stripe colors and contains no rendered glyphs.
			var dark, stripe int
			img := tt.Image()
			for y := int(hidden.Y); y < int(hidden.Y+hidden.H) && y < img.Bounds().Dy(); y++ {
				for x := int(hidden.X); x < int(hidden.X+hidden.W) && x < img.Bounds().Dx(); x++ {
					p := img.RGBAAt(x, y)
					if p.R == 42 && p.G == 38 && p.B == 53 {
						dark++
					}
					if p.R == 51 && p.G == 46 && p.B == 66 {
						stripe++
					}
				}
			}
			if dark < 20 || stripe < 20 {
				t.Fatal("missing masking texture", dark, stripe)
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("显示剧透") {
				t.Fatal("spoiler not keyboard focusable")
			}
			tt.Key(0, ui.KeySpace)
			if !tt.HasText("隐藏剧透") || !tt.HasText(text) {
				t.Fatal("space did not reveal", tt.Texts())
			}
			tt.Key(0, ui.KeyEnter)
			if !tt.HasText("显示剧透") {
				t.Fatal("enter did not hide")
			}
			// Select through the paragraph; no U+FFFC objects or grapheme fragments leak.
			tt.ClickAt(quotedX(quoted), hidden.Y)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyC)
			if got := tt.Clipboard(); !strings.Contains(got, text) || strings.ContainsRune(got, '\ufffc') {
				t.Fatal("copy mapping lost original", got)
			}
		})
	}
}
func quotedX(quote bool) float32 {
	if quote {
		return 35
	}
	return 13
}

func TestRichBlockBoundariesPreserveIntentionalBlankLines(t *testing.T) {
	a := newDesktop()
	body := "前一行\n\n后一行\n> 引用\n正文\n<$SEKAI:Code:lang=go:x>"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Children(func() { a.messageBody(c, body) })
	}, 600, 320)
	quote, ok := tt.Find("引用块")
	if !ok {
		t.Fatal("missing quote")
	}
	// Three inline lines, then the reference quote's 10px top margin.
	if quote.Y < 81 || quote.Y > 83 {
		t.Fatal("blank line collapsed or extra boundary line", quote)
	}
	code, ok := tt.Find("x")
	if !ok || code.Y < 200 || code.Y > 202 {
		t.Fatal("extra line before code", code)
	}
}

func TestQuotedEmojiDrawsAndCopiesItsSource(t *testing.T) {
	offline := &offlineMediaTransport{}
	netimage.SetClient(&http.Client{Transport: offline})
	defer netimage.SetClient(mediaClient)
	if !officialMediaEmbedded {
		dir := imageTestCache(t)
		if err := os.WriteFile(filepath.Join(dir, "emoji.png"), testMediaPNG(), 0600); err != nil {
			t.Fatal(err)
		}
		source := emojiNames["joy"].url
		netimage.Forget(source)
		defer netimage.Forget(source)
		netimage.SetClient(&http.Client{Transport: fixtureMediaTransport{dir: dir, resources: map[string]string{source: "emoji.png"}}})
	}
	a := newDesktop()
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Children(func() { a.messageBody(c, "> 引用 :joy:") })
	}, 320, 160)
	visible := func() bool {
		img := tt.Image()
		n := 0
		for y := 0; y < img.Bounds().Dy(); y++ {
			for x := 0; x < img.Bounds().Dx(); x++ {
				p := img.RGBAAt(x, y)
				// The bundled joy face has yellow pixels; the quote background
				// and text cannot satisfy this, so the inline object must paint.
				if (officialMediaEmbedded && p.R > 220 && p.G > 140 && p.B < 100 || !officialMediaEmbedded && p.B == 180) && p.A == 255 {
					n++
				}
			}
		}
		return n > 20
	}
	deadline := time.Now().Add(3 * time.Second)
	for !officialMediaEmbedded && !visible() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if !visible() || offline.calls.Load() != 0 {
		t.Fatal("quoted bundled emoji was not painted offline")
	}
	tt.ClickAt(25, 24)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "引用 :joy:" {
		t.Fatal("quoted emoji copy lost original", tt.Clipboard())
	}
}

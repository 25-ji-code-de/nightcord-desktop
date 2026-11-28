package desktop

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestInlineTextStylesAndCopy(t *testing.T) {
	for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
		t.Run(palette, func(t *testing.T) {
			a := newDesktop()
			a.paletteName = palette
			a.applyAppearance()
			text := "before `代码LongIdentifier12345` *斜体* ~~删除线~~ after"
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				ui.Column(c).Fill().Background(a.colors.canvas).Padding(16).Children(func() { a.messageBody(c, text) })
			}, 220, 240)
			countColor := func(color ui.Color) int {
				n := 0
				im := tt.Image()
				for y := 0; y < 240; y++ {
					for x := 0; x < 220; x++ {
						r, g, b, alpha := im.At(x, y).RGBA()
						if uint8(r>>8) == color.R && uint8(g>>8) == color.G && uint8(b>>8) == color.B && alpha > 0 {
							n++
						}
					}
				}
				return n
			}
			if countColor(ui.Hex("#F8C555")) == 0 || countColor(a.settingsPanelColor()) == 0 {
				t.Fatal("inline code ink or surface missing")
			}
			tt.ClickAt(24, 24)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Key(ui.Cmd, ui.KeyC)
			copied := tt.Clipboard()
			if !strings.Contains(copied, "代码LongIdentifier12345") || strings.ContainsRune(copied, '\ufffc') {
				t.Fatal("inline code selection", copied)
			}
		})
	}
}
func TestTextStyleScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
			t.Run(fmt.Sprintf("%s/%d", palette, width), func(t *testing.T) {
				a := newDesktop()
				a.messages = nil
				a.paletteName = palette
				a.classicMembers = true
				a.applyAppearance()
				inputs := []string{"普通文字、**加粗**、*斜体*、~~删除线~~。", "内联 `const count = 25`，检查混排。", "> 引用 **加粗**、*斜体* 和 `x+=1`。\n引用后的正文。", "`很长的代码LongIdentifierForWrapping1234567890123456789`"}
				for i, input := range inputs {
					if !a.send(input) {
						t.Fatal("fixture send")
					}
					a.messages[i].date = "2026-11-28"
					a.messages[i].when = fmt.Sprintf("15:%02d:00", 30+i)
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				capturePrivateRound(t, tt, fmt.Sprintf("text-style-%s-%d", palette, width))
			})
		}
	}
}

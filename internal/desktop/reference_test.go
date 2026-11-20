package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func saveReferenceImage(t *testing.T, dir, name string, img image.Image) {
	t.Helper()
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	err = png.Encode(f, img)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCoreReferenceSnapshots(t *testing.T) {
	dir := os.Getenv("NIGHTCORD_SNAPSHOTS")
	if dir == "" {
		t.Skip("explicit screenshot capture")
	}
	for _, width := range []int{1200, 900, 760} {
		height := 780
		if width == 760 {
			height = 540
		}
		for _, panel := range []string{"chat", "settings", "search", "inbox", "help"} {
			a := newDesktop()
			a.previewPanel(panel)
			tt := ui.NewTester(a.view, width, height)
			tt.Frame()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			saveReferenceImage(t, dir, fmt.Sprintf("%s-%d", panel, width), tt.Image())
		}
		for _, variant := range []string{"search-filters", "search-author", "search-empty", "help-search", "help-disclaimer", "help-legal", "settings-indigo", "settings-square"} {
			a := newDesktop()
			switch variant {
			case "search-filters", "search-author", "search-empty":
				a.panel, a.searchFilters = "search", true
				if variant != "search-filters" {
					a.searchSender = "YU"
				}
				if variant == "search-empty" {
					a.searchFrom = "2026-11-19"
				}
			case "help-search":
				a.panel, a.helpQuery = "help", "搜索聊天记录"
			case "help-disclaimer":
				a.panel, a.helpQuery = "help", "Disclaimer"
			case "help-legal":
				a.panel, a.helpQuery = "help", "法律条款"
			case "settings-indigo":
				a.settingsOpen = true
				a.paletteName = "indigo"
				a.applyAppearance()
			case "settings-square":
				a.settingsOpen = true
				a.rounded = false
				a.applyAppearance()
			}
			tt := ui.NewTester(a.view, width, height)
			tt.Frame()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			saveReferenceImage(t, dir, fmt.Sprintf("%s-%d", variant, width), tt.Image())
		}
	}
	for kind, body := range map[string]string{
		"quote": "> **引用**\n普通文字",
		"color": "<$SEKAI:Format:color=112233:自动提亮> <$SEKAI:Format:color=112233;preserve=true:原色文字>",
		"code":  "<$SEKAI:Code:lang=go;name=main.go>\nfunc main() {\n  println(\"hello\")\n}\n<&SEKAI>",
		"link":  "<$SEKAI:Embed:title=Nightcord;desc=一起完成新的作品;domain=Nightcord%20Project;color=F5C03B:https://example.org/project>",
	} {
		a := newDesktop()
		tt := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(a.theme)
			ui.Column(c).Fill().Padding(16).Background(a.colors.canvas).FontSize(15).LineHeight(1.6).Children(func() { a.messageBody(c, body) })
		}, 560, 240)
		saveReferenceImage(t, dir, "rich-"+kind, tt.Image())
	}
}

package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFormatSingleLineMetrics(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		for _, width := range []int{320, 1200} {
			for _, kind := range []string{"link", "media"} {
				t.Run(fmt.Sprintf("%s-%d-%g", kind, width, scale), func(t *testing.T) {
					a := chatVisualFixture()
					defer a.closeAccountFeatures()
					a.toggleFormat()
					a.openFormatEditor(kind)
					label := "网址输入框"
					if kind == "media" {
						a.format.media = "音乐"
						label = "曲名输入框"
					}
					tt := ui.NewTester(a.view, int(float32(width)*scale), int(900*scale))
					tt.SetZoom(scale)
					tt.SetPreferences(ui.Preferences{ReduceMotion: true})
					formatClick(t, tt, label)
					baseline, _ := tt.Find(label)
					panel, _ := tt.Find("文本格式面板")
					t.Logf("field height %.2f DIP; panel height %.2f DIP", baseline.H/scale, panel.H/scale)
					check := func() {
						t.Helper()
						r, ok := tt.Find(label)
						p, _ := tt.Find("文本格式面板")
						if !ok || math.Abs(float64(r.H-baseline.H)) > .1 || math.Abs(float64(p.H-panel.H)) > .1 {
							t.Fatalf("typing resized field/form: field=%+v want=%+v panel=%+v want=%+v", r, baseline, p, panel)
						}
						caret, ok := tt.TextCaret()
						if !ok || caret.X < r.X || caret.X+caret.W > r.X+r.W || caret.Y < r.Y || caret.Y+caret.H > r.Y+r.H {
							t.Fatal("caret clipped", r, caret)
						}
						if math.Abs(float64(caret.Y+caret.H/2-r.Y-r.H/2)) > float64(scale) {
							t.Fatal("text/caret not vertically centered", r, caret)
						}
					}
					for _, text := range []string{"Latin", "夜の作品", "😀", "e\u0301 العربية हिन्दी", "https://example.org/" + strings.Repeat("夜の作品😀", 25)} {
						tt.Key(ui.Cmd, ui.KeyA)
						tt.Type(text)
						check()
						tt.Key(ui.Cmd, ui.KeyHome)
						check()
						tt.Compose("入力", 2)
						check()
						tt.Compose("", 0)
						tt.Type("前")
						value := a.format.url
						if kind == "media" {
							value = a.format.track
						}
						if value != "前"+text {
							t.Fatal("editing changed content", value)
						}
					}
					tt.Key(ui.Cmd, ui.KeyA)
					tt.Key(0, ui.KeyBackspace)
					check()
					tt.Key(0, ui.KeyEscape)
					if a.draft != "" || a.formatOpen || !tt.Focused("文本格式") {
						t.Fatal("dismissal changed draft or lost focus")
					}
				})
			}
		}
	}
}

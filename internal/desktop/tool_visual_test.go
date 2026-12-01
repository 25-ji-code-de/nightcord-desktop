package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Shared with capture-tools.mjs; a long mixed-script name exercises wrapping.
func toolVisualFixture() *desktop {
	a := chatVisualFixture()
	a.members = a.members[:3]
	a.members[2].name = "えななん · 一起完成今晚的新作品"
	a.members[2].color = avatarColor(a.members[2].name)
	a.messages[2].author = a.members[2]
	return a
}

func focusToolWithTab(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if tt.Focused(label) {
			return
		}
		tt.Key(0, ui.KeyTab)
	}
	t.Fatalf("keyboard cannot reach %q", label)
}

func TestToolVisualLayoutAndKeyboard(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := toolVisualFixture()
			defer a.closeAccountFeatures()
			a.draft = "保留的草稿"
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Key(ui.Cmd, ui.KeyK)
			tt.Advance(250 * time.Millisecond)
			if !tt.Focused("搜索关键词") {
				t.Fatal("search did not focus query")
			}
			metrics := map[string]ui.Rect{}
			for _, panel := range []string{"search", "inbox", "help"} {
				if panel != "search" {
					a.panel = panel
					tt.Frame()
				}
				tt.Move(float32(width-1), 639)
				tt.Advance(250 * time.Millisecond)
				if panel != "help" {
					for _, prefix := range []string{"结果消息头 ", "结果作者 ", "结果时间 ", "结果正文 "} {
						r, ok := tt.Find(prefix + "3")
						if !ok || r.W <= 0 || r.X < 0 || r.X+r.W > float32(width) {
							t.Fatalf("%s %s outside viewport: %+v", panel, prefix, r)
						}
						metrics[panel+" "+prefix+"3"] = r
					}
					header := metrics[panel+" 结果消息头 3"]
					body := metrics[panel+" 结果正文 3"]
					if body.Y < header.Y+header.H {
						t.Fatal("metadata overlaps preview", header, body)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("tools-%s-%d", panel, width))
			}
			if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
				data, err := json.MarshalIndent(metrics, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("tools-%d.json", width)), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
			focusToolWithTab(t, tt, "Nightcord 是什么")
			tt.Key(0, ui.KeyEnter)
			if !a.help.open[helpContent.Sections[0].Entries[0].ID] {
				t.Fatal("keyboard did not expand help")
			}
			tt.Key(0, ui.KeyEnter)
			if a.help.open[helpContent.Sections[0].Entries[0].ID] {
				t.Fatal("keyboard did not collapse help")
			}
			tt.Key(0, ui.KeyEscape)
			if a.panel != "chat" || a.draft != "保留的草稿" || !tt.Focused("消息输入框") {
				t.Fatal("help return lost draft/focus")
			}
			tt.Key(ui.Cmd, ui.KeyK)
			focusToolWithTab(t, tt, "筛选")
			tt.Advance(250 * time.Millisecond)
			capturePrivateRound(t, tt, fmt.Sprintf("tools-focus-%d", width))
			tt.Key(0, ui.KeyEnter)
			if !a.searchFilters {
				t.Fatal("keyboard did not open search filters")
			}
			tt.Advance(250 * time.Millisecond)
			capturePrivateRound(t, tt, fmt.Sprintf("tools-filters-%d", width))
			tt.Key(0, ui.KeyEnter)
			focusToolWithTab(t, tt, "跳转 3")
			tt.Key(0, ui.KeyEnter)
			if a.panel != "chat" || a.highlightID != 3 || a.draft != "保留的草稿" {
				t.Fatal("keyboard jump lost target or draft")
			}
		})
	}
}

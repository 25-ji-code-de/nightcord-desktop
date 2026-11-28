package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"sync/atomic"
	"testing"
	"time"
)

func TestCardPaletteScreenshotsAndKeyboard(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
			t.Run(fmt.Sprintf("%s/%d", palette, width), func(t *testing.T) {
				a := newDesktop()
				a.messages = nil
				a.paletteName = palette
				a.classicMembers = true
				a.applyAppearance()
				browser := &recordingBrowser{}
				a.browser = browser
				var saves atomic.Int32
				a.fileSaves.picker = func(string) (string, error) { saves.Add(1); return "", nil }
				inputs := []string{"<$SEKAI:Files:name=project.zip;size=2048;type=application/zip:https://fixture.invalid/project.zip>", "<$SEKAI:Files:name=notes.txt;size=25;type=text/plain:https://fixture.invalid/notes.txt>", "<$SEKAI:Embed:title=一起完成新的作品;desc=保存本次作业的进度与参考资料，继续完善细节。;color=82D18F:https://example.org/work/session/25>"}
				for i, input := range inputs {
					a.messages = append(a.messages, message{id: i + 1, author: a.members[0], body: input, when: fmt.Sprintf("15:%02d:00", 30+i), date: "2026-11-28"})
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				tt.Advance(250 * time.Millisecond)
				for _, label := range []string{"文件附件 project.zip", "文件附件 notes.txt", "打开链接 一起完成新的作品"} {
					r, ok := tt.Find(label)
					if !ok || r.X < 0 || r.X+r.W > float32(width) {
						t.Fatal("card escaped window", label, r)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("card-palette-%s-%d", palette, width))
				for _, entry := range []struct{ state, label string }{{"file-hover", "文件附件 project.zip"}, {"link-hover", "打开链接 一起完成新的作品"}} {
					r, _ := tt.Find(entry.label)
					tt.Move(r.X+5, r.Y+r.H/2)
					tt.Advance(250 * time.Millisecond)
					capturePrivateRound(t, tt, fmt.Sprintf("card-palette-%s-%s-%d", entry.state, palette, width))
				}
				tt.Move(0, 0)
				tt.Advance(250 * time.Millisecond)
				for _, label := range []string{"打开文件 project.zip", "下载 project.zip", "打开链接 一起完成新的作品"} {
					for n := 0; n < 80 && !tt.Focused(label); n++ {
						tt.Key(0, ui.KeyTab)
					}
					if !tt.Focused(label) {
						t.Fatal("unreachable card action", label)
					}
					tt.Key(0, ui.KeyEnter)
					tt.Frame()
				}
				awaitPrivateUI(t, tt, func() bool { return saves.Load() == 1 && len(a.fileSaves.items) == 0 })
				if len(browser.urls) != 2 || browser.urls[0] != "https://fixture.invalid/project.zip" || browser.urls[1] != "https://example.org/work/session/25" {
					t.Fatal("card action duplicated or lost target", browser.urls)
				}
			})
		}
	}
}

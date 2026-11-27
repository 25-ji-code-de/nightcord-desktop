package desktop

import (
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func composerSamples() []struct{ name, text string } {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("第%d行 夜の作品", i+1)
	}
	return []struct{ name, text string }{
		{"url", "https://example.org/夜"},
		{"long", "https://example.org/" + strings.Repeat("long-path-", 12) + "夜"},
		{"mixed", strings.Repeat("今晚一起完成 Nightcord の作品 😀。", 6)},
		{"multiline", strings.Join(lines, "\n")},
	}
}

func TestComposerLayoutAndCaret(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			bounds := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatal("missing", label, r)
				}
				return r
			}
			var metrics []map[string]any
			record := func(state string) {
				input, box := bounds("消息输入框"), bounds("输入框容器")
				caret, ok := tt.TextCaret()
				if state == "multiline-end" && input.H < 139.9 {
					t.Fatal("long draft did not reach 140px", input)
				}
				if input.H > 140.1 {
					t.Fatalf("composer exceeds web 140px maximum: %+v", input)
				}
				if !ok || caret.X < input.X-1 || caret.X+caret.W > input.X+input.W+1 || caret.Y < input.Y-1 || caret.Y+caret.H > input.Y+input.H+1 {
					t.Fatalf("caret outside visible input: %+v input=%+v", caret, input)
				}
				if box.Y < 48 || box.Y+box.H > float32(size[1]) {
					t.Fatal("composer clipped", box)
				}
				tt.Move(float32(size[0]-2), 2)
				capturePrivateRound(t, tt, fmt.Sprintf("composer-%s-%dx%d", state, size[0], size[1]))
				metrics = append(metrics, map[string]any{"state": state, "input": input, "box": box, "caret": caret})
			}
			for _, sample := range composerSamples() {
				click(t, tt, "消息输入框")
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(sample.text)
				tt.Key(ui.Cmd, ui.KeyEnd)
				record(sample.name + "-end")
				tt.Key(ui.Cmd, ui.KeyHome)
				record(sample.name + "-start")
				if a.draft != sample.text || len(a.messages) != 4 {
					t.Fatal("layout modified/sent draft")
				}
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type(composerSamples()[0].text)
			tt.Key(ui.Cmd, ui.KeyA)
			click(t, tt, "文本格式")
			formatClick(t, tt, "链接卡片")
			tt.Type("夜の作品")
			capturePrivateRound(t, tt, fmt.Sprintf("composer-link-%dx%d", size[0], size[1]))
			if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
				data, err := json.MarshalIndent(metrics, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(filepath.Join(dir, fmt.Sprintf("composer-%dx%d.json", size[0], size[1])), data, 0644); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestComposerEditingAndHeightReset(t *testing.T) {
	for _, scale := range []float32{1, 1.5, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, int(360*scale), int(640*scale))
			tt.SetZoom(scale)
			click(t, tt, "消息输入框")
			tt.Type("前文 😀")
			tt.Key(ui.Shift, ui.KeyEnter)
			tt.Type("夜の作品")
			if a.draft != "前文 😀\n夜の作品" {
				t.Fatal("Shift+Enter changed text", a.draft)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type(strings.Repeat("夜の作品\n", 12))
			tt.Key(ui.Cmd, ui.KeyEnd)
			r, _ := tt.Find("消息输入框")
			if r.H > 140.1*scale {
				t.Fatal("scaled height maximum", r)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("中文 😀")
			r, _ = tt.Find("消息输入框")
			if r.H > 30*scale {
				t.Fatal("short draft did not shrink", r)
			}
			tt.Key(ui.Cmd, ui.KeyHome)
			tt.Compose("入力", 2)
			if a.draft != "中文 😀" {
				t.Fatal("IME preedit committed too early")
			}
			tt.Compose("", 0)
			tt.Type("入力")
			if a.draft != "入力中文 😀" {
				t.Fatal("IME completion changed suffix", a.draft)
			}
			n := len(a.messages)
			tt.Key(0, ui.KeyEnter)
			tt.Advance(250 * time.Millisecond)
			if len(a.messages) != n+1 || a.draft != "" || !tt.Focused("消息输入框") {
				t.Fatal("submit/focus", a.draft)
			}
			r, _ = tt.Find("消息输入框")
			if r.H > 30*scale {
				t.Fatal("send did not restore height", r)
			}
		})
	}
}

func TestComposerFocusTargetsAndResize(t *testing.T) {
	for _, test := range []struct {
		width  int
		coarse bool
		button float32
	}{{360, false, 44}, {780, false, 32}, {1200, false, 32}, {1200, true, 44}} {
		t.Run(fmt.Sprintf("%d-%t", test.width, test.coarse), func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, test.width, 640)
			prefs := ui.Preferences{ReduceMotion: true}
			if test.coarse {
				prefs.Pointer = ui.PointerCoarse
			}
			tt.SetPreferences(prefs)
			box, _ := tt.Find("输入框容器")
			x, y := int(box.X+32), int(box.Y-3)
			unfocused := tt.Image().RGBAAt(x, y)
			click(t, tt, "消息输入框")
			if tt.Image().RGBAAt(x, y) == unfocused {
				t.Fatal("composer focus outline absent")
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("插入提及") {
				t.Fatal("Tab did not reach first composer action")
			}
			if tt.Image().RGBAAt(x, y) != unfocused {
				t.Fatal("input outline remains after tabbing to button")
			}
			for _, label := range []string{"插入提及", "文本格式", "选择表情", "附件"} {
				r, _ := tt.Find(label)
				if r.H != test.button || r.W != test.button {
					t.Fatal("incorrect pointer target", label, r)
				}
			}
			click(t, tt, "消息输入框")
			tt.Type("https://example.org/夜 😀")
			tt.Key(ui.Cmd, ui.KeyEnd)
			draft := a.draft
			for _, width := range []int{320, 1200, 760} {
				tt.SetSize(width, 640)
				if a.draft != draft || !tt.Focused("消息输入框") {
					t.Fatal("resize lost draft/focus")
				}
				input, _ := tt.Find("消息输入框")
				caret, ok := tt.TextCaret()
				if !ok || caret.X < input.X-1 || caret.X+caret.W > input.X+input.W+1 || caret.Y < input.Y-1 || caret.Y+caret.H > input.Y+input.H+1 {
					t.Fatal("resize lost visible caret", input, caret)
				}
			}
			tt.Type("末")
			if a.draft != draft+"末" {
				t.Fatal("resize moved insertion point")
			}
			tt.Key(ui.Cmd, ui.KeyHome)
			tt.Key(ui.Shift, ui.KeyRight)
			tt.Key(ui.Shift, ui.KeyRight)
			tt.Type("前")
			if a.draft != "前"+string([]rune(draft + "末")[2:]) {
				t.Fatal("selection replacement after resize", a.draft)
			}
		})
	}
}

func TestComposerButtonMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := newDesktop()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, 1200, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: reduce})
			r, _ := tt.Find("文本格式")
			x, y := r.X+r.W/2, r.Y+r.H/2
			tt.Move(x, y)
			tt.Advance(250 * time.Millisecond)
			resting := tt.Image()
			tt.Press(x, y)
			tt.Advance(40 * time.Millisecond)
			mid := tt.Image()
			tt.Advance(200 * time.Millisecond)
			pressed := tt.Image()
			differs := func(a, b *image.RGBA) bool {
				for y := int(r.Y) + 4; y < int(r.Y+r.H)-4; y++ {
					for x := int(r.X) + 4; x < int(r.X+r.W)-4; x++ {
						if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
							return true
						}
					}
				}
				return false
			}
			if !differs(resting, pressed) || differs(mid, pressed) == reduce {
				t.Fatal("press feedback/animation does not follow motion preference")
			}
			tt.CancelPress()
			tt.Advance(250 * time.Millisecond)
			if differs(resting, tt.Image()) || a.formatOpen {
				t.Fatal("cancelled press did not restore button or opened format panel")
			}
		})
	}
}

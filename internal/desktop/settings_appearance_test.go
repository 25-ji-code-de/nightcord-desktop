package desktop

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAppearanceCardsResponsiveAndKeyboard(t *testing.T) {
	for _, width := range []int{320, 360, 480, 481, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.storagePath = t.TempDir() + "/state.json"
			a.openSettings()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			if width <= 768 {
				click(t, tt, "设置分类 外观与布局")
			}
			tt.Frame()
			tt.Frame()
			if !tt.HasText("柔和 · 经典") || !tt.HasText("冷调 · 清晰") || !tt.HasText("深色 · 温润") {
				t.Fatal("missing palette descriptions")
			}
			gray, _ := tt.Find("灰紫配色预览")
			indigo, _ := tt.Find("靛蓝配色预览")
			if width <= 480 {
				if gray.W != 96 || math.Abs(float64(gray.H-70)) > .05 || indigo.Y <= gray.Y+gray.H || indigo.X != gray.X {
					t.Fatal("compact card geometry", gray, indigo)
				}
			} else if math.Abs(float64(gray.H-132)) > .05 || indigo.Y != gray.Y || indigo.X <= gray.X+gray.W {
				t.Fatal("wide card geometry", gray, indigo)
			}
			for _, o := range appearancePalettes {
				click(t, tt, o.label)
				a.settingsScroll.Y = 0
				tt.Move(float32(width-1), 639)
				tt.Advance(200 * time.Millisecond)
				r, ok := tt.Find(o.label)
				if !ok || r.X < 0 || r.X+r.W > float32(width) {
					t.Fatal("palette card overflow", o.label, r)
				}
				if width != 480 && width != 481 {
					capturePrivateRound(t, tt, fmt.Sprintf("settings-appearance-%s-%d", o.value, width))
				}
			}
			click(t, tt, "灰紫")
			a.settingsScroll.Y = 10000
			tt.Frame()
			tt.Move(float32(width-1), 639)
			if width != 480 && width != 481 {
				capturePrivateRound(t, tt, fmt.Sprintf("settings-appearance-toggles-%d", width))
			}
			a.settingsScroll.Y = 0
			tt.Frame()
			click(t, tt, "灰紫")
			tt.Key(0, ui.KeyRight)
			tt.Frame()
			if a.paletteName != "indigo" || !tt.Focused("靛蓝") {
				t.Fatal("palette arrow did not select/focus")
			}
			tt.Key(0, ui.KeyLeft)
			tt.Frame()
			tt.Key(0, ui.KeyUp)
			tt.Frame()
			if a.paletteName != "plum-orchid" || !tt.Focused("兰紫") {
				t.Fatal("palette wraparound")
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			current := "新版"
			if a.classicMembers {
				current = "旧版"
			}
			if !tt.Focused(current) {
				t.Fatal("radio group contributed multiple Tab stops", current)
			}
			old := a.classicMembers
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if a.classicMembers == old {
				t.Fatal("member radio did not select")
			}
			current = "新版"
			if a.classicMembers {
				current = "旧版"
			}
			if !tt.Focused(current) {
				t.Fatal("member radio did not focus")
			}
			tt.Key(0, ui.KeyTab)
			tt.Frame()
			if !tt.Focused("开启圆角") {
				t.Fatal("member radio Tab order")
			}
			tt.Key(0, ui.KeySpace)
			tt.Frame()
			if a.rounded {
				t.Fatal("rounding switch keyboard")
			}
			restored := newDesktop()
			restored.storagePath = a.storagePath
			if err := restored.loadState(a.storagePath); err != nil {
				t.Fatal(err)
			}
			if restored.paletteName != a.paletteName || restored.classicMembers != a.classicMembers || restored.rounded {
				t.Fatal("appearance preferences not persisted")
			}
		})
	}
}

func TestAppearanceResizeRetainsVisibleFocusAndReportsStorageFailure(t *testing.T) {
	a := newDesktop()
	a.openSettings()
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	tt.Frame()
	click(t, tt, "靛蓝")
	for _, width := range []int{360, 1200, 480, 481} {
		tt.SetSize(width, 640)
		tt.Frame()
		tt.Frame()
		if !tt.Focused("靛蓝") || a.paletteName != "indigo" || !tt.HasText("外观配色") {
			t.Fatal("resize stole focus from visible control", width)
		}
	}
	// The category list becomes hidden on narrow screens; this focus must move.
	tt.SetSize(1200, 640)
	tt.Frame()
	click(t, tt, "设置分类 外观与布局")
	tt.SetSize(360, 640)
	tt.Frame()
	tt.Frame()
	if !tt.Focused("设置标题") {
		t.Fatal("resize left focus inside hidden sidebar")
	}
	// Invalid storage must be visible while keeping the immediate appearance.
	a.storagePath = t.TempDir()
	click(t, tt, "兰紫")
	tt.Frame()
	if a.paletteName != "plum-orchid" || a.storageError == "" || !tt.HasText(a.storageError) {
		t.Fatal("storage failure hidden or palette reverted")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !a.settingsOpen || a.settingsMobilePage {
		t.Fatal("Escape failed to return to categories")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.settingsOpen {
		t.Fatal("second Escape failed to close settings")
	}
}

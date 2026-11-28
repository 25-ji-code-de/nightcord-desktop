package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
)

func guestNameFixture() *desktop { a := profileFixture("guest"); a.openGuestName(); return a }
func TestGuestNameResponsiveMetricsFocusAndCapture(t *testing.T) {
	for _, width := range []int{320, 360, 480, 481, 760, 768, 769, 1200} {
		for _, state := range []string{"normal", "invalid", "submit-hover"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := guestNameFixture()
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				focused := "修改昵称"
				if width > 768 {
					focused = "新访客昵称"
				}
				if !tt.Focused(focused) {
					t.Fatal("wrong initial focus", focused)
				}
				panel, _ := tt.Find("修改昵称")
				input, _ := tt.Find("新访客昵称")
				submit, _ := tt.Find("确认修改")
				logo, _ := tt.Find("昵称弹层标志")
				expectedInput, expectedLogo, padding := float32(54), float32(60), float32(48)
				if width <= 768 {
					padding = 24
				}
				if width <= 480 {
					expectedInput, expectedLogo, padding = 49, 48, 20
				}
				if panel.W != float32(min(width-32, 478)) || input.H != expectedInput || logo.W != expectedLogo || input.X-panel.X != padding+1 || input.W+2*(padding+1) != panel.W {
					t.Fatal("main field metrics", panel, input, logo)
				}
				if state == "invalid" {
					a.profileView.name = "   "
					tt.Frame()
					click(t, tt, "确认修改")
					tt.ClickAt(panel.X+10, panel.Y+100)
					if a.profileView.nameError != "请输入昵称" {
						t.Fatal("missing error")
					}
					next, _ := tt.Find("确认修改")
					if next.Y != submit.Y {
						t.Fatal("error shifted submit", submit, next)
					}
				} else if state == "submit-hover" {
					tt.Move(submit.X+10, submit.Y+10)
				} else {
					tt.ClickAt(panel.X+10, panel.Y+100)
				}
				tt.Move(float32(width-1), 0)
				if state == "submit-hover" {
					tt.Move(submit.X+10, submit.Y+10)
				}
				if width == 320 || width == 360 || width == 760 || width == 1200 {
					capturePrivateRound(t, tt, fmt.Sprintf("guest-name-%s-%d", state, width))
				}
				tt.Key(0, ui.KeyEscape)
				tt.Frame()
				if a.profileView.nameOpen || a.nickname != "K" {
					t.Fatal("cancel changed identity")
				}
			})
		}
	}
}
func TestGuestNameKeyboardBudgetAndShortWindow(t *testing.T) {
	for _, width := range []int{320, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := guestNameFixture()
			tt := ui.NewTesterWith(a.view, width, 300, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			for i := 0; i < 8; i++ {
				node, _ := tt.AccessByRole(ui.RoleTextField, "新访客昵称")
				if node.Focused {
					break
				}
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused("新访客昵称") {
				t.Fatal("input inaccessible")
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Frame()
			tt.Type(strings.Repeat("😀", 20))
			if utf16Length(a.profileView.name) != 32 {
				t.Fatal("maxlength did not follow UTF16", a.profileView.name)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("  新昵称  ")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.profileView.nameOpen || a.nickname != "新昵称" || a.members[0].id != "k" {
				t.Fatal("Enter rename", a.profileView.nameError)
			}
			if !tt.Focused("消息输入框") {
				t.Fatal("did not restore composer focus")
			}
		})
	}
}
func TestGuestNameAnimationAndReducedMotion(t *testing.T) {
	a := guestNameFixture()
	tt := ui.NewTester(a.view, 760, 640)
	tt.Advance(500 * time.Millisecond)
	initial, _ := tt.Find("昵称弹层标志")
	tt.Advance(2500 * time.Millisecond)
	moved, _ := tt.Find("昵称弹层标志")
	if moved.Y == initial.Y {
		t.Fatal("logo never floated")
	}
	a.profileView.name = ""
	a.saveGuestName()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	r, _ := tt.Find("修改昵称")
	if r.X == 141 {
		t.Fatal("validation shake absent")
	}
	tt.Advance(500 * time.Millisecond)
	r, _ = tt.Find("修改昵称")
	if r.X != 141 {
		t.Fatal("validation never settled", r)
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	initial, _ = tt.Find("昵称弹层标志")
	tt.Advance(3 * time.Second)
	moved, _ = tt.Find("昵称弹层标志")
	if moved != initial {
		t.Fatal("reduced motion still floats")
	}
	a.saveGuestName()
	tt.Frame()
	tt.Advance(100 * time.Millisecond)
	r, _ = tt.Find("修改昵称")
	if r.X != 141 {
		t.Fatal("reduced motion still shakes", r)
	}
}

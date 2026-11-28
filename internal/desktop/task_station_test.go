package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestManagedTaskDragScopes(t *testing.T) {
	for _, source := range []string{"拖动任务 1", "拖动任务纸 1", "拖动红单 8"} {
		for _, switchRoom := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/switch=%t", source, switchRoom), func(t *testing.T) {
				a := newDesktop()
				a.panel = "tasks"
				a.activeScope = "public"
				a.managedTaskKey = "managed-one"
				a.pass = &passSession{}
				a.managedChat.auth = a.pass
				a.managedChat.room = managedRoom{ID: "one", Name: "用户房任务"}
				a.tasks = []task{{ID: 1, Title: "接收红单", Sessions: []taskSession{{Start: time.Now().Unix() - 60}}}}
				if source == "拖动红单 8" {
					a.slips = []taskSlip{{ID: 8, Text: "补充说明"}}
				}
				tt := ui.NewTester(a.view, 1200, 900)
				if !tt.HasText("用户房任务") {
					t.Fatal("room heading missing")
				}
				from, ok := tt.Find(source)
				if !ok {
					t.Fatal(source)
				}
				target := "打卡钟"
				if source == "拖动红单 8" {
					target = "任务纸 1"
				}
				to, ok := tt.Find(target)
				if !ok {
					t.Fatal(target)
				}
				x, y := from.X+from.W/2, from.Y+from.H-10
				tx, ty := to.X+to.W/2, to.Y+min(to.H/2, 50)
				tt.Press(x, y)
				tt.Move(x+12, y)
				if switchRoom {
					a.managedTaskKey = "managed-two"
					tt.Frame()
				}
				tt.Move(tx, ty)
				tt.Release(tx, ty)
				if source == "拖动红单 8" {
					if (len(a.tasks[0].Slips) == 1) == switchRoom {
						t.Fatal("slip drag scope", a.tasks[0])
					}
				} else if (a.tasks[0].Station == "clock") == switchRoom {
					t.Fatal("task drag scope", a.tasks[0])
				}
			})
		}
	}
}

func TestTaskMainStationLayout(t *testing.T) {
	for _, width := range []int{320, 360, 600, 760, 1200} {
		for _, state := range []string{"empty", "filled", "printed", "clock", "red"} {
			t.Run(fmt.Sprintf("%s/%d", state, width), func(t *testing.T) {
				a := newDesktop()
				a.panel = "tasks"
				a.tasks = nil
				a.classicMembers = true
				a.applyAppearance()
				at := time.Date(2026, 11, 18, 15, 30, 0, 0, time.Local).Unix()
				if state != "empty" {
					a.tasks = []task{{ID: 1, Title: "检查新曲", Operator: "K", Created: at, Due: "2026-11-25", Items: []taskItem{{Text: "试听", Done: true}, {Text: "导出"}}, Sessions: []taskSession{{Start: at, End: at + 900}, {Start: at + 1800}}}}
				}
				if state == "printed" {
					a.tasks[0].Station = "printer"
					a.tasks[0].Sessions = nil
				}
				if state == "clock" {
					a.tasks[0].Station = "clock"
					a.tasks[0].Done = true
					a.tasks[0].Sessions[1].End = at + 2100
				}
				if state == "red" {
					a.slips = []taskSlip{{ID: 1, Text: "补充说明", Created: at, Station: "printer"}}
				}
				tt := ui.NewTester(a.view, width, 780)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				bench, _ := tt.Find("任务设备台")
				if bench.X < 0 || bench.X+bench.W > float32(width) {
					t.Fatal("bench overflows", bench)
				}
				if width == 320 && state == "printed" {
					r, _ := tt.Find("出单机")
					if r.W != 132 {
						t.Fatal("printer should shrink", r)
					}
				}
				if state == "clock" && width == 600 {
					r, _ := tt.Find("打卡钟")
					if r.W != 120 {
						t.Fatal("clock enlarged empty printer", r)
					}
				}
				if state == "printed" {
					r, _ := tt.Find("取单上轨")
					want := float32(44)
					if r.H != want {
						t.Fatal("pocket control height", r, want)
					}
				}
				for _, label := range []string{"出单机", "打卡钟", "任务轨道", "取单上轨", "任务纸 1"} {
					if r, ok := tt.Find(label); ok {
						t.Log(label, r)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("tasks-main-%s-%d", state, width))
			})
		}
	}
}

func TestTaskPrinterRevealMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := newDesktop()
			tt := ui.NewTester(func(c *ui.Context) {
				if reduce {
					c.DisableAnimations()
				}
				ui.Column(c).Fill().Background(ui.Hex("#000000")).Children(func() {
					a.miniaturePaper(c, "printer", 144, func() ui.Element { return ui.Box(c).Size(276, 300).Background(ui.Hex("#00FF00")) })
				})
			}, 200, 200)
			count := func() int {
				im := tt.Image()
				n := 0
				for y := 0; y < 200; y++ {
					for x := 0; x < 200; x++ {
						r, g, b, _ := im.At(x, y).RGBA()
						if g > 60000 && r < 1000 && b < 1000 {
							n++
						}
					}
				}
				return n
			}
			initial := count()
			tt.Advance(120 * time.Millisecond)
			middle := count()
			tt.Advance(150 * time.Millisecond)
			done := count()
			if reduce {
				if initial != done || middle != done {
					t.Fatal("reduced motion animated", initial, middle, done)
				}
			} else if !(initial < middle && middle < done) {
				t.Fatal("printer reveal did not animate", initial, middle, done)
			}
		})
	}
}

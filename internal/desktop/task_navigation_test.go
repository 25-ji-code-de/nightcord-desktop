package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestTaskFocusRoundTrip(t *testing.T) {
	for _, width := range []int{760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.panel = "tasks"
			a.tasks = nil
			tt := ui.NewTester(a.view, width, 780)
			expect := func(label string) {
				t.Helper()
				tt.Frame()
				if !tt.Focused(label) {
					t.Fatalf("want focus %q; pending %q", label, a.taskFocus)
				}
			}
			click(t, tt, "添加任务")
			tt.Type("验证任务")
			tt.Key(0, ui.KeyEnter)
			expect("取单上轨")
			tt.Key(0, ui.KeyEnter)
			id := a.tasks[0].ID
			expect(fmt.Sprintf("完成任务 %d", id))
			click(t, tt, fmt.Sprintf("删除任务 %d", id))
			expect("撤销删除")
			tt.Key(0, ui.KeyEnter)
			expect(fmt.Sprintf("完成任务 %d", id))
			click(t, tt, fmt.Sprintf("编辑任务 %d", id))
			expect("任务内容")
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("修改后的任务")
			tt.Key(0, ui.KeyEnter)
			expect("添加任务")
			// Re-enter with the existing ticket selected, then follow its station changes.
			a.taskFocus = fmt.Sprintf("ticket:%d", id)
			tt.Frame()
			tt.Key(0, ui.KeyEnter)
			expect("取回挂单")
			tt.Key(0, ui.KeyEnter)
			expect(fmt.Sprintf("完成任务 %d", id))
			if !a.tasks[0].Done {
				t.Fatal("collection reopened completed ticket")
			}
			tt.Key(0, ui.KeyEnter)
			expect(fmt.Sprintf("完成任务 %d", id))
			tt.Key(0, ui.KeyEnter)
			expect("取回挂单")
			click(t, tt, "收入抽屉")
			expect("归档抽屉")
			capturePrivateRound(t, tt, fmt.Sprintf("task-focus-%d", width))
			tt.Key(0, ui.KeyEnter)
			a.taskFocus = fmt.Sprintf("ticket:%d", id)
			tt.Frame()
			click(t, tt, fmt.Sprintf("删除任务 %d", id))
			expect("撤销删除")
			tt.Key(0, ui.KeyEnter)
			expect(fmt.Sprintf("完成任务 %d", id))
			if !a.tasks[0].Archived {
				t.Fatal("undo lost archive")
			}
		})
	}
}
func TestTaskRailKeyboardAndReduceMotion(t *testing.T) {
	a := newDesktop()
	a.panel = "tasks"
	a.tasks = nil
	for i := 1; i <= 8; i++ {
		a.tasks = append(a.tasks, task{ID: i, Title: fmt.Sprint("任务", i)})
	}
	focus := true
	tt := ui.NewTester(func(c *ui.Context) {
		a.view(c)
		if focus {
			a.taskScroll.Focus(c)
			focus = false
		}
	}, 760, 780)
	tt.Frame()
	if !tt.Focused("任务横向轨道") {
		t.Fatal("rail focus")
	}
	tt.Key(0, ui.KeyRight)
	tt.Advance(time.Second)
	if a.taskScroll.X < 150 {
		t.Fatal("right", a.taskScroll.X)
	}
	tt.Key(0, ui.KeyEnd)
	tt.Advance(time.Second)
	if a.taskScroll.X != a.taskScroll.MaxX {
		t.Fatal("end", a.taskScroll.X, a.taskScroll.MaxX, tt.Focused("任务横向轨道"))
	}
	tt.Key(0, ui.KeyHome)
	tt.Advance(time.Second)
	if a.taskScroll.X != 0 {
		t.Fatal("home")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Key(0, ui.KeyRight)
	if a.taskScroll.X != 160 || a.taskScroll.Scrolling() {
		t.Fatal("reduced motion", a.taskScroll.X)
	}
	capturePrivateRound(t, tt, "task-rail-keyboard")
}
func TestTaskEditKeepsReorderedChecks(t *testing.T) {
	a := newDesktop()
	a.tasks = []task{{ID: 1, Title: "任务", Items: []taskItem{{Text: "混音", Done: true}, {Text: "导出"}, {Text: "混音"}}}}
	a.editTask(1)
	a.taskItems = "导出\n混音\n混音"
	a.saveTask()
	items := a.tasks[0].Items
	if items[0].Done || !items[1].Done || items[2].Done {
		t.Fatal("check state lost", items)
	}
	a.editTask(1)
	a.tasks = nil
	a.saveTask()
	if !a.taskEditorOpen || a.taskError == "" || a.taskTitle == "" {
		t.Fatal("missing edited task lost draft")
	}
}

func TestTaskPrinterConflictAndRedSlipFocus(t *testing.T) {
	a := newDesktop()
	a.panel = "tasks"
	a.tasks = []task{{ID: 20, Title: "待取单", Station: "printer"}}
	tt := ui.NewTester(a.view, 760, 780)
	click(t, tt, "添加任务")
	tt.Type("保留输入")
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("取单上轨") || a.taskTitle != "保留输入" || !a.taskEditorOpen || len(a.tasks) != 1 {
		t.Fatal("occupied printer lost focus or draft")
	}
	a.cancelTaskEdit()
	a.tasks = nil
	a.taskFocus = ""
	tt.Frame()
	click(t, tt, "添加任务")
	click(t, tt, "红单 · 贴条")
	click(t, tt, "任务内容")
	tt.Type("补充说明")
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("取下红单") {
		t.Fatal("red printer focus")
	}
	tt.Key(0, ui.KeyEnter)
	if !tt.Focused("取消选择") || a.selectedSlip == 0 {
		t.Fatal("collected slip focus")
	}
	a.taskFocus = "printer"
	a.restoreScope("other")
	if a.taskFocus != "" {
		t.Fatal("focus crossed scope")
	}
}

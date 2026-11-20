package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTaskStationsSlipsAndScopePersistence(t *testing.T) {
	a := newDesktop()
	a.live = true
	a.tasks = nil
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.activateIdentity("owner")
	a.taskTitle = "检查新曲"
	a.taskItems = "试听\n导出"
	a.saveTask()
	if len(a.tasks) != 1 || a.tasks[0].Station != "printer" || len(a.tasks[0].Sessions) != 0 {
		t.Fatal("print started timer")
	}
	id := a.tasks[0].ID
	a.taskTitle = "不能覆盖"
	a.saveTask()
	if len(a.tasks) != 1 || a.taskTitle == "" {
		t.Fatal("occupied printer lost paper or draft")
	}
	a.hangTask(id)
	a.hangTask(id)
	if len(a.tasks[0].Sessions) != 1 {
		t.Fatal("duplicate hang created concurrent timers")
	}
	a.archiveTask(id)
	if a.tasks[0].Archived {
		t.Fatal("active task archived")
	}
	a.taskTitle = "补充说明"
	a.redPaper = true
	a.taskDue = "invalid-hidden-date"
	a.saveTask()
	if len(a.slips) != 1 {
		t.Fatal("red slip not printed")
	}
	slipID := a.slips[0].ID
	a.attachSlip(slipID, id)
	if len(a.slips) != 1 {
		t.Fatal("uncollected slip moved")
	}
	a.collectSlip(slipID)
	a.attachSlip(slipID, id)
	a.attachSlip(slipID, id)
	if len(a.slips) != 0 || len(a.tasks[0].Slips) != 1 {
		t.Fatal("attach duplicate/lost")
	}
	a.detachSlip(id, slipID)
	if len(a.tasks[0].Slips) != 0 || len(a.slips) != 1 {
		t.Fatal("detach lost paper")
	}
	a.attachSlip(slipID, id)
	a.setTaskItem(id, 0, "试听", true)
	a.stampTask(id)
	if !a.tasks[0].Done || a.tasks[0].Station != "clock" || a.tasks[0].Sessions[0].End == 0 {
		t.Fatal("stamp failed to stop timer")
	}
	a.redPaper = false
	a.taskDue = ""
	a.taskTitle = "另一张"
	a.saveTask()
	second := a.tasks[1].ID
	a.hangTask(second)
	a.stampTask(second)
	if a.tasks[1].Done || a.taskError == "" {
		t.Fatal("occupied clock accepted second ticket")
	}
	a.hangTask(id)
	if !a.tasks[0].Done || len(a.tasks[0].Sessions) != 1 {
		t.Fatal("collect stamped ticket resumed")
	}
	a.archiveTask(id)
	a.hangTask(id)
	if a.tasks[0].Done || a.tasks[0].Archived || len(a.tasks[0].Sessions) != 2 {
		t.Fatal("restore did not resume")
	}
	a.moveTask(second, id)
	if a.tasks[0].ID != second || a.tasks[1].ID != id {
		t.Fatal("reorder failed")
	}
	a.editTask(id)
	a.saveTask()
	if !a.tasks[1].Items[0].Done {
		t.Fatal("edit lost subitem state")
	}
	a.deleteTask(second)
	a.taskTitle = "private draft"
	a.editingTask = id
	a.taskEditorOpen = true
	a.selectedSlip = slipID
	a.activateIdentity("other")
	if len(a.tasks) != 0 || len(a.slips) != 0 || a.deletedTask != nil || a.taskEditorOpen || a.taskTitle != "" || a.selectedSlip != 0 {
		t.Fatal("task state leaked across identities")
	}
	a.undoDelete()
	if len(a.tasks) > 0 {
		t.Fatal("undo resurrected other identity data")
	}
	a.activateIdentity("owner")
	b := newDesktop()
	b.live = true
	b.serverURL = a.serverURL
	b.roomName = a.roomName
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	b.activateIdentity("owner")
	if len(b.tasks) != 1 || len(b.tasks[0].Slips) != 1 || len(b.tasks[0].Sessions) != 2 || !b.tasks[0].Items[0].Done || b.nextSlipID <= slipID {
		t.Fatalf("reload lost state: %+v", b.tasks)
	}
}

func TestTaskDragClockAndIdentityBoundary(t *testing.T) {
	a := newDesktop()
	a.activeScope = "one"
	a.panel = "tasks"
	a.tasks = []task{{ID: 1, Title: "拖动验证", Sessions: []taskSession{{Start: time.Now().Unix() - 60}}}}
	tt := ui.NewTester(a.view, 1200, 780)
	drag := func() {
		t.Helper()
		from, ok := tt.Find("拖动任务 1")
		if !ok {
			t.Fatal("missing hanger")
		}
		to, _ := tt.Find("打卡钟")
		x, y := from.X+from.W/2, from.Y+from.H-10
		tt.Press(x, y)
		tt.Move(x+12, y)
		tt.Move(to.X+to.W/2, to.Y+to.H/2)
		tt.Release(to.X+to.W/2, to.Y+to.H/2)
	}
	drag()
	if a.tasks[0].Station != "clock" || !a.tasks[0].Done {
		t.Fatal("pointer drag did not stamp ticket")
	}
	tt.Frame()
	a.hangTask(1)
	a.hangTask(1)
	tt.Frame()
	if a.tasks[0].Done {
		t.Fatal("test setup did not resume task")
	}
	from, _ := tt.Find("拖动任务 1")
	to, _ := tt.Find("打卡钟")
	x, y := from.X+from.W/2, from.Y+from.H-10
	tt.Press(x, y)
	tt.Move(x+12, y)
	a.activeScope = "two"
	tt.Frame()
	tt.Move(to.X+to.W/2, to.Y+to.H/2)
	tt.Release(to.X+to.W/2, to.Y+to.H/2)
	if a.tasks[0].Done || a.tasks[0].Station != "" {
		t.Fatalf("old identity drag mutated new identity: %+v", a.tasks[0])
	}
}

func TestTaskReferenceSnapshots(t *testing.T) {
	dir := os.Getenv("NIGHTCORD_SNAPSHOTS")
	if dir == "" {
		t.Skip("explicit screenshot capture")
	}
	for _, width := range []int{1200, 900, 760} {
		for _, variant := range []string{"empty", "filled", "printed", "clock", "red"} {
			a := newDesktop()
			a.panel = "tasks"
			a.tasks = nil
			a.classicMembers = true
			a.applyAppearance()
			height := 780
			if width == 760 {
				height = 540
			}
			at := time.Date(2026, 11, 18, 15, 30, 0, 0, time.Local).Unix()
			if variant != "empty" {
				a.tasks = []task{{ID: 1, Title: "检查新曲", Operator: "K", Created: at, Due: "2026-11-25", Items: []taskItem{{Text: "试听", Done: true}, {Text: "导出"}}, Sessions: []taskSession{{Start: at, End: at + 900}, {Start: at + 1800}}}}
			}
			if variant == "printed" {
				a.tasks[0].Station = "printer"
				a.tasks[0].Sessions = nil
			}
			if variant == "clock" {
				a.tasks[0].Station = "clock"
				a.tasks[0].Done = true
				a.tasks[0].Sessions[1].End = at + 2100
			}
			if variant == "red" {
				a.slips = []taskSlip{{ID: 1, Text: "补充说明", Created: at, Station: "printer"}}
			}
			tt := ui.NewTester(a.view, width, height)
			tt.Frame()
			tt.Frame()
			tt.Advance(300 * time.Millisecond)
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("tasks-%s-%d.png", variant, width)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestRedSlipPointerDropAndCheckbox(t *testing.T) {
	a := newDesktop()
	a.panel = "tasks"
	a.tasks = []task{{ID: 1, Title: "接收红单", Items: []taskItem{{Text: "试听"}}}}
	a.slips = []taskSlip{{ID: 8, Text: "补充说明"}}
	tt := ui.NewTester(a.view, 1200, 780)
	from, ok := tt.Find("拖动红单 8")
	if !ok {
		t.Fatal("missing red slip")
	}
	to, ok := tt.Find("任务纸 1")
	if !ok {
		t.Fatal("missing task")
	}
	x, y := from.X+from.W/2, from.Y+from.H/2
	tx, ty := to.X+to.W/2, min(to.Y+50, float32(740))
	tt.Press(x, y)
	tt.Move(x+12, y)
	tt.Move(tx, ty)
	tt.Release(tx, ty)
	if len(a.slips) != 0 || len(a.tasks[0].Slips) != 1 {
		t.Fatal("red slip drag did not attach")
	}
	taskClick(t, tt, "任务 1 子项 0")
	if !a.tasks[0].Items[0].Done {
		t.Fatal("native checkbox did not update task")
	}
	taskClick(t, tt, "取下红单 8")
	if len(a.slips) != 1 || len(a.tasks[0].Slips) != 0 {
		t.Fatal("detach button lost slip")
	}
}

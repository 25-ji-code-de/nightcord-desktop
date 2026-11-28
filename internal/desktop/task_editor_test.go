package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTaskTerminalScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 600, 760, 1200} {
		for _, state := range []string{"new", "filled", "red", "edit"} {
			t.Run(fmt.Sprintf("%s/%d", state, width), func(t *testing.T) {
				a := newDesktop()
				a.panel = "tasks"
				a.tasks = nil
				a.messages = nil
				a.classicMembers = true
				a.applyAppearance()
				a.nextTaskID = 1
				a.openTaskEditor()
				if state != "new" {
					a.taskTitle = "检查新曲的混音与导出"
				}
				if state == "filled" || state == "edit" {
					a.taskDue = "2026-12-01"
					a.taskOperator = "雪"
					a.taskItems = "试听混音\n核对歌词\n导出最终版本"
					a.taskOptions = true
				}
				if state == "red" {
					a.redPaper = true
					a.taskTitle = "下一版补充封面与歌词。"
				}
				if state == "edit" {
					a.editingTask = 7
					a.tasks = []task{{ID: 7, Title: "修改任务", Operator: "原操作人"}}
				}
				tt := ui.NewTesterWith(a.view, width, 780, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Press(float32(width)-1, 0)
				tt.Release(float32(width)-1, 0)
				form, ok := tt.Find("任务录入终端")
				if !ok {
					t.Fatal("missing terminal")
				}
				a.taskPanelScroll.Y += form.Y - 48
				tt.Frame()
				form, _ = tt.Find("任务录入终端")
				screen, _ := tt.Find("任务录入屏幕")
				bar, _ := tt.Find("任务终端操作区")
				if form.X < 0 || form.X+form.W > float32(width) {
					t.Fatal("form overflow", form)
				}
				if bar.Y+bar.H > screen.Y+screen.H+1 {
					t.Fatal("keyboard not inside screen", screen, bar)
				}
				if bar.Y < screen.Y {
					t.Fatal("keyboard before screen", screen, bar)
				}
				a.taskEditorScroll.Y = 10000
				tt.Frame()
				after, _ := tt.Find("任务终端操作区")
				if after != bar {
					t.Fatal("fields moved fixed keyboard", bar, after)
				}
				a.taskEditorScroll.Y = 0
				tt.Frame()
				// Match the web fixture's blurred editor; no additional content is injected.
				tt.Press(float32(width)-1, 0)
				tt.Release(float32(width)-1, 0)
				for _, label := range []string{"任务录入终端", "任务录入屏幕", "待印内容", "任务字段", "任务终端操作区", "任务内容", "截止日期", "任务子项"} {
					if r, ok := tt.Find(label); ok {
						t.Log(label, r)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("task-editor-%s-%d", state, width))
			})
		}
	}
}

func TestTaskTerminalKeyboardValidationAndReset(t *testing.T) {
	a := newDesktop()
	a.panel = "tasks"
	a.tasks = nil
	a.nextTaskID = 1
	tt := ui.NewTester(a.view, 1200, 900)
	click(t, tt, "添加任务")
	if !tt.Focused("任务内容") || a.taskOperator != a.nickname || a.taskTitle != "" {
		t.Fatal("new terminal", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	if a.taskError == "" || !tt.Focused("任务内容") || !a.taskEditorOpen {
		t.Fatal("empty title focus")
	}
	tt.Type("检查混音")
	if a.taskError != "" {
		t.Fatal("input did not clear error")
	}
	click(t, tt, "选择截止日期")
	tt.Key(0, ui.KeyEscape)
	if a.taskCalendar || !a.taskEditorOpen || !tt.Focused("截止日期") {
		t.Fatal("calendar Escape closed terminal")
	}
	tt.Type("2026-99-99")
	tt.Key(0, ui.KeyEnter)
	if a.taskError == "" || !tt.Focused("截止日期") {
		t.Fatal("invalid date focus")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2026-12-01")
	click(t, tt, "操作人和清单")
	click(t, tt, "操作人")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type(strings.Repeat("界", 61))
	if len([]rune(a.taskOperator)) != 60 {
		t.Fatal("operator max length", utf16Length(a.taskOperator), tt.Focused("操作人"), a.taskOperator)
	}
	a.taskItems = strings.Repeat("清单\n", 31)
	a.saveTask()
	tt.Frame()
	if !a.taskOptions || !tt.Focused("任务子项") || a.taskError == "" {
		t.Fatal("invalid checklist focus")
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("试听\n导出")
	taskClick(t, tt, "红单 · 贴条")
	tt.Key(0, ui.KeyLeft)
	if a.redPaper || !tt.Focused("黑单 · 任务") {
		t.Fatal("radio arrow navigation", a.redPaper, a.taskPaperFocus, tt.Focused("黑单 · 任务"), tt.Focused("红单 · 贴条"))
	}
	tt.Key(0, ui.KeyRight)
	if !a.redPaper || !tt.Focused("红单 · 贴条") || tt.HasText("截止日期（可选）") {
		t.Fatal("red fields still visible")
	}
	taskClick(t, tt, "交印")
	if a.taskEditorOpen || a.redPaper || a.taskOptions || a.taskDue != "" || a.taskItems != "" || len(a.slips) != 1 || !tt.Focused("取下红单") {
		t.Fatal("red submit reset/focus")
	}
	taskClick(t, tt, "取下红单")
	taskClick(t, tt, "添加任务")
	if a.redPaper || a.taskOptions || !tt.HasText("新任务") {
		t.Fatal("new order retained red mode")
	}
	tt.Type(strings.Repeat("😀", 101))
	if utf16Length(a.taskTitle) != 200 {
		t.Fatal("UTF-16 title limit", utf16Length(a.taskTitle))
	}
	tt.Key(0, ui.KeyEscape)
	if a.taskEditorOpen || a.taskTitle != "" || !tt.Focused("添加任务") {
		t.Fatal("Escape reset/focus")
	}
}

func TestTaskOperatorPersistenceAndRoomIsolation(t *testing.T) {
	a := newDesktop()
	a.live = true
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.activateIdentity("owner")
	a.openTaskEditor()
	a.taskTitle = "公共任务"
	a.taskOperator = " 雪 "
	a.saveTask()
	if a.tasks[0].Operator != "雪" || a.taskLastOperator != "雪" {
		t.Fatal("operator not normalized")
	}
	a.openTaskEditor()
	if a.taskOperator != "雪" {
		t.Fatal("operator not remembered")
	}
	a.cancelTaskEdit()
	a.pass = &passSession{profile: roomProfile{ID: "owner"}}
	a.enterManagedTaskScope("one")
	a.openTaskEditor()
	if a.taskOperator == "雪" {
		t.Fatal("public operator leaked to managed room")
	}
	a.taskTitle = "用户房任务"
	a.taskOperator = "Amia"
	a.saveTask()
	a.leaveManagedTaskScope()
	a.openTaskEditor()
	if a.taskOperator != "雪" {
		t.Fatal("public operator lost")
	}
	a.cancelTaskEdit()
	a.enterManagedTaskScope("one")
	a.openTaskEditor()
	if a.taskOperator != "Amia" {
		t.Fatal("managed operator lost")
	}
	a.cancelTaskEdit()
	a.persist()
	b := newDesktop()
	b.live = true
	b.serverURL = a.serverURL
	b.roomName = a.roomName
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	b.activateIdentity("owner")
	b.openTaskEditor()
	if b.taskOperator != "雪" {
		t.Fatal("public reload", b.taskOperator)
	}
	b.cancelTaskEdit()
	b.pass = &passSession{profile: roomProfile{ID: "owner"}}
	b.enterManagedTaskScope("one")
	b.openTaskEditor()
	if b.taskOperator != "Amia" {
		t.Fatal("managed reload", b.taskOperator)
	}
	b.editTask(b.tasks[0].ID)
	b.taskOperator = "修改专用"
	b.saveTask()
	b.openTaskEditor()
	if b.taskOperator != "Amia" {
		t.Fatal("editing overwrote operator default")
	}
}

func TestTaskTerminalResizeRetainsDraft(t *testing.T) {
	a := newDesktop()
	a.panel = "tasks"
	a.tasks = nil
	a.openTaskEditor()
	a.taskTitle = "未提交"
	a.taskItems = "保留清单"
	a.taskOptions = true
	tt := ui.NewTester(a.view, 1200, 900)
	for _, size := range [][2]int{{360, 640}, {760, 320}, {1200, 900}} {
		tt.SetSize(size[0], size[1])
		tt.Advance(20 * time.Millisecond)
		if a.taskTitle != "未提交" || a.taskItems != "保留清单" || !a.taskEditorOpen {
			t.Fatal("resize lost draft")
		}
		r, _ := tt.Find("任务录入屏幕")
		if r.H <= 0 {
			t.Fatal("short viewport collapsed screen", r)
		}
	}
}

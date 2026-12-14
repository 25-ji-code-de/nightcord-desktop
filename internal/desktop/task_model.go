package desktop

import (
	"strings"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/taskboard"
	"github.com/egoist/mygo/ui"
)

type taskBoardState struct {
	tasks                                                []task
	slips                                                []taskSlip
	nextTaskID                                           int
	nextSlipID, selectedSlip                             int
	deletedTask                                          *task
	deletedIndex                                         int
	taskOpenHandle                                       ui.Handle
	taskEditorOpen, archiveOpen                          bool
	taskScroll                                           ui.ScrollState
	taskFocus                                            string
	taskTitle, taskDue, taskError                        string
	taskFilter                                           int
	editingTask                                          int
	redPaper                                             bool
	taskOperator, taskItems                              string
	taskOptions                                          bool
	taskLastOperator, taskPaperFocus                     string
	taskCalendar                                         bool
	taskCalendarDay                                      time.Time
	taskPanelScroll, taskEditorScroll, taskPreviewScroll ui.ScrollState
	clockMinute                                          string
	clockSVG                                             *ui.SVG
}

type task = taskboard.Task
type taskSlip = taskboard.Slip
type taskItem = taskboard.Item
type taskSession = taskboard.Session

type taskDrag struct {
	ID    int
	Scope string
	Slip  bool
}

func (board *taskBoardState) stationOccupied(station string) bool {
	return taskboard.StationOccupied(board.tasks, board.slips, station)
}

func (a *taskBoardState) validTaskEdit(title, due, operator string, lines []string, red bool) bool {
	if title == "" {
		a.taskError, a.taskFocus = "请输入任务内容", "field-title"
		return false
	}
	if utf16Length(title) > 200 {
		a.taskError, a.taskFocus = "任务或红单内容最多 200 个字符", "field-title"
		return false
	}
	if !red {
		if utf16Length(operator) > 60 {
			a.taskError, a.taskFocus, a.taskOptions = "操作人最多 60 个字符", "field-operator", true
			return false
		}
		for _, line := range lines {
			if utf16Length(line) > 120 || len(lines) > 30 {
				a.taskError, a.taskFocus, a.taskOptions = "子项最多 30 行，每行最多 120 个字符", "field-items", true
				return false
			}
		}
		if !validDate(due) {
			a.taskError, a.taskFocus = "截止日期格式应为 YYYY-MM-DD", "field-due"
			return false
		}
	}
	if a.editingTask == 0 {
		if red && len(a.slips) >= 200 {
			a.taskError = "红单已达到 200 张上限"
			return false
		}
		if !red && len(a.tasks) >= 200 {
			a.taskError = "任务已达到 200 张上限"
			return false
		}
		if a.stationOccupied("printer") {
			a.taskError, a.taskFocus = "出纸口有一张待取的单。取单后可继续交印。", "printer"
			return false
		}
	}
	return true
}

func (a *desktop) saveTask() {
	title, due, operator := strings.TrimSpace(a.taskTitle), strings.TrimSpace(a.taskDue), strings.TrimSpace(a.taskOperator)
	red := a.editingTask == 0 && a.redPaper
	lines := taskboard.ItemLines(a.taskItems)
	if !a.validTaskEdit(title, due, operator, lines, red) {
		return
	}
	if red {
		a.slips = append(a.slips, taskSlip{ID: a.nextSlipID, Text: title, Created: time.Now().Unix(), Station: "printer"})
		a.nextSlipID++
		a.taskFocus = "printer"
	} else if a.editingTask != 0 {
		found := false
		for i := range a.tasks {
			if a.tasks[i].ID != a.editingTask {
				continue
			}
			found = true
			a.tasks[i].Edit(title, due, operator, lines)
		}
		if !found {
			a.taskError = "该任务已删除，请取消编辑。"
			return
		}
		a.taskFocus = "open"
	} else {
		created := task{ID: a.nextTaskID, Created: time.Now().Unix(), Station: "printer"}
		created.Edit(title, due, operator, lines)
		a.tasks = append(a.tasks, created)
		a.nextTaskID++
		a.taskLastOperator = operator
		a.taskFocus = "printer"
	}
	a.cancelTaskEdit()
	a.persist()
}

func (a *desktop) deleteTask(id int) {
	for i, t := range a.tasks {
		if t.ID != id {
			continue
		}
		a.deletedTask, a.deletedIndex = &t, i
		a.taskFocus = "undo"
		a.tasks = append(a.tasks[:i], a.tasks[i+1:]...)
		if a.editingTask == id {
			a.cancelTaskEdit()
		}
		a.persist()
		return
	}
}

func (a *desktop) undoDelete() {
	if a.deletedTask == nil || len(a.tasks) >= 200 {
		return
	}
	i := min(a.deletedIndex, len(a.tasks))
	a.tasks = append(a.tasks, task{})
	copy(a.tasks[i+1:], a.tasks[i:])
	a.tasks[i], a.deletedTask = *a.deletedTask, nil
	a.focusRestoredTask(a.tasks[i])
	a.persist()
}

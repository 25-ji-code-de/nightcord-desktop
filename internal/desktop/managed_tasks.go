package desktop

import (
	"github.com/25-ji-code-de/nightcord-desktop/internal/taskboard"
	"github.com/egoist/mygo/ui"
)

// Tasks remain local and scoped to identity + room. Managed chat history is
// never copied into this persisted task-only scope.
func (a *desktop) currentTaskScope() string {
	if a.managedTaskKey != "" {
		return a.managedTaskKey
	}
	return a.activeScope
}
func (a *taskBoardState) taskSnapshot() savedScope {
	return savedScope{TaskOperator: a.taskLastOperator, Tasks: a.tasks, Slips: a.slips, NextTaskID: a.nextTaskID, NextSlipID: a.nextSlipID}
}
func (a *taskBoardState) resetTaskEditor(operator string) {
	a.taskLastOperator = operator
	a.taskOptions, a.redPaper, a.taskCalendar = false, false, false
	a.taskPanelScroll, a.taskEditorScroll, a.taskPreviewScroll = ui.ScrollState{}, ui.ScrollState{}, ui.ScrollState{}
	a.taskEditorOpen, a.archiveOpen = false, false
	a.taskTitle, a.taskDue, a.taskItems, a.taskOperator, a.taskError = "", "", "", "", ""
	a.editingTask, a.taskFilter = 0, 0
	a.deletedTask = nil
	a.taskScroll = ui.ScrollState{}
	a.taskFocus = ""
}

func (a *taskBoardState) applyTaskSnapshot(scope savedScope) {
	a.resetTaskEditor(scope.TaskOperator)
	a.tasks = append([]task(nil), scope.Tasks...)
	a.slips = append([]taskSlip(nil), scope.Slips...)
	a.selectedSlip = 0
	a.nextTaskID, a.nextSlipID = taskboard.NextIDs(a.tasks, a.slips, scope.NextTaskID, scope.NextSlipID)
}

func (a *desktop) enterManagedTaskScope(id string) {
	if a.devFeatures || a.pass == nil {
		return
	}
	key := scopeKey(a.serverURL, "managed-tasks:"+id, a.pass.profile.ID)
	if a.managedTaskKey == key {
		return
	}
	a.leaveManagedTaskScope()
	snapshot := a.taskSnapshot()
	a.publicTasks = &snapshot
	a.managedTaskKey = key
	a.applyTaskSnapshot(a.scopes[key])
}
func (a *desktop) leaveManagedTaskScope() {
	if a.managedTaskKey == "" {
		return
	}
	a.scopes[a.managedTaskKey] = a.taskSnapshot()
	a.managedTaskKey = ""
	if a.publicTasks != nil {
		a.applyTaskSnapshot(*a.publicTasks)
		a.publicTasks = nil
	}
}

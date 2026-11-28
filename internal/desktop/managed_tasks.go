package desktop

import "github.com/egoist/mygo/ui"

// Tasks remain local and scoped to identity + room. Managed chat history is
// never copied into this persisted task-only scope.
func (a *desktop) currentTaskScope() string {
	if a.managedTaskKey != "" {
		return a.managedTaskKey
	}
	return a.activeScope
}
func (a *desktop) taskSnapshot() savedScope {
	return savedScope{TaskOperator: a.taskLastOperator, Tasks: a.tasks, Slips: a.slips, NextTaskID: a.nextTaskID, NextSlipID: a.nextSlipID}
}
func (a *desktop) applyTaskSnapshot(s savedScope) {
	a.taskLastOperator = s.TaskOperator
	a.taskOptions, a.redPaper, a.taskCalendar = false, false, false
	a.taskPanelScroll, a.taskEditorScroll, a.taskPreviewScroll = ui.ScrollState{}, ui.ScrollState{}, ui.ScrollState{}
	a.tasks = append([]task(nil), s.Tasks...)
	a.slips = append([]taskSlip(nil), s.Slips...)
	a.nextTaskID = max(1, s.NextTaskID)
	a.nextSlipID = max(1, s.NextSlipID)
	for _, t := range a.tasks {
		a.nextTaskID = max(a.nextTaskID, t.ID+1)
		for _, slip := range t.Slips {
			a.nextSlipID = max(a.nextSlipID, slip.ID+1)
		}
	}
	for _, slip := range a.slips {
		a.nextSlipID = max(a.nextSlipID, slip.ID+1)
	}
	a.taskEditorOpen, a.archiveOpen = false, false
	a.taskTitle, a.taskDue, a.taskItems, a.taskOperator, a.taskError = "", "", "", "", ""
	a.editingTask, a.taskFilter, a.selectedSlip = 0, 0, 0
	a.deletedTask = nil
	a.taskScroll = ui.ScrollState{}
	a.taskFocus = ""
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

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

// Pending focus names survive moving a ticket between the printer, rail and
// drawer. They are cleared with the room/identity's local task state.
func (a *desktop) focusTaskControl(e ui.Element, key string) ui.Element {
	if a.taskFocus == key {
		e.Focus()
		a.taskFocus = ""
	}
	return e
}
func (a *desktop) taskButtonFocus(e ui.Element, label string) {
	key := map[string]string{"添加任务": "open", "取单上轨": "printer", "取下红单": "printer", "取回挂单": "clock"}[label]
	if strings.HasPrefix(label, "完成任务 ") {
		key = "ticket:" + strings.TrimPrefix(label, "完成任务 ")
	}
	if key != "" {
		a.focusTaskControl(e, key)
	}
}
func (a *desktop) focusRestoredTask(t task) {
	switch {
	case t.Station != "":
		a.taskFocus = t.Station
	case t.Archived:
		a.archiveOpen = true
		a.taskFocus = fmt.Sprintf("ticket:%d", t.ID)
	default:
		a.taskFilter = 0
		a.taskFocus = fmt.Sprintf("ticket:%d", t.ID)
	}
}
func (a *desktop) taskRailKeys(rail ui.Element) {
	if !rail.Focused() {
		return
	}
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd} {
		rail.OnShortcut(0, key, func() {
			if !rail.Focused() {
				return
			}
			x := a.taskScroll.X
			switch key {
			case ui.KeyLeft:
				x -= 160
			case ui.KeyRight:
				x += 160
			case ui.KeyHome:
				x = 0
			case ui.KeyEnd:
				x = a.taskScroll.MaxX
			}
			animation := ui.Smooth
			if key == ui.KeyHome || key == ui.KeyEnd {
				animation = ui.Animation{Duration: time.Nanosecond}
			}
			a.taskScroll.ScrollTo(max(0, min(x, a.taskScroll.MaxX)), 0, animation)
		})
	}
}

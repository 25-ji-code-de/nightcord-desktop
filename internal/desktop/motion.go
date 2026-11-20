package desktop

import (
	"github.com/egoist/mygo/ui"
	"time"
)

// Durations and curves come from css/navigation.css and css/app-shell.css.
func hoverMotion(ms int) ui.ElementTransition {
	return ui.ElementTransition{Duration: time.Duration(ms) * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1), Colors: true}
}
func pickerMotion() ui.ElementTransition {
	return ui.ElementTransition{Duration: 200 * time.Millisecond, ExitDuration: 180 * time.Millisecond, Ease: ui.CubicBezier(.2, .7, .3, 1), Enter: &ui.Motion{X: -10}, Exit: &ui.Motion{X: -10}, Colors: true}
}
func profileMotion() ui.ElementTransition {
	return ui.ElementTransition{Duration: 300 * time.Millisecond, ExitDuration: 150 * time.Millisecond, Ease: ui.CubicBezier(.2, .8, .2, 1), Enter: &ui.Motion{Y: 16, Scale: .98}, Exit: &ui.Motion{Y: 8, Scale: .99}, Colors: true}
}

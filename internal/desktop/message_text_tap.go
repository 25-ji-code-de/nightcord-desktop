package desktop

import (
	"github.com/egoist/mygo/ui"
	"math"
)

// Text selection owns pointer input, so a parent click action cannot see a
// simple tap in selectable text. Observe without consuming the drag or copy.
func observeMessageTextTap(c *ui.Context, block ui.Element, tap func()) {
	type press struct {
		armed, pending bool
		x, y           float32
	}
	state := ui.Local(block, "message-text-tap", func() press { return press{} })
	if state.pending {
		state.pending = false
		if len(block.SelectedTexts()) == 0 {
			tap()
			c.Invalidate()
		}
	}
	block.ObserveInput(func(e ui.InputEvent) {
		if e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.InputPointerDown:
			state.armed = e.Clicks <= 1
			state.x, state.y = e.X, e.Y
		case ui.InputPointerUp:
			armed := state.armed
			state.armed = false
			if armed && !e.Canceled && math.Abs(float64(e.X-state.x)) < 4 && math.Abs(float64(e.Y-state.y)) < 4 {
				state.pending = true
			}
		}
	})
}

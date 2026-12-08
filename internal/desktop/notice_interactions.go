package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// main's AlertBanner accepts a horizontal touch release, in either direction.
// Mentions and replies have separate lifetimes and do not register this gesture.
func (a *desktop) noticeSwipe(c *ui.Context, card ui.Element, n *alertNotice) {
	touches := card.Touches()
	if persistentNotice(n) || a.windowAway || a.background.hidden || len(touches) != 1 {
		n.swipeID = 0
		return
	}
	touch := touches[0]
	switch touch.Phase {
	case ui.TouchBegan:
		n.swipeID = touch.ID
	case ui.TouchCanceled:
		n.swipeID = 0
	case ui.TouchEnded:
		started := n.swipeID == touch.ID
		n.swipeID = 0
		// Raw touches follow a finger outside the card, while main's pointerup
		// listener belongs to the card. Require a release inside its bounds.
		r := card.Bounds()
		if started && touch.X >= 0 && touch.Y >= 0 && touch.X < r.W && touch.Y < r.H &&
			math.Abs(float64(touch.X-touch.StartX)) > 70 && math.Abs(float64(touch.Y-touch.StartY)) < 45 {
			n.focused = card.FocusWithin()
			a.dismissMainNotice(c, n, false)
		}
	}
}

// Use separate animations for main's 180ms ease-out entrance and 150ms ease
// color transitions. Resizing/repositioning the card must not animate its layout.
func noticeEntrance(c *ui.Context, card ui.Element) {
	started := ui.Local(card, "notice-entered-at", func() time.Time { return c.Now() })
	progress := float32(1)
	if !c.Preferences().ReduceMotion {
		progress = min(float32(1), max(float32(0), float32(c.Now().Sub(*started))/float32(180*time.Millisecond)))
	}
	if progress < 1 {
		c.After(min(16*time.Millisecond, 180*time.Millisecond-c.Now().Sub(*started)))
	}
	progress = ui.CubicBezier(0, 0, .58, 1)(progress)
	card.Opacity(progress).Translate(0, -6*(1-progress))
}

func noticeColor(c *ui.Context, element ui.Element, key string, target ui.Color) ui.Color {
	animation := ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1)}
	// The root view disables all animations for prefers-reduced-motion.
	return element.AnimateColor(key, target, animation)
}

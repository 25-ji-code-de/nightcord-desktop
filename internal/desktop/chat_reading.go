package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// A bookmark is scoped by server, room and identity with the saved public log.
// IDs refer to durable messages only; system notices and AI previews are skipped.
type readingBookmark struct {
	ID     int     `json:"id"`
	Offset float32 `json:"offset"`
}

var readingUpIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 19V5m-5 5 5-5 5 5"/></svg>`))
var readingDownIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14m-5-5 5 5 5-5"/></svg>`))

type chatReadingState struct {
	previous, current   readingBookmark
	unread, firstUnread int
	scroll              ui.ScrollState
	bounds              ui.Rect
	rows                map[int]ui.Rect
	lastY               float32
	mounted, engaged    bool
	dirtyAt             time.Time
	pending             readingBookmark
	pendingAt           time.Time
}

// main's scroll listener uses a strict 150px threshold for attention and
// following new messages. Keep ListState.AtEnd for physical scroll/bookmarks.
func readingNearBottom(list *ui.ListState, r *chatReadingState) bool {
	if r.pending.ID > 0 {
		return false
	}
	return list.AtEnd() || r.mounted && r.bounds.H > 0 && r.scroll.MaxY-r.scroll.Y < 150
}

func validReadingBookmark(p readingBookmark) bool {
	return p.ID > 0 && !math.IsNaN(float64(p.Offset)) && !math.IsInf(float64(p.Offset), 0) && math.Abs(float64(p.Offset)) <= 100000
}
func (a *desktop) readingIndex(id int) int {
	for i, m := range a.messages {
		if m.id == id && !m.system {
			return i
		}
	}
	return -1
}
func (a *desktop) savedReading() readingBookmark {
	if validReadingBookmark(a.reading.current) {
		return a.reading.current
	}
	if validReadingBookmark(a.reading.previous) {
		return a.reading.previous
	}
	return readingBookmark{}
}
func (a *desktop) readingVisible() bool {
	return a.panel == "chat" && !a.windowAway && !a.settingsOpen && !a.profileOpen && !a.loginOpen && !a.drawerOpen && !a.voiceOpen && !a.imageOpen
}
func (a *desktop) observeReading(c *ui.Context) {
	r := &a.reading
	if !a.readingVisible() {
		return
	}
	if r.pending.ID > 0 {
		if r.pendingAt.IsZero() {
			r.pendingAt = c.Now().Add(30 * time.Millisecond)
			c.After(30 * time.Millisecond)
			return
		}
		if c.Now().Before(r.pendingAt) {
			c.After(r.pendingAt.Sub(c.Now()))
			return
		}
		if row, ok := r.rows[r.pending.ID]; ok {
			r.scroll.Y += row.Y - r.bounds.Y - r.pending.Offset
		}
		r.pending = readingBookmark{}
		r.pendingAt = time.Time{}
		c.Invalidate()
		return
	}
	if r.mounted && math.Abs(float64(r.scroll.Y-r.lastY)) > .5 {
		// Opening a saved room shows latest first; this alone must not replace the old bookmark.
		if !a.list.AtEnd() {
			r.engaged = true
		}
		r.dirtyAt = c.Now().Add(180 * time.Millisecond)
	}
	r.mounted = true
	r.lastY = r.scroll.Y
	if readingNearBottom(&a.list, r) {
		r.unread, r.firstUnread = 0, 0
	}
	if !r.dirtyAt.IsZero() {
		if c.Now().Before(r.dirtyAt) {
			c.After(r.dirtyAt.Sub(c.Now()))
			return
		}
		r.dirtyAt = time.Time{}
		if a.captureReading() {
			a.persist()
		}

	}
}

// Capture before leaving/closing as well as after the scroll debounce.
func (a *desktop) captureReading() bool {
	r := &a.reading
	if r.pending.ID > 0 || (!r.engaged && validReadingBookmark(r.previous)) {
		return false
	}
	candidate := readingBookmark{}
	for _, m := range a.messages {
		row, ok := r.rows[m.id]
		if ok && !m.system && m.id > 0 && row.Y+row.H > r.bounds.Y && row.Y < r.bounds.Y+r.bounds.H {
			candidate = readingBookmark{m.id, row.Y - r.bounds.Y}
		}
	}
	if validReadingBookmark(candidate) && candidate != r.current {
		r.current = candidate
		return true
	}
	return false
}
func (a *desktop) noteReadingArrival(m message, reasons []string) {
	if len(reasons) == 0 || a.viewingMessages("chat") {
		return
	}
	a.reading.unread++
	if a.reading.firstUnread == 0 {
		a.reading.firstUnread = m.id
	}
}
func (a *desktop) latestReading(c *ui.Context) {
	a.reading.engaged = true
	a.reading.unread, a.reading.firstUnread = 0, 0
	a.highlightID = 0
	a.list.ScrollToEnd()
	a.composer.Focus(c)
}
func (a *desktop) resumeReading(p readingBookmark) {
	index := a.readingIndex(p.ID)
	if index < 0 {
		return
	}
	a.reading.engaged = true
	a.list.ScrollTo(index, ui.Start)
	a.highlightID = p.ID
	a.highlightStarted = time.Time{}
	a.toolJumpFocusID = p.ID
	a.reading.pending = p
	a.reading.pendingAt = time.Time{}
	a.reading.dirtyAt = time.Time{}
}
func (a *desktop) readingTop(c *ui.Context) {
	r := &a.reading
	index := a.readingIndex(r.previous.ID)
	first, _ := a.list.Visible()
	if index < 0 || index >= first {
		return
	}
	a.readingTab(c, "回到上次读到的位置", true).Top(12).OnClick(func() { a.resumeReading(r.previous); r.previous = readingBookmark{} })
}
func (a *desktop) readingTab(c *ui.Context, label string, up bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).Absolute().Right(0).ZIndex(4).MinHeight(36).MaxWidthPercent(95).Padding(7, 14, 7, 12).Radius(18, 0, 0, 18).BorderWidth(1, 0, 1, 1).BorderColor(alpha(a.theme.AccentHover, .3)).Background(mix(a.theme.Text, a.theme.Accent, .06)).TextColor(a.colors.composer).Shadow(0, 2, 8, 0, alpha(a.colors.navigation, .16)).FocusRingColor(a.theme.AccentHover).FocusRingOffset(3).Transition(hoverMotion(150))
	if b.Hovered() {
		b.Background(mix(a.theme.Text, a.theme.Accent, .2))
	}
	return b.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			icon := readingDownIcon
			if up {
				icon = readingUpIcon
			}
			ui.Icon(c, icon).Size(15, 15)
			ui.Text(c, label).FontSize(13).FontWeight(500).LineHeight(20.0 / 13).Wrap()
		})
	})
}
func (a *desktop) readingBottom(c *ui.Context) {
	if readingNearBottom(&a.list, &a.reading) {
		return
	}
	if a.reading.unread > 0 {
		a.readingTab(c, fmt.Sprintf("%d 条新消息", a.reading.unread), false).Bottom(10).OnClick(func() {
			id := a.reading.firstUnread
			a.reading.unread, a.reading.firstUnread = 0, 0
			if a.readingIndex(id) >= 0 {
				a.resumeReading(readingBookmark{ID: id, Offset: 12})
			} else {
				a.latestReading(c)
			}
		})
		return
	}
	a.readingLatestControl(c, func() { a.latestReading(c) })
}

func (a *desktop) readingLatestControl(c *ui.Context, action func()) {
	ui.Row(c).Absolute().Left(0).Right(0).Bottom(8).ZIndex(4).Justify(ui.Center).Children(func() {
		b := ui.ButtonBase(c.Key("latest")).Label("跳到最新消息").MinWidth(200).MaxWidthPercent(92).MinHeight(32).Padding(5, 20).Radius(999).Border(1, alpha(a.theme.Accent, .22)).Background(mix(a.colors.composer, a.theme.Accent, .1)).Shadow(0, 3, 12, 0, alpha(a.colors.navigation, .18)).FocusRingColor(a.theme.Accent).Transition(hoverMotion(150)).OnClick(action)
		if b.Hovered() {
			b.Background(mix(a.colors.composer, a.theme.Accent, .25)).BorderColor(alpha(a.theme.Accent, .4))
		}
		b.Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "跳到最新消息").FontSize(13).FontWeight(500)
				ui.Icon(c, readingDownIcon).Size(14, 14).TextColor(a.theme.AccentHover)
			})
		})
	})
}

func mix(a, b ui.Color, amount float32) ui.Color {
	blend := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*amount + .5) }
	return ui.Color{R: blend(a.R, b.R), G: blend(a.G, b.G), B: blend(a.B, b.B), A: blend(a.A, b.A)}
}

package desktop

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Managed history stays on the server. Only a scoped sequence and its pixel
// offset are persisted; opening a room starts at latest until explicitly resumed.
type managedReadingState struct {
	chatReadingState
	scope         string
	visible       bool
	resumePending bool
}

func (a *desktop) ensureManagedReading() {
	d := &a.managedChat
	if a.devFeatures || d.auth == nil || !managedRoomID.MatchString(d.room.ID) {
		return
	}
	key := scopeKey(d.auth.server, "managed-reading:"+d.room.ID, d.auth.profile.ID)
	if d.reading.scope == key {
		return
	}
	a.saveManagedReading()
	d.reading = managedReadingState{scope: key}
	if previous := a.managedBookmarks[key]; validReadingBookmark(previous) {
		d.reading.previous = previous
	}
}
func (a *desktop) saveManagedReading() bool {
	r := &a.managedChat.reading
	p := r.current
	if !validReadingBookmark(p) {
		p = r.previous
	}
	if r.scope == "" || !validReadingBookmark(p) || a.managedBookmarks[r.scope] == p {
		return false
	}
	if a.managedBookmarks == nil {
		a.managedBookmarks = map[string]readingBookmark{}
	}
	a.managedBookmarks[r.scope] = p
	return true
}
func (a *desktop) captureManagedReading() {
	d := &a.managedChat
	r := &d.reading
	if a.devFeatures || !r.visible || !d.ready || d.blocked || d.visibilityRequired || r.pending.ID > 0 || !r.engaged && validReadingBookmark(r.previous) {
		return
	}
	for _, m := range d.messages {
		if row, ok := r.rows[int(m.Seq)]; ok && m.Seq > 0 && row.Y+row.H > r.bounds.Y && row.Y < r.bounds.Y+r.bounds.H {
			r.current = readingBookmark{ID: int(m.Seq), Offset: row.Y - r.bounds.Y}
		}
	}
}
func (a *desktop) flushManagedReading() {
	a.captureManagedReading()
	if a.saveManagedReading() {
		a.persist()
	}
}
func (a *desktop) observeManagedReading(c *ui.Context) {
	a.ensureManagedReading()
	d := &a.managedChat
	r := &d.reading
	if a.devFeatures || r.scope == "" {
		return
	}
	visible := a.panel == "room-chat" && d.auth == a.pass && d.ready && !d.blocked && !d.visibilityRequired && !a.windowAway && a.windowDialog() == ""
	if !visible {
		if r.visible {
			a.flushManagedReading()
		}
		r.visible = false
		return
	}
	r.visible = true
	if r.pending.ID > 0 {
		if d.jump.active {
			return
		}
		if d.jump.problem != "" || d.jump.highlight != int64(r.pending.ID) {
			if r.resumePending && !d.more && (d.jump.problem == "原消息未找到，可能已不在保留的历史中" || d.jump.problem == "历史未向前推进，请稍后重试") {
				r.previous = readingBookmark{}
				d.jump.problem = "上次阅读的消息已不在可用记录中。"
			}
			r.pending = readingBookmark{}
			r.resumePending = false
			return
		}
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
			if r.resumePending {
				r.previous = readingBookmark{}
			}
			r.pending = readingBookmark{}
			r.resumePending = false
			r.pendingAt = time.Time{}
			r.dirtyAt = c.Now().Add(180 * time.Millisecond)
			c.Invalidate()
		}
		return
	}
	if r.mounted && math.Abs(float64(r.scroll.Y-r.lastY)) > .5 {
		if !d.list.AtEnd() {
			r.engaged = true
		}
		r.dirtyAt = c.Now().Add(180 * time.Millisecond)
	}
	r.mounted, r.lastY = true, r.scroll.Y
	if readingNearBottom(&d.list, &r.chatReadingState) {
		r.unread, r.firstUnread = 0, 0
	}
	if !r.dirtyAt.IsZero() {
		if c.Now().Before(r.dirtyAt) {
			c.After(r.dirtyAt.Sub(c.Now()))
			return
		}
		r.dirtyAt = time.Time{}
		a.flushManagedReading()
	}
}
func (a *desktop) managedReadingTab(c *ui.Context) {
	d := &a.managedChat
	r := &d.reading
	if r.resumePending && r.pending.ID > 0 {
		a.readingTab(c, "正在加载上次阅读的位置…", true).Top(12).Disabled(true)
		return
	}
	if !validReadingBookmark(r.previous) || len(d.messages) == 0 || r.pending.ID != 0 {
		return
	}
	first, _ := d.list.Visible()
	if int64(r.previous.ID) < d.messages[0].Seq && !d.more {
		return
	}
	if first < 0 || first >= len(d.messages) || int64(r.previous.ID) >= d.messages[first].Seq {
		return
	}
	a.readingTab(c, "回到上次读到的位置", true).Top(12).Disabled(!d.ready).OnClick(func() {
		r.engaged = true
		r.resumePending = true
		r.pending, r.pendingAt = r.previous, time.Time{}
		a.locatePrivateMessage(int64(r.previous.ID), true)
		d.jump.reading = true
	})
}

func (a *desktop) noteManagedReadingArrival(m managedMessage, reasons []string) {
	if a.devFeatures || len(reasons) == 0 || a.viewingMessages("room-chat") {
		return
	}
	a.ensureManagedReading()
	r := &a.managedChat.reading
	r.unread++
	if r.firstUnread == 0 {
		r.firstUnread = int(m.Seq)
	}
}

func (a *desktop) latestManagedReading(c *ui.Context) {
	d := &a.managedChat
	d.reading.engaged = true
	d.reading.unread, d.reading.firstUnread = 0, 0
	d.reading.pending, d.reading.resumePending = readingBookmark{}, false
	a.cancelPrivateJump(true)
	d.jump = privateHistoryJump{}
	d.list.ScrollToEnd()
	d.composer.Focus(c)
}

func (a *desktop) managedReadingBottom(c *ui.Context) {
	d := &a.managedChat
	r := &d.reading
	if !d.ready || readingNearBottom(&d.list, &r.chatReadingState) || len(d.messages) == 0 {
		return
	}
	if r.unread > 0 {
		a.readingTab(c, fmt.Sprintf("%d 条新消息", r.unread), false).Bottom(10).OnClick(func() {
			id := r.firstUnread
			r.unread, r.firstUnread = 0, 0
			for _, m := range d.messages {
				if m.Seq == int64(id) {
					r.engaged, r.resumePending = true, false
					r.pending, r.pendingAt = readingBookmark{ID: id, Offset: 12}, time.Time{}
					a.locatePrivateMessage(int64(id), true)
					d.jump.reading = true
					return
				}
			}
			a.latestManagedReading(c)
		})
		return
	}
	a.readingLatestControl(c, func() { a.latestManagedReading(c) })
}

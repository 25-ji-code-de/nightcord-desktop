package desktop

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

// Closing and finishing delivery may race with account changes or shutdown.
// A late backend result must still remove the notification it just created.
type systemNoticeDelivery struct {
	mu       sync.Mutex
	closed   bool
	closeFn  func()
	cancel   context.CancelFunc
	result   chan error
	target   systemNoticeTarget
	started  time.Time
	finished bool
}

func (d *systemNoticeDelivery) stop() {
	d.cancel()
	d.mu.Lock()
	d.closed = true
	closeFn := d.closeFn
	d.closeFn = nil
	d.mu.Unlock()
	if closeFn != nil {
		closeFn()
	}
}

func (d *systemNoticeDelivery) delivered(closeFn func(), err error) {
	d.mu.Lock()
	closed := d.closed
	if !closed {
		d.closeFn = closeFn
	}
	d.mu.Unlock()
	if closed && closeFn != nil {
		closeFn()
	}
	d.result <- err
}

func (a *desktop) startSystemNotice(target systemNoticeTarget, now time.Time) *systemNoticeDelivery {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	d := &systemNoticeDelivery{target: target, cancel: cancel, result: make(chan error, 1), started: now}
	a.systemNotices.sequence++
	// Replacements close the previous handle. Delivery IDs stay unique so a
	// canceled permission prompt cannot later remove a newer notification.
	value := systemNotice{ID: fmt.Sprintf("nightcord:%s:%d", target.key(), a.systemNotices.sequence), Title: "Nightcord", Body: "您有新的私信，请打开 Nightcord 查看。"}
	if target.source == "chat" || target.source == "room-chat" {
		value.Body = "聊天室有新消息，请打开 Nightcord 查看。"
	}
	if target.source == "test" {
		value.Body = "桌面通知已就绪。应用运行并保持连接时，可接收新消息通知。"
	}
	backend, generation := a.systemNotices.backend, a.systemNotices.generation
	go func() {
		defer cancel()
		closeFn, err := backend(ctx, value, func() {
			d.mu.Lock()
			closed := d.closed
			d.mu.Unlock()
			if closed {
				return
			}
			// Restore a minimized native window so its view can drain the callback.
			a.focusWindow()
			a.post(func() {
				if generation == a.systemNotices.generation {
					a.openSystemNotice(target)
				}
			})
		})
		d.delivered(closeFn, err)
	}()
	return d
}

func (a *desktop) pollSystemNotices(c *ui.Context) {
	a.pollSystemNoticesAt(time.Now())
	s := &a.systemNotices
	if paused := time.Until(time.UnixMilli(s.preferences.PausedUntil)); paused > 0 {
		c.After(paused)
	}
	if s.enabling != nil {
		c.After(50 * time.Millisecond)
	}
	for _, p := range s.pending {
		c.After(max(time.Millisecond, time.Until(p.due)))
	}
	for _, d := range s.deliveries {
		if !d.finished {
			c.After(50 * time.Millisecond)
		} else {
			c.After(max(time.Millisecond, time.Until(d.started.Add(systemNoticeLifetime(d.target)))))
		}
	}
}

func systemNoticeLifetime(target systemNoticeTarget) time.Duration {
	if target.source == "test" {
		return 5 * time.Second
	}
	return 10 * time.Minute
}

func (a *desktop) pollSystemNoticesAt(now time.Time) {
	a.syncSystemNoticeOwner()
	s := &a.systemNotices
	for key, at := range s.lastRoom {
		if !now.Before(at.Add(time.Minute)) {
			delete(s.lastRoom, key)
		}
	}

	a.pollNoticePermission(now)
	a.reapSystemNotices(now)
	a.sendDueSystemNotices(now)
}

func (a *desktop) reapSystemNotices(now time.Time) {
	s := &a.systemNotices
	for key, d := range s.deliveries {
		if !a.systemNoticesEnabled(now) || !a.systemNoticeRelevant(d.target, now) || now.Sub(d.started) >= systemNoticeLifetime(d.target) {
			d.stop()
			delete(s.deliveries, key)
			continue
		}
		if !d.finished {
			select {
			case err := <-d.result:
				d.finished = true
				if err != nil {
					s.status = systemNoticeError(err)
					d.stop()
					delete(s.deliveries, key)
				}
			default:
			}
		}
	}
}

func (a *desktop) sendDueSystemNotices(now time.Time) {
	s := &a.systemNotices
	for key, p := range s.pending {
		if !a.systemNoticesEnabled(now) || !a.systemNoticeRelevant(p.target, now) {
			delete(s.pending, key)
			continue
		}
		if now.Before(p.due) {
			continue
		}
		delete(s.pending, key)
		if old := s.deliveries[key]; old != nil {
			old.stop()
			delete(s.deliveries, key)
		}
		if s.deliveries == nil {
			s.deliveries = map[string]*systemNoticeDelivery{}
		}
		if len(s.deliveries) >= 64 {
			continue
		}
		s.deliveries[key] = a.startSystemNotice(p.target, now)
		if p.target.source != "dm" {
			if s.lastRoom == nil {
				s.lastRoom = map[string]time.Time{}
			}
			s.lastRoom[key] = now
		}
	}
}

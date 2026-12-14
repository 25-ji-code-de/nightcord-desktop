package desktop

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// This is an in-process native delivery channel, not a browser PushManager
// subscription. No notification endpoint, private body or sender is uploaded.
type systemNotificationPreferences struct {
	Owner       string                       `json:"owner,omitempty"`
	Enabled     bool                         `json:"enabled,omitempty"`
	PausedUntil int64                        `json:"paused_until,omitempty"`
	Rooms       map[string]systemRoomNotices `json:"rooms,omitempty"`
}

type systemRoomNotices struct {
	Message  bool `json:"message,omitempty"`
	Reply    bool `json:"reply,omitempty"`
	Mention  bool `json:"mention,omitempty"`
	Everyone bool `json:"everyone,omitempty"`
}

var notificationRoomID = regexp.MustCompile(`^(?:[a-z0-9-]{1,32}|[a-f0-9]{64}|r_[a-f0-9]{32})$`)

func normalizeSystemNoticePreferences(p systemNotificationPreferences) systemNotificationPreferences {
	if !validScopeKey(p.Owner) || !p.Enabled {
		return systemNotificationPreferences{}
	}
	p.PausedUntil = max(0, min(p.PausedUntil, int64(9007199254740991)))
	p.Rooms = maps.Clone(p.Rooms)
	for id := range p.Rooms {
		if !notificationRoomID.MatchString(id) {
			delete(p.Rooms, id)
		}
	}
	return p
}

func (p systemRoomNotices) matches(reasons []string) bool {
	for _, kind := range reasons {
		if kind == "message" && p.Message || kind == "reply" && p.Reply || kind == "mention" && p.Mention || kind == "everyone" && p.Everyone {
			return true
		}
	}
	return false
}

type systemNoticeTarget struct{ owner, source, id, reason string }

func (t systemNoticeTarget) key() string { return scopeKey(t.owner, t.source, t.id) }

type systemNotice struct{ ID, Title, Body string }

type systemNoticeBackend func(context.Context, systemNotice, func()) (func(), error)

type pendingSystemNotice struct {
	target systemNoticeTarget
	due    time.Time
}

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

type systemNotifications struct {
	preferences       systemNotificationPreferences
	backend           systemNoticeBackend
	owner             string
	generation        uint64
	sequence          uint64
	pending           map[string]pendingSystemNotice
	deliveries        map[string]*systemNoticeDelivery
	lastRoom          map[string]time.Time
	enabling          *systemNoticeDelivery
	enablePreferences systemNotificationPreferences
	status            string
	closing           bool
}

func (a *desktop) systemNoticeOwner() string {
	if a.pass == nil || !a.pass.profile.Authenticated || !strings.HasPrefix(a.pass.profile.ID, "sekai:") {
		return ""
	}
	return scopeKey(a.pass.server, "system-notifications", a.pass.profile.ID)
}

func (a *desktop) systemNoticesEnabled(now time.Time) bool {
	s := &a.systemNotices
	return s.backend != nil && s.preferences.Enabled && s.preferences.Owner == a.systemNoticeOwner() && s.preferences.Owner != "" && s.preferences.PausedUntil <= now.UnixMilli()
}

func (a *desktop) syncSystemNoticeOwner() {
	s := &a.systemNotices
	owner := a.systemNoticeOwner()
	if s.owner == owner {
		return
	}
	a.resetSystemNoticeDelivery()
	s.owner = owner
	if owner != "" && s.preferences.Owner != "" && s.preferences.Owner != owner {
		s.preferences = systemNotificationPreferences{}
		a.persist()
	}
}

func (a *desktop) resetSystemNoticeDelivery() {
	s := &a.systemNotices
	s.generation++
	for _, d := range s.deliveries {
		d.stop()
	}
	if s.enabling != nil {
		s.enabling.stop()
		s.enabling = nil
	}
	s.pending = nil
	s.deliveries = nil
	s.lastRoom = nil
}

func (a *desktop) logoutSystemNotices() {
	a.resetSystemNoticeDelivery()
	s := &a.systemNotices
	if !s.closing && a.pass != nil && s.preferences.Owner == a.systemNoticeOwner() {
		s.preferences = systemNotificationPreferences{}
		a.persist()
	}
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

func (a *desktop) enableSystemNotices(preferences systemNotificationPreferences) {
	a.syncSystemNoticeOwner()
	s := &a.systemNotices
	owner := a.systemNoticeOwner()
	if s.backend == nil || owner == "" || s.enabling != nil {
		return
	}
	if a.storagePath == "" {
		s.status = "通知设置无法保存，尚未启用。"
		return
	}
	preferences.Owner, preferences.Enabled = owner, true
	s.enablePreferences = preferences
	s.status = "正在检查系统通知权限…"
	s.enabling = a.startSystemNotice(systemNoticeTarget{owner: owner, source: "test"}, time.Now())
}

func (a *desktop) disableSystemNotices() {
	a.resetSystemNoticeDelivery()
	a.systemNotices.preferences = systemNotificationPreferences{}
	a.systemNotices.status = "已关闭此账号在这台设备上的桌面通知。"
	a.persist()
	if a.storageError != "" {
		a.systemNotices.status = "本次运行的桌面通知已关闭，但设置无法保存，下次启动请再次检查。"
	}
}

func (a *desktop) pauseSystemNotices(now time.Time) {
	s := &a.systemNotices
	if s.preferences.Owner != a.systemNoticeOwner() || !s.preferences.Enabled {
		return
	}
	a.resetSystemNoticeDelivery()
	if s.preferences.PausedUntil > now.UnixMilli() {
		s.preferences.PausedUntil = 0
		s.status = "桌面通知已恢复。"
	} else {
		s.preferences.PausedUntil = now.Add(time.Hour).UnixMilli()
		s.status = "桌面通知已暂停一小时。"
	}
	a.persist()
}

func systemNoticeError(err error) string {
	if errors.Is(err, mygo.ErrNotificationsDenied) {
		return "未获得系统通知权限，请在系统通知设置中允许 Nightcord 后重试。"
	}
	return "无法显示桌面通知，请检查系统通知设置后重试。"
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
	if d := s.enabling; d != nil {
		select {
		case err := <-d.result:
			s.enabling = nil
			if err != nil {
				d.stop()
				s.status = systemNoticeError(err)
			} else {
				previous := s.preferences
				s.preferences = s.enablePreferences
				a.persist()
				if a.storageError != "" {
					d.stop()
					s.preferences = previous
					s.status = "通知设置无法保存，尚未启用。"
				} else {
					s.status = "已启用私信桌面通知。聊天室通知可在“消息提醒”中分别开启。"
					d.finished = true
					d.started = now
					if s.deliveries == nil {
						s.deliveries = map[string]*systemNoticeDelivery{}
					}
					s.deliveries[d.target.key()] = d
				}
			}
		default:
		}
	}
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

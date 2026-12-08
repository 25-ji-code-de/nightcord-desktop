package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

type noticeDetails struct {
	Profile   serverUser
	Timestamp int64
}

func persistentNotice(n *alertNotice) bool {
	return n != nil && (n.Kind == "mention" || n.Kind == "everyone")
}
func (a *desktop) showMainNotice(scope, source string, id int, name, body, kind string, now time.Time, details ...noticeDetails) {
	if kind == "" {
		return
	}
	previous := a.alerts.notice
	if previous != nil && previous.Scope != scope {
		previous = nil
		a.alerts.notice = nil
	}
	if kind != "reply" && kind != "mention" && kind != "everyone" && persistentNotice(previous) {
		return
	}
	if (kind == "online" || kind == "offline") && previous != nil && previous.ID > 0 {
		return
	}
	n := &alertNotice{Scope: scope, Source: source, ID: id, Name: name, Kind: kind, At: now, Count: 1, Remaining: 6500 * time.Millisecond, Profile: serverUser{Name: name}}
	n.Context = a.publicRoomName()
	if source == "room-chat" {
		n.Context = a.managedChat.room.Name
	}
	if source == "dm" {
		n.Context = "私信"
	}
	if source == "chat" {
		for _, m := range a.messages {
			if m.id == id {
				n.Profile = m.author.profile
				if id > 100000000000 {
					n.At = time.UnixMilli(int64(id))
				}
				break
			}
		}
	}
	if source == "room-chat" {
		for _, m := range a.managedChat.messages {
			if m.Seq == int64(id) {
				n.Profile = m.Sender.serverUser()
				if m.Timestamp > 0 {
					n.At = time.UnixMilli(m.Timestamp)
				}
				break
			}
		}
	}
	if len(details) > 0 {
		n.Profile = details[0].Profile
		if details[0].Timestamp > 0 {
			n.At = time.UnixMilli(details[0].Timestamp)
		}
	}
	specific := kind == "mention" || kind == "everyone" || kind == "reply"
	n.Body = noticePreview(body, specific)
	if (kind == "mention" || kind == "everyone") && n.Body == "" {
		n.Body = "发来了一条消息"
	}
	n.Title = name
	switch kind {
	case "mention":
		n.Title = name + " 提到了你"
		n.Remaining = 0
	case "everyone":
		n.Title = name + " 提及了所有人"
		n.Remaining = 0
	case "reply":
		n.Title = name + " 回复了你"
		n.Remaining = 8 * time.Second
	case "online":
		n.Title = name + " 进入了这个聊天室"
		n.Body = "关注成员的新动态"
	case "offline":
		n.Title = name + " 离开了这个聊天室"
		n.Body = "关注成员的新动态"
	}
	if kind == "reply" {
		if old := a.alerts.reply; old != nil && old.Scope == scope {
			n.returnTo, n.mounted = old.returnTo, old.mounted
		}
		a.alerts.reply = n
		if !persistentNotice(previous) {
			a.alerts.notice = nil
		}
		return
	}
	if previous != nil {
		n.returnTo, n.mounted = previous.returnTo, previous.mounted
		if id > 0 && previous.ID > 0 && !specific {
			n.Count = previous.Count + 1
		}
	}
	a.alerts.notice = n
}
func (a *desktop) dismissMainNotice(c *ui.Context, n *alertNotice, open bool) {
	if n == nil || a.alerts.notice != n && a.alerts.reply != n {
		return
	}
	valid := n.Scope == a.currentAlertScope()
	if a.alerts.notice == n {
		a.alerts.notice = nil
	}
	if a.alerts.reply == n {
		a.alerts.reply = nil
	}
	if !valid {
		return
	}
	if open && n.ID > 0 {
		switch n.Source {
		case "chat":
			a.readMessages[n.ID] = true
			a.jumpTo(n.ID)
			a.toolJumpFocusID = n.ID
			a.persist()
		case "room-chat":
			a.panel = "room-chat"
			a.managedInboxReads()[n.ID] = true
			a.persist()
			a.locatePrivateMessage(int64(n.ID), true)
		case "dm":
			a.panel = "dm"
			a.locatePrivateMessage(int64(n.ID), false)
		}
		return
	}
	if n.focused {
		if n.returnTo.Bounds(c).W > 0 {
			n.returnTo.Focus(c)
		} else {
			a.noticeComposerFocus(c)
		}
	}
}
func (a *desktop) noticeComposerFocus(c *ui.Context) {
	if a.panel == "room-chat" {
		a.managedChat.composer.Focus(c)
	} else if a.panel == "dm" {
		a.dm.composer.Focus(c)
	} else {
		a.composer.Focus(c)
	}
}
func (a *desktop) noticeLifetime(c *ui.Context, n *alertNotice, card ui.Element, hidden bool) {
	now := c.Now()
	if hidden || a.windowAway || a.background.hidden {
		n.swipeID = 0
	}
	if !n.mounted {
		n.mounted = true
		for _, h := range []ui.Handle{a.composer, a.managedChat.composer, a.dm.composer, a.searchInput} {
			if h.Focused(c) {
				n.returnTo = h
				break
			}
		}
	}
	hovered := false
	n.focused = false
	if !hidden {
		hovered, n.focused = card.Hovered(), card.FocusWithin()
	}
	if n.Remaining > 0 {
		if !n.tick.IsZero() && !hovered && !n.focused {
			n.Remaining -= max(time.Duration(0), now.Sub(n.tick))
			if n.Remaining <= 0 {
				a.dismissMainNotice(c, n, false)
			}
		}
		if !hovered && !n.focused && n.Remaining > 0 {
			interval := 100 * time.Millisecond
			if n.Kind == "reply" && !hidden && !c.Preferences().ReduceMotion {
				interval = 16 * time.Millisecond
			}
			c.After(interval)
		}
	}
	n.tick = now
}
func noticeKind(kind string) string {
	return map[string]string{"message": "新消息", "mention": "提及", "everyone": "全体提及", "reply": "回复", "online": "上线动态", "offline": "下线动态"}[kind]
}
func (n *alertNotice) footer() string {
	clock := n.At.Format("15:04")
	if n.Count > 1 {
		return fmt.Sprintf("%s · %d 条新提醒", clock, n.Count)
	}
	if n.ID > 0 {
		return clock + " · 查看消息"
	}
	return clock
}

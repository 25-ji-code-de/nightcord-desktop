package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) managedMemberName(id string) string {
	if a.rooms.current != nil && a.rooms.current.ID == a.managedChat.room.ID {
		for _, m := range a.rooms.members {
			if m.ID == id {
				return m.DisplayName
			}
		}
	}
	for i := len(a.managedChat.messages) - 1; i >= 0; i-- {
		m := a.managedChat.messages[i]
		if m.SenderID == id {
			return m.Sender.DisplayName
		}
	}
	return id
}
func (a *desktop) observeManagedPresence(ids []string, silent bool) {
	d := &a.managedChat
	defer func() { d.online = append([]string(nil), ids...) }()
	if silent || d.auth == nil {
		d.presenceChanges = nil
		return
	}
	if d.presenceChanges == nil {
		d.presenceChanges = map[string]presenceChange{}
	}
	old, next := map[string]bool{}, map[string]bool{}
	for _, id := range d.online {
		old[id] = true
	}
	for _, id := range ids {
		next[id] = true
	}
	queue := func(id string, online bool) {
		if id == d.auth.profile.ID {
			return
		}
		if prior, ok := d.presenceChanges[id]; ok && prior.Online != online {
			delete(d.presenceChanges, id)
			return
		}
		delay := 15 * time.Second
		if online {
			delay = 2 * time.Second
		}
		d.presenceChanges[id] = presenceChange{Name: a.managedMemberName(id), Online: online, Due: time.Now().Add(delay)}
	}
	for id := range next {
		if !old[id] {
			queue(id, true)
		}
	}
	for id := range old {
		if !next[id] {
			queue(id, false)
		}
	}
}
func (a *desktop) pollManagedPresence(c *ui.Context) {
	d := &a.managedChat
	if d.auth == nil || d.auth != a.pass || !d.ready {
		return
	}
	scope := a.alertScopeFor("room-chat", d.room.ID)
	for id, change := range d.presenceChanges {
		if time.Now().Before(change.Due) {
			c.After(100 * time.Millisecond)
			continue
		}
		delete(d.presenceChanges, id)
		name := a.managedMemberName(id)
		kind, label := "offline", "下线"
		if change.Online {
			kind, label = "online", "上线"
		}
		d.presenceRecent = append([]string{fmt.Sprintf("%s · %s · %s", time.Now().Format("15:04"), name, label)}, d.presenceRecent...)
		if len(d.presenceRecent) > 40 {
			d.presenceRecent = d.presenceRecent[:40]
		}
		p := a.alertsFor(scope)
		follow := p.Followed[id]
		if p.Presence == "all" || p.Presence == "followed" && (change.Online && follow.Online || !change.Online && follow.Offline) {
			a.deliverAlert(scope, "room-chat", 0, name, "", []string{kind})
		}
	}
}

func (a *desktop) managedMemberStatus(m managedMember) string {
	if m.Status == "banned" {
		return "已禁止加入"
	}
	role := "成员"
	if a.rooms.current != nil && m.ID == a.rooms.current.OwnerID {
		role = "房主"
	}
	if a.rooms.current != nil && a.managedChat.room.ID == a.rooms.current.ID && a.managedChat.ready {
		for _, id := range a.managedChat.online {
			if id == m.ID {
				return role + " · 在线"
			}
		}
		return role + " · 离线"
	}
	return role
}

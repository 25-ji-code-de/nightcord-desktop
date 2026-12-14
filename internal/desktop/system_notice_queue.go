package desktop

import (
	"time"
)

func (a *desktop) queueSystemNotice(target systemNoticeTarget, now time.Time) {
	a.syncSystemNoticeOwner()
	if !a.systemNoticesEnabled(now) || target.owner != a.systemNoticeOwner() || !a.systemNoticeRelevant(target, now) {
		return
	}
	s := &a.systemNotices
	if s.pending == nil {
		s.pending = map[string]pendingSystemNotice{}
	}
	key := target.key()
	if pending, exists := s.pending[key]; exists {
		pending.target = target
		s.pending[key] = pending
		return
	}
	if len(s.pending) >= 64 {
		return
	}
	due := now.Add(2 * time.Second)
	if target.source != "dm" {
		due = now.Add(15 * time.Second)
		if next := s.lastRoom[key].Add(time.Minute); next.After(due) {
			due = next
		}
	}
	s.pending[key] = pendingSystemNotice{target: target, due: due}
}

func (a *desktop) queueDMSystemNotice(cv dmConversation) {
	if a.dm.auth != a.pass || !a.dm.ready || cv.Hidden || cv.Unread <= 0 {
		return
	}
	a.queueSystemNotice(systemNoticeTarget{owner: a.systemNoticeOwner(), source: "dm", id: cv.ID}, time.Now())
}

func (a *desktop) queueRoomSystemNotice(source string, reasons []string) {
	if source != "chat" && source != "room-chat" {
		return
	}
	room := a.roomName
	if source == "room-chat" {
		room = a.managedChat.room.ID
	}
	p := a.systemNotices.preferences.Rooms[room]
	for _, reason := range reasons {
		// Ordinary-message preferences do not override disabled targeted alerts.
		if reason == "message" && len(reasons) > 1 {
			continue
		}
		if p.matches([]string{reason}) {
			a.queueSystemNotice(systemNoticeTarget{owner: a.systemNoticeOwner(), source: source, id: room, reason: reason}, time.Now())
			return
		}
	}
}

func (a *desktop) systemNoticeRelevant(target systemNoticeTarget, now time.Time) bool {
	if target.owner == "" || target.owner != a.systemNoticeOwner() {
		return false
	}
	if target.source == "test" {
		return true
	}
	if target.source == "dm" {
		if a.dm.auth != a.pass || a.dm.mode == "off" || a.dm.selected == target.id && a.viewingMessages("dm") {
			return false
		}
		for _, cv := range a.dm.conversations {
			if cv.ID == target.id {
				return !cv.Hidden && !cv.RefuseIncoming && cv.Unread > 0 && cv.State != "rejected" && cv.State != "blocked"
			}
		}
		return false
	}
	if target.source == "chat" {
		if a.managedChat.auth != nil || a.roomName != target.id || !a.connected {
			return false
		}
	} else if target.source == "room-chat" {
		if a.managedChat.auth != a.pass || a.managedChat.room.ID != target.id || !a.managedChat.ready || a.managedChat.blocked || a.managedChat.visibilityRequired {
			return false
		}
	} else {
		return false
	}
	if !a.systemNotices.preferences.Rooms[target.id].matches([]string{target.reason}) {
		return false
	}
	return !a.viewingMessages(target.source) && a.alertsFor(a.alertScopeFor(target.source, target.id)).PausedUntil <= now.UnixMilli()
}

func (a *desktop) openSystemNotice(target systemNoticeTarget) {
	if target.owner == "" || target.owner != a.systemNoticeOwner() || !a.systemNotices.preferences.Enabled {
		return
	}
	if d := a.systemNotices.deliveries[target.key()]; d != nil {
		d.stop()
		delete(a.systemNotices.deliveries, target.key())
	}
	if target.source == "dm" {
		if !a.dmAvailable() || a.dm.auth != a.pass {
			return
		}
		found := false
		for _, cv := range a.dm.conversations {
			if cv.ID == target.id && !cv.Hidden {
				found = true
				break
			}
		}
		if !found {
			return
		}
		if a.guardRoomNavigation(func() { a.openSystemNotice(target) }) {
			return
		}
		a.settingsOpen, a.profileOpen, a.imageOpen, a.voiceOpen = false, false, false, false
		a.openDM()
		a.selectDM(target.id)
	} else if (target.source == "room-chat" || target.source == "chat") && notificationRoomID.MatchString(target.id) {
		if a.guardRoomNavigation(func() { a.openSystemNotice(target) }) {
			return
		}
		a.settingsOpen, a.profileOpen, a.drawerOpen = false, false, false
		if target.source == "room-chat" {
			if a.managedChat.auth == a.pass && a.managedChat.room.ID == target.id {
				a.goCurrentChat(true)
			} else if managedRoomID.MatchString(target.id) {
				a.enterRoomDestination(target.id, "")
			}
		} else {
			a.captureReading()
			a.persist()
			a.returnToOfficialRoom()
			if a.roomName != target.id {
				a.roomName = target.id
				a.activateIdentity(a.pass.profile.ID)
				if a.live {
					a.connect()
				}
			}
			a.goChat(true)
		}
	}

}

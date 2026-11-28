package desktop

import (
	"errors"
	"time"
)

func managedTerminal(err error) bool {
	if errors.Is(err, errLoginExpired) {
		return true
	}
	var server *roomsError
	if errors.As(err, &server) {
		switch server.Code {
		case "login_required", "not_found", "rooms_disabled":
			return true
		}
	}
	return false
}
func (a *desktop) failManaged(err error) {
	a.flushManagedReading()
	a.clearManagedMessageMedia()
	a.clearManagedMentions()
	a.managedChat.jump = privateHistoryJump{}
	d := &a.managedChat
	a.clearAlertScope(a.alertScopeFor("room-chat", d.room.ID))
	if d.conn != nil {
		d.conn.cancel()
		d.conn = nil
	}
	if d.loaded && len(d.messages) > 0 {
		d.retained = append([]managedMessage(nil), d.messages...)
	}
	d.messages = nil
	d.reading.visible, d.reading.mounted = false, false
	d.reading.rows = nil
	d.ready = false
	d.members = nil
	d.visibility = visibilityState{}
	d.visibilityRequired = false
	d.visibilityRequest = ""
	d.online = nil
	d.presenceChanges = nil
	d.presenceRecent = nil
	d.pending = ""
	d.historyRequest = ""
	d.syncNeeded = false
	d.status = "连接中断，正在自动重连…"
	d.problem = err.Error()
	if a.privatePicker.source == "room-chat" {
		a.closePrivatePicker()
	}
	if managedTerminal(err) {
		d.blocked = true
		d.retained = nil
		d.loaded = false
		d.syncedSeq = 0
		d.latestSeq = 0
		d.drafts = nil
		d.retryAt = time.Time{}
		d.expiresAt = 0
		d.status = "已停止连接，请核对登录与房间访问权限"
		var server *roomsError
		if errors.Is(err, errLoginExpired) || errors.As(err, &server) && server.Code == "login_required" {
			a.receive(serverEvent{Type: "auth-error", Error: errLoginExpired.Error()})
		}
		return
	}
	d.retryAt = time.Now().Add(dmRetryDelay(d.retryAttempt))
	d.retryAttempt++
}

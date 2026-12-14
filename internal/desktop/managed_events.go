package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) pollManagedChat(c *ui.Context) {
	d := &a.managedChat
	if d.auth == nil {
		return
	}
	if d.auth != a.pass {
		a.closeManagedChat()
		return
	}
	if d.expiresAt > 0 && time.Now().UnixMilli() >= d.expiresAt {
		a.failManaged(errLoginExpired)
		return
	}
	if d.conn == nil {
		if !d.retryAt.IsZero() {
			if !time.Now().Before(d.retryAt) {
				a.reconnectManagedChat()
			}
			schedulePoll(c, 100*time.Millisecond)
		}
		return
	}
	a.pollManagedMentions(c)
	if d.conn == nil {
		return
	}
	if !a.drainManagedEvents(c) {
		return
	}
	a.checkManagedRequests()
	schedulePoll(c, 50*time.Millisecond)
}

func (a *desktop) drainManagedEvents(c *ui.Context) bool {
	d := &a.managedChat
	for range 64 {
		select {
		case e := <-d.conn.events:
			if e.err != nil {
				a.failManaged(e.err)
				schedulePoll(c, 100*time.Millisecond)
				return false
			}

			if e.renewing {
				d.ready = false
				d.status = "正在续期身份…"
				continue
			}
			if !a.applyManagedEvent(e) {
				return false
			}
		default:
			return true
		}
	}
	return true
}

func (a *desktop) applyManagedEvent(e managedEvent) bool {
	d := &a.managedChat
	f := e.frame
	switch f.Type {
	case "ready", "room:visibility-required":
		a.acceptManagedReady(e)
	case "history":
		a.acceptManagedHistory(f)
	case "error":
		return a.acceptManagedError(f)
	case "room:visibility":
		if d.auth != nil && f.UserID == d.auth.profile.ID && validVisibility(f.Visibility) {
			d.visibility.value = f.Visibility
			d.visibility.pending = ""
			d.visibilityRequest = ""
		}
	case "presence":
		if f.Members != nil {
			d.members = f.Members
		}
		d.mentions.loadedAt = time.Time{}
		a.observeManagedPresence(f.Online, !d.ready || f.Silent)
	case "changed":
		d.mentions.loadedAt = time.Time{}
		if f.Room != nil {
			d.room = a.acceptRoomMetadata(*f.Room)
		}
	case "message", "ack":
		if f.Type == "message" && d.ready {
			a.managedMessageAlert(*f.Message)
		}
		a.mergeManaged([]managedMessage{*f.Message})
		d.latestSeq = max(d.latestSeq, f.Message.Seq)
		if d.loaded && d.syncedSeq < d.latestSeq {
			d.syncNeeded = true
		}
	}
	return true
}

func (a *desktop) acceptManagedReady(e managedEvent) {
	d, f := &a.managedChat, e.frame
	if f.User.ID == d.auth.profile.ID {
		a.accountProfile = f.User.serverUser()
	}
	d.visibilityRequired = f.Type == "room:visibility-required"
	d.ready = !d.visibilityRequired
	d.visibility.value = f.Visibility
	d.visibility.problem = ""
	d.members = f.Members
	d.status = "用户房已连接"
	d.mode = e.mode
	d.room = a.acceptRoomMetadata(*f.Room)
	a.observeManagedPresence(f.Online, e.initial)
	d.retryAttempt = 0
	d.expiresAt = f.AuthExpiresAt
	if d.visibilityRequired {
		a.clearManagedMessageMedia()
		d.messages = nil
		d.retained = nil
		d.loaded = false
		d.syncedSeq = 0
		d.latestSeq = 0
		d.members = nil
		d.online = nil
		d.pending = ""
		d.historyRequest = ""
		d.syncNeeded = false
		d.visibilityChoice = ""
		d.status = "请确认房间显示规则"
		return
	}
	d.latestSeq = max(d.latestSeq, f.LatestSeq)
	if e.initial || !d.loaded {
		if !d.loaded {
			d.syncedSeq = 0
			if len(f.Messages) > 0 {
				d.syncedSeq = f.Messages[0].Seq - 1
			}
			d.loaded = true
			d.more = f.More
		} else {
			d.messages = d.retained
			d.retained = nil
		}
		a.mergeManaged(f.Messages)
	}
	d.syncNeeded = d.latestSeq > d.syncedSeq
	if !a.devFeatures && f.Cursor != "" {
		a.loadManagedMentions()
	}
}

func (a *desktop) acceptManagedHistory(f managedFrame) {
	d := &a.managedChat
	if f.RequestID != d.historyRequest {
		return
	}
	d.historyRequest = ""
	if d.historyAfter && d.ready {
		a.managedBatchAlerts(f.Messages)
	}
	a.mergeManaged(f.Messages)
	if !d.historyAfter {
		d.more = f.More
		if d.jump.request == f.RequestID {
			d.jump.pageDone(a.managedMessages(), "")
		}
	} else {
		d.latestSeq = max(d.latestSeq, f.LatestSeq)
		d.syncNeeded = f.More || d.syncedSeq < d.latestSeq
		d.syncAt = time.Now().Add(120 * time.Millisecond)
		if d.syncNeeded && d.syncedSeq <= d.historyCursor {
			d.syncNeeded = false
			d.problem = "历史序号未前进，请重新连接核对"
		}
	}
}

func (a *desktop) acceptManagedError(f managedFrame) bool {
	d := &a.managedChat
	err := &roomsError{Code: f.Code}
	if f.RequestID == d.visibilityRequest {
		d.visibility.pending = ""
		d.visibilityRequest = ""
		d.visibility.problem = err.Error()
	}
	if managedTerminal(err) {
		a.failManaged(err)
		return false
	}
	d.problem = err.Error()
	if f.Code == "message_repeated" {
		delay := f.RetryAfter
		if delay <= 0 {
			delay = 60
		}
		d.problem = fmt.Sprintf("相似内容发送过于频繁，请在 %d 秒后再试。", delay)
	}
	if f.Code == "rooms_read_only" {
		d.mode = "read-only"
	}
	if f.Code == "room_archived" {
		d.room.Status = "archived"
	}
	if f.RequestID == d.pending {
		d.pending = ""
	}
	if f.RequestID == d.historyRequest {
		d.historyRequest = ""
		if d.jump.request == f.RequestID {
			d.jump.pageDone(a.managedMessages(), d.problem)
		}
		if d.historyAfter {
			d.syncNeeded = true
			d.syncAt = time.Now().Add(2 * time.Second)
		}
	}
	return true
}

func (a *desktop) checkManagedRequests() {
	d := &a.managedChat
	if d.visibilityRequest != "" && time.Since(d.visibilitySentAt) > 12*time.Second {
		d.visibilityRequest = ""
		d.visibility.pending = ""
		d.visibility.problem = "保存超时，请重新连接核对显示状态"
	}
	if d.pending != "" && time.Since(d.sentAt) > 15*time.Second {
		d.pending = ""
		d.problem = "请求未确认。消息草稿及编号保留；请先核对历史，再重试"
	}
	if d.historyRequest != "" && time.Since(d.historyAt) > 15*time.Second {
		if d.jump.request == d.historyRequest {
			d.jump.pageDone(a.managedMessages(), "历史读取超时，请重试")
		}
		d.historyRequest = ""
		d.problem = "历史读取超时，请重试"
		if d.historyAfter {
			d.syncNeeded = true
			d.syncAt = time.Now().Add(2 * time.Second)
		}
	}
	if d.ready && d.syncNeeded && d.historyRequest == "" && !time.Now().Before(d.syncAt) {
		d.syncNeeded = false
		a.managedHistory(true)
	}
}

package desktop

import (
	"fmt"
	"slices"
)

func (a *desktop) managedMessageAlert(m managedMessage) {
	a.managedMessageAlertWithHistory(m, a.managedChat.messages)
}

func (a *desktop) managedMessageAlertWithHistory(m managedMessage, history []managedMessage) {
	d := &a.managedChat
	if m.Repeated || d.auth == nil || m.Seq <= 0 || m.SenderID == "" || m.SenderID == d.auth.profile.ID {
		return
	}
	// The deployed view classifies only arrivals newer than its rendered tail.
	// Gap repair and older pages must never replay an attention backlog.
	if len(d.messages) > 0 && m.Seq <= d.messages[len(d.messages)-1].Seq {
		return
	}
	local := &desktop{members: []member{a.accountMember()}}
	local.managedChat.messages = history
	local.managedChat.auth = d.auth
	local.managedChat.room = d.room
	found := false
	for _, old := range history {
		if old.Seq == m.Seq {
			found = true
		}
	}
	if !found {
		local.managedChat.messages = append(slices.Clone(history), m)
	}
	for _, old := range history {
		local.messages = append(local.messages, message{id: int(old.Seq), author: member{id: old.SenderID}, body: old.Text})
	}
	body := m.Text
	if m.ReplyTo > 0 {
		body = fmt.Sprintf("[re:%d] %s", m.ReplyTo, body)
	}
	reasons := local.messageAlertReasons(message{id: int(m.Seq), author: member{id: m.SenderID}, body: body})
	a.noteManagedReadingArrival(m, reasons)
	a.deliverAlert(a.alertScopeFor("room-chat", d.room.ID), "room-chat", int(m.Seq), m.Sender.DisplayName, m.Text, reasons, noticeDetails{m.Sender.serverUser(), m.Timestamp})
}

func (a *desktop) managedBatchAlerts(messages []managedMessage) {
	messages = slices.Clone(messages)
	slices.SortFunc(messages, func(a, b managedMessage) int {
		if a.Seq < b.Seq {
			return -1
		}
		if a.Seq > b.Seq {
			return 1
		}
		return 0
	})
	seen := make(map[int64]bool, len(messages))
	history := append(slices.Clone(a.managedChat.messages), messages...)
	for _, m := range messages {
		if !seen[m.Seq] {
			a.managedMessageAlertWithHistory(m, history)
			seen[m.Seq] = true
		}
	}
}

func (a *desktop) directMessageAlerts(messages []dmMessage) {
	d := &a.dm
	cv := a.dmSelected()
	if d.auth == nil || cv == nil {
		return
	}
	last := int64(0)
	if len(d.messages) > 0 {
		last = d.messages[len(d.messages)-1].Seq
	}
	for _, m := range messages {
		if m.Seq <= last || m.SenderID == d.auth.profile.ID {
			continue
		}
		reasons := []string{"message"}
		for _, old := range d.messages {
			if m.ReplyTo == old.Seq && old.SenderID == d.auth.profile.ID {
				reasons = []string{"reply", "message"}
				break
			}
		}
		a.deliverAlert(a.alertScopeFor("dm", d.selected), "dm", int(m.Seq), cv.Peer.DisplayName, m.Text, reasons, noticeDetails{cv.Peer.serverUser(), m.Timestamp})
	}
}

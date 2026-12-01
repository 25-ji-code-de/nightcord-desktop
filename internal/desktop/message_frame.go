package desktop

import "slices"

// Transient projections shared by controls during one UI frame. Network events
// are drained before the frame starts. Never retain private messages between
// frames, and discard on synchronous navigation to a different scope.
type messageFrame struct {
	inbox      []message
	inboxReady bool

	reasons map[int]frameReason
	authors map[int]string

	scope                     string
	auth                      *passSession
	dev                       bool
	publicCount, managedCount int
	options                   []member
	optionsReady              bool
	messages                  []message
	messagesReady             bool
}

func (a *desktop) frameMessages() *messageFrame {
	f := a.messageFrame
	if f == nil {
		return nil
	}
	scope := a.currentAlertScope()
	if f.scope != scope || f.auth != a.managedChat.auth || f.dev != a.devFeatures || f.publicCount != len(a.messages) || f.managedCount != len(a.managedChat.messages) {
		*f = messageFrame{scope: scope, auth: a.managedChat.auth, dev: a.devFeatures, publicCount: len(a.messages), managedCount: len(a.managedChat.messages)}
	}
	return f
}

type frameReason struct {
	message message
	reasons []string
}

func sameAlertMessage(a, b message) bool {
	return a.id == b.id && a.body == b.body && a.author.id == b.author.id && a.sender == b.sender && a.system == b.system && a.everyone == b.everyone && slices.Equal(a.mentions, b.mentions)
}
func (a *desktop) replyAuthor(id int) string {
	if frame := a.frameMessages(); frame != nil {
		if frame.authors == nil {
			frame.authors = make(map[int]string)
			for _, m := range a.toolMessages() {
				frame.authors[m.id] = m.author.id
			}
		}
		return frame.authors[id]
	}
	for _, m := range a.toolMessages() {
		if m.id == id {
			return m.author.id
		}
	}
	return ""
}

// Main's inbox keeps the most recent 2,000 distinct mentions/replies before
// applying read/type filters. Read-all must operate on this same window.
func (a *desktop) inboxMessages() []message {
	if a.messageFrame == nil {
		a.messageFrame = &messageFrame{}
		defer func() { a.messageFrame = nil }()
	}
	if !a.devFeatures && !a.foldsPreparedForView {
		scope := "public:" + a.activeScope
		if a.managedChat.auth != nil {
			scope = "managed:" + a.managedChat.room.ID
		}
		a.prepareFolds(scope, a.toolMessages())
		a.foldsPreparedForView = true
		defer func() { a.foldsPreparedForView = false }()
	}
	frame := a.frameMessages()
	if frame.inboxReady {
		return frame.inbox
	}
	messages := a.toolMessages()
	out := make([]message, 0, min(len(messages), 2000))
	seen := make(map[int]bool)
	for i := len(messages) - 1; i >= 0 && len(out) < 2000; i-- {
		m := messages[i]
		if !seen[m.id] && a.isMention(m) {
			seen[m.id] = true
			out = append(out, m)
		}
	}
	slices.Reverse(out)
	frame.inbox, frame.inboxReady = out, true
	return out
}

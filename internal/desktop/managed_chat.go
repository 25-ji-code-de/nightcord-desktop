package desktop

import (
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

type managedChatState struct {
	reading                                        managedReadingState
	readMessages                                   map[int]bool
	readScope                                      string
	visibility                                     visibilityState
	visibilityRequired                             bool
	visibilityChoice, visibilityRequest            string
	visibilitySentAt                               time.Time
	members                                        []managedMember
	mentions                                       managedMentionState
	jump                                           privateHistoryJump
	blocked                                        bool
	composer                                       ui.Handle
	retained                                       []managedMessage
	loaded                                         bool
	syncedSeq, latestSeq, historyCursor, expiresAt int64
	retryAt, syncAt                                time.Time
	retryAttempt                                   int
	syncNeeded                                     bool
	presenceChanges                                map[string]presenceChange
	presenceRecent                                 []string
	auth                                           *passSession
	origin                                         string
	room                                           managedRoom
	conn                                           *managedConnection
	drafts                                         map[string]*dmDraft
	messages                                       []managedMessage
	online                                         []string
	ready, more                                    bool
	mode, problem, status                          string
	pending, historyRequest                        string
	historyAfter                                   bool
	sentAt, historyAt                              time.Time
	list                                           ui.ListState
	epoch                                          int
	focusDraft                                     bool
}

func (a *desktop) closeManagedChat() {
	a.flushManagedReading()
	a.clearManagedMessageMedia()
	if a.managedChat.auth != nil {
		a.formatOpen = false
		a.format = formatEditor{}
	}
	a.leaveManagedTaskScope()
	a.clearManagedMentions()
	a.closePrivateImage("room-chat")
	if a.privatePicker.source == "room-chat" {
		a.privatePicker = privatePickerState{}
	}
	a.clearAlertScope(a.alertScopeFor("room-chat", a.managedChat.room.ID))
	if a.managedChat.conn != nil {
		a.managedChat.conn.cancel()
	}
	epoch := a.managedChat.epoch + 1
	a.managedChat = managedChatState{epoch: epoch}
}

func (a *desktop) managedDraft() *dmDraft {
	d := &a.managedChat
	if d.drafts == nil {
		d.drafts = map[string]*dmDraft{}
	}
	draft := d.drafts[d.room.ID]
	if draft == nil {
		draft = &dmDraft{}
		d.drafts[d.room.ID] = draft
	}
	return draft
}

func (a *desktop) openManagedChat(room managedRoom) {
	if a.pass == nil || !managedRoomID.MatchString(room.ID) {
		return
	}
	a.flushManagedReading()
	a.suspendPublicRoom()
	d := &a.managedChat
	if d.auth != a.pass {
		a.closeManagedChat()
		d.auth = a.pass
		d.origin = accountOrigin
	}
	a.enterManagedTaskScope(room.ID)
	a.panel = "room-chat"
	if d.room.ID != room.ID || d.conn == nil {
		if d.room.ID != room.ID {
			a.clearManagedMessageMedia()
			d.readMessages = nil
			d.messages = nil
			d.retained = nil
			d.loaded = false
			d.syncedSeq = 0
			d.latestSeq = 0
			d.retryAttempt = 0
			d.expiresAt = 0
		}
		d.room = room
		a.ensureManagedReading()
		a.reconnectManagedChat()
	}
}

func (a *desktop) reconnectManagedChat() {
	a.flushManagedReading()
	a.clearManagedMessageMedia()
	a.clearManagedMentions()
	a.managedChat.jump = privateHistoryJump{}
	d := &a.managedChat
	d.reading = managedReadingState{scope: d.reading.scope, chatReadingState: chatReadingState{previous: a.managedBookmarks[d.reading.scope]}}
	if d.auth == nil {
		return
	}
	if d.conn != nil {
		d.conn.cancel()
	}
	d.retryAt = time.Time{}
	d.blocked = false
	if d.loaded && len(d.messages) > 0 {
		d.retained = append([]managedMessage(nil), d.messages...)
	}
	d.conn = connectManaged(d.auth, d.origin, d.room.ID)
	d.ready = false
	d.visibility = visibilityState{}
	d.visibilityRequired = false
	d.visibilityRequest = ""
	d.messages = nil
	d.online = nil
	d.presenceChanges = nil
	d.presenceRecent = nil
	if !d.loaded {
		d.more = false
	}
	d.pending = ""
	d.historyRequest = ""
	d.problem = ""
	d.status = "正在连接用户房…"
	d.list = ui.ListState{FollowEnd: true}
	d.list.Key = func(i int) any { return d.messages[i].Seq }
	d.focusDraft = true
	d.epoch++
}

func (a *desktop) managedCommand(body map[string]any) string {
	d := &a.managedChat
	if !d.ready || d.conn == nil {
		return ""
	}
	id := randomToken()
	body["requestId"] = id
	select {
	case d.conn.commands <- body:
		return id
	default:
		d.problem = "请求队列忙，请稍后重试"
		return ""
	}
}

func (a *desktop) sendManagedChat() {
	d := &a.managedChat
	draft := a.managedDraft()
	if !d.ready || d.pending != "" || d.mode != "on" || d.room.Status != "active" {
		return
	}
	if strings.TrimSpace(draft.Text) == "" || len(utf16.Encode([]rune(draft.Text))) > 256 {
		d.problem = "请输入不超过 256 UTF-16 单位的文字"
		return
	}
	if draft.ClientID == "" {
		a.preparePrivateDraft(draft)
	}
	body := draft.payload()
	body["type"] = "send"
	d.pending = a.managedCommand(body)
	d.sentAt = time.Now()
	d.problem = ""
}

func (a *desktop) managedHistory(after bool) {
	d := &a.managedChat
	if d.historyRequest != "" {
		return
	}
	body := map[string]any{"type": "history"}
	if len(d.messages) > 0 {
		if after {
			body["afterSeq"] = d.syncedSeq
		} else {
			body["beforeSeq"] = d.messages[0].Seq
		}
	}
	if after {
		body["afterSeq"] = d.syncedSeq
		d.historyCursor = d.syncedSeq
	}
	d.historyRequest = a.managedCommand(body)
	d.historyAfter = after
	d.historyAt = time.Now()
	if after && d.historyRequest == "" {
		d.syncNeeded = true
		d.syncAt = time.Now().Add(time.Second)
	}
}

func (a *desktop) mergeManaged(messages []managedMessage) {
	d := &a.managedChat
	follow := !d.jump.active && readingNearBottom(&d.list, &d.reading.chatReadingState)
	tail := int64(0)
	if len(d.messages) > 0 {
		tail = d.messages[len(d.messages)-1].Seq
	}
	appended := false
	draft := a.managedDraft()
	known := map[int64]bool{}
	for _, m := range d.messages {
		known[m.Seq] = true
	}
	for _, m := range messages {
		if !known[m.Seq] {
			appended = appended || m.Seq > tail
			d.messages = append(d.messages, m)
			known[m.Seq] = true
		}
		if draft.ClientID != "" && m.ClientID == draft.ClientID && m.SenderID == d.auth.profile.ID && draft.matches(m.dmMessage) {
			*draft = dmDraft{}
			d.pending = ""
			d.focusDraft = a.panel == "room-chat"
		}
	}
	sort.Slice(d.messages, func(i, j int) bool { return d.messages[i].Seq < d.messages[j].Seq })
	if follow && appended {
		d.list.ScrollToEnd()
	}
	if d.loaded {
		for known[d.syncedSeq+1] {
			d.syncedSeq++
		}
	}
}

func (a *desktop) managedMessages() []dmMessage {
	out := make([]dmMessage, len(a.managedChat.messages))
	for i, m := range a.managedChat.messages {
		out[i] = m.dmMessage
	}
	return out
}

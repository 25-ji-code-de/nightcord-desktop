package desktop

import (
	"sort"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

type dmDraft struct {
	Text, ClientID string
	ReplyTo        int64
	ReplyLabel     string
	Kind, WireText string
	start, end     int
	caret          *int
	complete       privateCompletion
}

type dmState struct {
	selectedMessage               int64
	selectionConversation         string
	reads                         map[string]*dmRead
	readVisible                   bool
	readConversation              string
	outgoing                      map[string][]*dmOutgoing
	syncedSeq                     int64
	syncInitialized               bool
	compact                       bool
	manageOpen, settingsMenuOpen  bool
	listOnly                      bool
	query, filter                 string
	conversationScroll            ui.ScrollState
	jump                          privateHistoryJump
	readAt                        time.Time
	focusDraft                    bool
	focusList, focusThread        bool
	composer, nav                 ui.Handle
	toastReturnFocus              bool
	expiresAt                     int64
	toast                         *dmToast
	retryAt, refreshAt, toastTick time.Time
	retryAttempt                  int
	historyLoaded                 bool
	auth                          *passSession
	origin                        string
	watch                         *dmWatch
	job                           *dmJob
	conversations                 []dmConversation
	selected                      string
	messages                      []dmMessage
	drafts                        map[string]*dmDraft
	mode, status, problem         string
	dirty, more, ready            bool
	list                          ui.ListState
}

func (a *desktop) closeDM() {
	a.clearDMMessageMedia()
	a.cancelDMSends()
	a.cancelDMReads()
	if a.privatePicker.source == "dm" {
		a.privatePicker = privatePickerState{}
	}
	a.clearAlertScope(a.alertScopeFor("dm", a.dm.selected))
	if a.dm.watch != nil {
		a.dm.watch.cancel()
	}
	if a.dm.job != nil {
		a.dm.job.cancel()
	}
	a.dm = dmState{}
}

func (a *desktop) openDM() {
	if a.guardRoomNavigation(a.openDM) {
		return
	}
	if a.devFeatures && a.managedChat.auth != nil {
		a.closeManagedChat()
	}
	if !a.dmAvailable() {
		return
	}
	a.captureReading()
	a.dm.toast = nil
	a.dm.manageOpen = false
	a.dm.settingsMenuOpen = false
	a.drawerOpen = false
	a.dm.listOnly = true
	a.panel = "dm"
	a.mentionPicker = false
	a.ensureDM()
	a.dm.focusList = true
}

func (a *desktop) ensureDM() {
	if a.pass == nil {
		return
	}
	if a.dm.auth != a.pass {
		a.closeDM()
		a.dm.auth = a.pass
		a.dm.origin = accountOrigin
		a.dm.drafts = map[string]*dmDraft{}
		a.dm.mode = ""
		a.dm.list.FollowEnd = true
		a.reconnectDM()
	}
}

func (a *desktop) reconnectDM() {
	d := &a.dm
	if d.auth == nil {
		return
	}
	if d.watch != nil {
		d.watch.cancel()
	}
	d.retryAt = time.Time{}
	d.watch = watchDM(d.auth, d.origin)
	d.ready = false
	d.historyLoaded = false
	d.status = "正在连接私信…"
	d.problem = ""
	d.dirty = true
}

func (a *desktop) dmDraft() *dmDraft {
	if a.dm.drafts == nil {
		a.dm.drafts = map[string]*dmDraft{}
	}
	draft := a.dm.drafts[a.dm.selected]
	if draft == nil {
		draft = &dmDraft{}
		a.dm.drafts[a.dm.selected] = draft
	}
	return draft
}

func (a *desktop) dmSelected() *dmConversation {
	for i := range a.dm.conversations {
		if a.dm.conversations[i].ID == a.dm.selected {
			return &a.dm.conversations[i]
		}
	}
	return nil
}

func (a *desktop) selectDM(id string) {
	a.dm.selectedMessage = 0
	a.dm.selectionConversation = id
	a.flushDMReads()
	if job := a.dm.job; job != nil {
		if a.devFeatures || (job.kind != "refresh" && job.kind != "history" && job.kind != "older" && job.kind != "locate") {
			return
		}
		job.cancel()
		a.dm.job = nil
		a.dm.dirty = true
	}
	a.privatePicker = privatePickerState{}
	a.dm.focusDraft = a.devFeatures || !a.dm.compact
	a.dm.focusThread = !a.devFeatures && a.dm.compact
	a.dm.listOnly = false
	a.dm.settingsMenuOpen = false
	a.dm.jump = privateHistoryJump{}
	a.clearDMMessageMedia()
	a.dm.selected = id
	if cv := a.dmSelected(); cv != nil {
		a.dm.filter = "all"
		if cv.Hidden {
			a.dm.filter = "hidden"
		} else if a.receivedDMRequest(*cv) {
			a.dm.filter = "requests"
		}
	}
	a.dm.historyLoaded = false
	a.dm.syncedSeq = 0
	a.dm.syncInitialized = false
	a.dm.messages = nil
	a.dm.more = false
	a.dm.problem = ""
	a.dm.list = ui.ListState{FollowEnd: true}
	a.dmDo("history", id, "", nil)
}

func (a *desktop) createDM(peer member) {
	if a.managedChat.auth != nil {
		a.createDMFrom(peer, a.managedChat.room.ID, "managed")
		return
	}
	a.createDMFrom(peer, a.roomName, "")
}

func (a *desktop) createDMFrom(peer member, room, sourceType string) {
	if a.guardRoomNavigation(func() { a.createDMFrom(peer, room, sourceType) }) {
		return
	}
	if !a.dmAvailable() {
		return
	}
	a.openDM()
	if a.pass == nil {
		return
	}
	if a.dm.job != nil {
		a.dm.problem = "请等待当前私信操作完成后重试"
		return
	}
	a.dmDo("create", "", "", map[string]any{"peerId": peer.id, "sourceRoom": room, "sourceType": sourceType})
}

func (a *desktop) dmSend() {
	if !a.devFeatures {
		a.enqueueDM()
		return
	}
	d := &a.dm
	draft := a.dmDraft()
	c := a.dmSelected()
	if c == nil || c.Hidden || d.job != nil || d.mode != "on" || !d.ready {
		return
	}
	if draft.ClientID == "" && c.State != "none" && c.State != "accepted" {
		d.problem = "请等待私信申请被接受"
		return
	}
	if strings.TrimSpace(draft.Text) == "" || len(utf16.Encode([]rune(draft.Text))) > 256 {
		d.problem = "请输入不超过 256 UTF-16 单位的私信"
		return
	}
	if draft.ClientID == "" {
		a.preparePrivateDraft(draft)
	}
	a.dmDo("send", c.ID, "/messages", draft.payload())
}

func (a *desktop) mergeDM(messages []dmMessage) {
	d := &a.dm
	known := map[int64]bool{}
	for _, m := range d.messages {
		known[m.Seq] = true
	}
	for _, m := range messages {
		if m.Seq > 0 && !known[m.Seq] {
			d.messages = append(d.messages, m)
			known[m.Seq] = true
		}
	}
	sort.Slice(d.messages, func(i, j int) bool { return d.messages[i].Seq < d.messages[j].Seq })
	if !a.devFeatures {
		a.reconcileDMSends(d.selected, d.messages)
		a.advanceDMSync()
		return
	}
	// Only a confirmed sender/clientMessageId pair may clear an uncertain draft.
	draft := a.dmDraft()
	for _, m := range d.messages {
		if draft.ClientID != "" && m.ClientID == draft.ClientID && m.SenderID == d.auth.profile.ID && draft.matches(m) {
			*draft = dmDraft{}
			d.focusDraft = a.panel == "dm"
		}
	}
}

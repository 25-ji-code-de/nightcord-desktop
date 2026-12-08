package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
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
type dmResult struct {
	response      dmResponse
	conversations []dmConversation
	err           error
}
type dmJob struct {
	cancel   context.CancelFunc
	result   chan dmResult
	kind, id string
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
func (a *desktop) dmDo(kind, id, suffix string, body any) {
	d := &a.dm
	if d.auth == nil || d.job != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	job := &dmJob{cancel: cancel, result: make(chan dmResult, 1), kind: kind, id: id}

	d.job = job
	auth, origin := d.auth, d.origin
	d.problem = ""
	after := int64(0)
	if !a.devFeatures {
		after = d.syncedSeq
	} else if len(d.messages) > 0 {
		after = d.messages[len(d.messages)-1].Seq
	}
	go func() {
		var out dmResult
		request := func(method, path string, body any) dmResponse {
			if out.err != nil {
				return dmResponse{}
			}
			r, err := dmRequest(ctx, auth, origin, method, path, body)
			out.err = err
			return r
		}
		switch kind {
		case "refresh":
			cursor := ""
			for i := 0; i < 100; i++ {
				r := request("GET", "/api/dm/conversations?cursor="+url.QueryEscape(cursor), nil)
				for i := range r.Conversations {
					r.Conversations[i].Revision = r.Revision
				}
				out.conversations = append(out.conversations, r.Conversations...)
				if out.err != nil || r.Next == "" {
					break
				}
				if r.Next <= cursor {
					out.err = fmt.Errorf("私信分页游标未前进")
					break
				}
				cursor = r.Next
				if i == 99 {
					out.err = fmt.Errorf("会话过多，请稍后重试")
				}
			}
			visible := false
			for _, cv := range out.conversations {
				if cv.ID == id && !cv.Hidden {
					visible = true
				}
			}
			if id != "" && visible {
				out.response = request("GET", dmPath(id, fmt.Sprintf("/messages?after=%d", after)), nil)
			}
		case "history", "older", "locate":
			out.response = request("GET", dmPath(id, "/messages"+suffix), nil)
		case "create":
			out.response = request("POST", "/api/dm/conversations", body)
		default:
			out.response = request("POST", dmPath(id, suffix), body)
		}
		job.result <- out
	}()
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
func (a *desktop) pollDM(c *ui.Context) {
	d := &a.dm
	if d.auth == nil {
		return
	}
	if d.expiresAt > 0 && time.Now().UnixMilli() >= d.expiresAt {
		a.receive(serverEvent{Type: "auth-error", Error: errLoginExpired.Error()})
		return
	}
	if d.auth != a.pass {
		a.closeDM()
		return
	}
	if d.watch != nil {
		for i := 0; i < 32; i++ {
			select {
			case e := <-d.watch.events:
				if e.mode != "" {
					d.mode = e.mode
				}
				if e.err != nil {
					d.watch.cancel()
					d.watch = nil
					d.ready = false
					d.status = e.err.Error()
					if errors.Is(e.err, errLoginExpired) {
						a.receive(serverEvent{Type: "auth-error", Error: e.err.Error()})
						return
					}
					if !e.terminal {
						d.retryAt = time.Now().Add(dmRetryDelay(d.retryAttempt))
						d.retryAttempt++
					}
					goto noticesDone
				}
				if e.ready {
					d.ready = true
					d.expiresAt = e.expiresAt
					d.retryAttempt = 0
					d.mode = e.mode
					d.status = ""
					a.flushDMReads()
					if d.mode == "read-only" {
						d.status = "私信当前只读"
					}
				}
				if e.changed {
					if e.conversation != nil {
						a.dmChanged(*e.conversation, e.revision, e.silent || !d.ready)
					}
					d.dirty = true
				}
			default:
				goto noticesDone
			}
		}
	}
noticesDone:
	if !a.devFeatures && !a.pollDMSends() {
		return
	}
	if d.watch == nil && !d.retryAt.IsZero() && !time.Now().Before(d.retryAt) {
		a.reconnectDM()
	}
	if d.job != nil {
		select {
		case r := <-d.job.result:
			job := d.job
			job.cancel()
			d.job = nil
			if r.err != nil {
				d.problem = r.err.Error()
				if job.kind == "locate" {
					d.jump.pageDone(d.messages, d.problem)
				}
				if errors.Is(r.err, errLoginExpired) {
					a.receive(serverEvent{Type: "auth-error", Error: r.err.Error()})
					return
				}
				if job.kind == "read" {
					d.readAt = time.Now().Add(2 * time.Second)
				}
				if job.kind == "refresh" {
					d.dirty = true
					d.refreshAt = time.Now().Add(2 * time.Second)
				}
				break
			}
			if job.kind == "refresh" {
				for _, cv := range r.conversations {
					a.dmChanged(cv, cv.Revision, true)
				}
			}
			if cv := r.response.Conversation; cv != nil {
				a.dmChanged(*cv, r.response.Revision, true)
			}

			if cv := a.dmSelected(); cv != nil && cv.Hidden {
				a.clearAlertScope(a.alertScopeFor("dm", d.selected))
				d.messages = nil
				d.more = false
			}
			if job.kind == "accept" {
				d.filter = "all"
				d.focusDraft = a.panel == "dm"
			}
			if job.kind == "hide" && r.response.Conversation != nil {
				d.filter = "all"
				if r.response.Conversation.Hidden {
					d.filter = "hidden"
				}
			}
			if job.kind == "hide" && r.response.Conversation != nil && !r.response.Conversation.Hidden {
				a.selectDM(job.id)
				break
			}
			if job.kind == "create" && r.response.Conversation != nil {
				a.selectDM(r.response.Conversation.ID)
				break
			}
			if cv := a.dmSelected(); job.id == d.selected && cv != nil && !cv.Hidden {
				if job.kind == "refresh" && d.historyLoaded {
					a.directMessageAlerts(r.response.Messages)
				}
				a.mergeDM(r.response.Messages)
				if !a.devFeatures && !d.syncInitialized && (job.kind == "history" || job.kind == "refresh") {
					// The initial page is authoritative, even when an own-send ACK arrived first.
					d.syncInitialized = true
					for _, m := range r.response.Messages {
						d.syncedSeq = max(d.syncedSeq, m.Seq)
					}
					a.advanceDMSync()
				}
				if r.response.Message != nil {
					a.mergeDM([]dmMessage{*r.response.Message})
					d.list.ScrollToEnd()
				}
				if job.kind == "history" || job.kind == "older" || job.kind == "locate" {
					d.historyLoaded = true
					d.more = r.response.More
				}
				if job.kind == "locate" {
					d.jump.pageDone(d.messages, "")
				}
				if job.kind == "refresh" && !r.response.More {
					d.historyLoaded = true
				}
				if job.kind == "refresh" && r.response.More {
					d.dirty = true
				}
			}
			if job.kind != "refresh" && job.kind != "older" && job.kind != "locate" {
				d.dirty = true
			}
		default:
		}
	}
	if d.dirty && d.job == nil && d.ready && !time.Now().Before(d.refreshAt) {
		d.dirty = false
		a.dmDo("refresh", d.selected, "", nil)
	}
	if a.devFeatures && d.job == nil && !d.dirty && d.ready && d.historyLoaded && !a.privatePicker.open && a.viewingMessages("dm") && !time.Now().Before(d.readAt) {
		if cv := a.dmSelected(); cv != nil && !cv.Hidden && cv.Unread > 0 && len(d.messages) > 0 {
			seq := d.messages[len(d.messages)-1].Seq
			if seq > cv.ReadSeq {
				d.readAt = time.Now().Add(350 * time.Millisecond)
				a.dmDo("read", cv.ID, "/read", map[string]int64{"seq": seq})
			}
		}
	}
	if !a.devFeatures && !a.pollDMReads(c) {
		return
	}
	schedulePoll(c, 50*time.Millisecond)
}
func (a *desktop) dmPanel(c *ui.Context) {
	if !a.devFeatures {
		a.mainDMPanel(c)
		return
	}
	d := &a.dm
	ui.Column(c.Key("dm-panel")).Label("私信面板").Grow(1).MinWidth(0).FillHeight().Children(func() {
		a.accountPanelHeader(c, "私信", "返回房间", func() { a.goChat(false) })
		if a.pass == nil {
			a.empty(c, "登录后使用私信", "使用 SEKAI Pass 登录后，从房间成员资料卡发起私信。")
			ui.Button(c, "登录 SEKAI Pass").OnClick(a.openConnection)
			return
		}
		ui.Row(c).Padding(8, 16).Gap(12).AlignItems(ui.Center).Children(func() {
			status := d.status
			if d.job != nil {
				status += " · 正在同步…"
			}
			ui.Text(c, status).FontSize(12).Grow(1).MinWidth(0).Wrap()
			ui.Button(c, "刷新私信").Disabled(d.job != nil).OnClick(func() {
				if d.watch == nil {
					a.reconnectDM()
				} else {
					d.dirty = true
				}
			})
		})
		if d.problem != "" {
			ui.Text(c, d.problem).Label("私信错误").FontSize(13).Wrap().Padding(6, 16)
		}
		if d.mode == "read-only" {
			a.muted(c, "服务器私信处于只读模式。")
		}
		width, _ := c.Size()
		compact := width <= 768 || width <= 1024 && c.Preferences().Pointer == ui.PointerCoarse
		ui.Row(c.Key("dm-layout")).Label("私信布局").Grow(1).MinHeight(0).FillWidth().Children(func() {
			if !compact || d.selected == "" {
				a.dmConversationList(c, compact)
			}
			if !compact || d.selected != "" {
				ui.Column(c.Key("dm-thread")).Label("私信消息区").Grow(1).MinWidth(0).FillHeight().Children(func() { a.dmThread(c) })
			}
		})
	})
}

func (a *desktop) dmThread(c *ui.Context) {
	d := &a.dm
	cv := a.dmSelected()
	if cv == nil {
		a.empty(c, "开始一段对话", "从成员资料卡发起私信，或在左侧选择一段会话。")
		return
	}
	ui.Row(c).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Button(c, "会话列表").Disabled(d.job != nil).OnClick(func() { d.selected = ""; d.messages = nil })
		ui.Text(c, cv.Peer.DisplayName).FontSize(16).Bold()
		state := map[string]string{"none": "首条消息将发送私信申请", "pending": "等待接受私信申请", "accepted": "已接受", "rejected": "申请已拒绝"}[cv.State]
		ui.Text(c, state).FontSize(12)
		if (cv.State == "pending" || cv.State == "rejected") && cv.Initiator != d.auth.profile.ID {
			ui.Button(c, "接受申请").Disabled(d.job != nil || d.mode != "on").OnClick(func() { a.dmDo("accept", cv.ID, "/accept", map[string]any{}) })
			ui.Button(c, "拒绝申请").Disabled(d.job != nil || d.mode != "on" || cv.State == "rejected").OnClick(func() { a.dmDo("reject", cv.ID, "/reject", map[string]any{}) })
		}
	})
	ui.Row(c).Padding(0, 16).Gap(8).Wrap().Children(func() {
		hide := "隐藏会话"
		if cv.Hidden {
			hide = "恢复会话"
		}
		ui.Button(c, hide).Disabled(d.job != nil).OnClick(func() { a.dmDo("hide", cv.ID, "/hide", map[string]bool{"hidden": !cv.Hidden}) })
		refuse := "拒收对方消息"
		if cv.RefuseIncoming {
			refuse = "允许对方消息"
		}
		ui.Button(c, refuse).Disabled(d.job != nil).OnClick(func() { a.dmDo("refuse", cv.ID, "/refuse", map[string]bool{"refuseIncoming": !cv.RefuseIncoming}) })
		ui.Button(c, "标记已读").Disabled(d.job != nil || len(d.messages) == 0).OnClick(func() { a.dmDo("read", cv.ID, "/read", map[string]int64{"seq": d.messages[len(d.messages)-1].Seq}) })
		ui.Button(c, "更早消息").Disabled(d.job != nil || !d.more || len(d.messages) == 0).OnClick(func() { a.dmDo("older", cv.ID, fmt.Sprintf("?before=%d", d.messages[0].Seq), nil) })
	})
	if cv.Hidden {
		a.empty(c, "会话已隐藏", "恢复会话后可查看历史；隐藏不会阻止对方发送，拒收需单独设置。")
		return
	}
	d.list.Key = func(i int) any { return d.messages[i].Seq }
	d.list.FollowAnimation = &privateFollowMotion
	ui.List(c.Key("dm-log-"+d.selected), &d.list, len(d.messages), func(i int) {
		m := d.messages[i]
		name := cv.Peer.DisplayName
		own := m.SenderID == d.auth.profile.ID
		if own {
			name = "你"
		}
		var previous *dmMessage
		if i > 0 {
			previous = &d.messages[i-1]
		}
		a.dmMessageRow(c, m, previous, name, own,
			d.ready && d.job == nil && d.mode == "on" && cv.State == "accepted" && a.dmDraft().ClientID == "",
			func() { a.setPrivateReply(a.dmDraft(), m, name); d.focusDraft = true },
			func() {
				a.privateQuote(c, m.ReplyTo, d.messages, func(id string) string {
					if id == d.auth.profile.ID {
						return "你"
					}
					return cv.Peer.DisplayName
				}, &d.list, false)
			})
	}).Grow(1).MinHeight(0)
	a.privateJumpBar(c, false)
	a.privateLatestButton(c, &d.list, len(d.messages))
	if d.mode != "on" || cv.State != "none" && cv.State != "accepted" {
		return
	}
	draft := a.dmDraft()
	composer := ui.Column(c.Key("dm-composer-"+d.selected)).Padding(12, 16).Gap(6)
	composer.Children(func() {
		a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
		input := ui.TextArea(c, &draft.Text).Bind(&d.composer).Label("私信输入框").Placeholder("发送私信…").Lines(1, 3).MaxHeight(84).FillWidth().Disabled(draft.ClientID != "").OnTextKey(func(k ui.TextKey) bool {
			if a.privateCompletionKey(c, draft, k) {
				return true
			}
			if k.Key == ui.KeyEnter && k.Mods == 0 {
				draft.Text = k.Text()
				a.dmSend()
				return true
			}
			return false
		})
		a.privateDraftSelection(input, draft, &d.focusDraft)

		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			label := "发送私信"
			if draft.ClientID != "" {
				label = "重试发送"
			}
			a.privatePickerButtons(c, "dm", d.selected, draft, d.job != nil || !d.ready || d.mode != "on" || (cv.State != "none" && cv.State != "accepted"))
			ui.PrimaryButton(c, label).Disabled(d.job != nil || !d.ready || d.mode != "on" || strings.TrimSpace(draft.Text) == "" || (draft.ClientID == "" && cv.State != "none" && cv.State != "accepted")).OnClick(a.dmSend)
			ui.Text(c, fmt.Sprintf("%d / 256 · Enter 发送", len(utf16.Encode([]rune(draft.Text))))).FontSize(11)
			if draft.ClientID != "" && d.job == nil {
				ui.Button(c, "保留文字并重新编辑").OnClick(func() { draft.ClientID = ""; draft.Kind, draft.WireText = "", ""; d.focusDraft = true })
			}
		})
		if draft.ClientID != "" && d.job == nil {
			a.muted(c, "原消息可能已保存。重试沿用消息编号；重新编辑前请刷新核对历史。")
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
}

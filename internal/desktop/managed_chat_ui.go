package desktop

import (
	"fmt"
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
	for i := 0; i < 64; i++ {
		select {
		case e := <-d.conn.events:
			if e.err != nil {
				a.failManaged(e.err)
				schedulePoll(c, 100*time.Millisecond)
				return
			}

			if e.renewing {
				d.ready = false
				d.status = "正在续期身份…"
				continue
			}
			f := e.frame
			switch f.Type {
			case "ready", "room:visibility-required":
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
					continue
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
			case "history":
				if f.RequestID == d.historyRequest {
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
			case "error":
				if f.RequestID == d.visibilityRequest {
					d.visibility.pending = ""
					d.visibilityRequest = ""
					d.visibility.problem = (&roomsError{Code: f.Code}).Error()
				}
				if managedTerminal((&roomsError{Code: f.Code})) {
					a.failManaged(&roomsError{Code: f.Code})
					return
				}
				d.problem = (&roomsError{Code: f.Code}).Error()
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
			}
		default:
			goto drained
		}
	}
drained:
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
	schedulePoll(c, 50*time.Millisecond)
}
func (a *desktop) managedChatPanel(c *ui.Context) {
	d := &a.managedChat
	ui.Column(c.Key(fmt.Sprintf("managed-chat-%d", d.epoch))).Label("用户房聊天").Grow(1).MinWidth(0).FillHeight().Children(func() {
		if a.devFeatures {
			a.accountPanelHeader(c, d.room.Name, "房间管理", a.openRooms)
		} else {
			a.managedHeader(c)
		}
		if d.auth == nil {
			a.empty(c, "登录后进入用户房", "请先在用户房管理中选择已加入的房间。")
			return
		}
		ui.Row(c).Hidden(!a.devFeatures && d.ready && !d.more && !d.syncNeeded).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("%s · %d 人在线", d.status, len(d.online))).FontSize(12)
			ui.Button(c, "重连用户房").OnClick(a.reconnectManagedChat)
			ui.Button(c, "更早的用户房消息").Disabled(!d.ready || !d.more || d.historyRequest != "").OnClick(func() { a.managedHistory(false) })
			ui.Button(c, "加载用户房新消息").Disabled(!d.ready || d.historyRequest != "").OnClick(func() { a.managedHistory(true) })
		})
		if d.mode == "read-only" || d.room.Status == "archived" {
			ui.Text(c, "房间当前只读，可查看历史").FontSize(12).Padding(4, 16)
		}
		if d.problem != "" {
			ui.Text(c, d.problem).Label("用户房聊天错误").Wrap().FontSize(12).Padding(4, 16)
		}
		if d.visibilityRequired {
			a.managedVisibilityConfirmation(c)
			return
		}
		if d.blocked {
			a.empty(c, "无法访问当前房间", "请在房间管理中核对成员资格后重新进入。")
			return
		}
		d.list.Key = func(i int) any { return d.messages[i].Seq }
		d.list.FollowAnimation = &privateFollowMotion
		d.reading.rows = map[int]ui.Rect{}
		ui.Column(c.Key("managed-log-area")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			a.prepareFolds("managed:"+d.room.ID, a.toolMessages())
			list := ui.List(c.Key("managed-log"), &d.list, len(d.messages), func(i int) {
				m := d.messages[i]
				a.foldRow(c, int(m.Seq), func() {
					a.managedMessageRow(c, m,
						d.ready && d.mode == "on" && d.room.Status == "active" && a.managedDraft().ClientID == "",
						func() { a.setPrivateReply(a.managedDraft(), m.dmMessage, m.Sender.DisplayName); d.focusDraft = true },
						func() { a.privateQuote(c, m.ReplyTo, a.managedMessages(), a.managedMemberName, &d.list, true) })
				})
			}).Label("用户房消息列表").Fill().TrackScroll(&d.reading.scroll).Padding(a.mobileSize(16, 12), 0).Gap(2)
			d.reading.bounds = list.Bounds()
			if !a.devFeatures {
				a.managedReadingTab(c)
			}
		})
		a.privateJumpBar(c, true)
		if !a.devFeatures {
			ui.Box(c.Key("managed-reading-anchor")).Height(0).FillWidth().Children(func() { a.managedReadingBottom(c) })
			a.managedComposer(c)
			return
		}
		a.privateLatestButton(c, &d.list, len(d.messages))
		draft := a.managedDraft()
		composer := ui.Column(c).Padding(12, 16).Gap(8)
		composer.Children(func() {
			a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
			input := ui.TextArea(c, &draft.Text).Bind(&d.composer).Label("用户房消息输入").FillWidth().Lines(2, 4).MaxHeight(100).Disabled(draft.ClientID != "").Placeholder("发送文字到用户房").OnTextKey(func(k ui.TextKey) bool {
				if a.privateCompletionKey(c, draft, k) {
					return true
				}
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					draft.Text = k.Text()
					a.sendManagedChat()
					return true
				}
				return false
			})
			a.privateDraftSelection(input, draft, &d.focusDraft)
			ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
				label := "发送用户房消息"
				if draft.ClientID != "" {
					label = "重试用户房消息"
				}
				a.privatePickerButtons(c, "room-chat", d.room.ID, draft, !d.ready || d.mode != "on" || d.room.Status != "active")
				ui.PrimaryButton(c, label).Disabled(!d.ready || d.pending != "" || d.mode != "on" || d.room.Status != "active").OnClick(a.sendManagedChat)
				ui.Text(c, fmt.Sprintf("%d / 256", len(utf16.Encode([]rune(draft.Text))))).FontSize(11)
				if draft.ClientID != "" && d.pending == "" {
					ui.Button(c, "保留文字重新编辑").OnClick(func() {
						draft.ClientID = ""
						draft.Kind, draft.WireText = "", ""
						d.focusDraft = true
						d.problem = "原消息可能已保存；重新发送前请核对历史"
					})
				}
			})
			if draft.ClientID != "" {
				a.muted(c, "等待确认或使用原编号重试；重新编辑前请先核对历史。")
			}
			a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
		})
	})
}

// Resolve identity tokens for display without rendering public-room resources.
func managedDisplayText(text string) string {
	var out strings.Builder
	for _, part := range sekaiParts(text) {
		if part.kind == "mention" {
			out.WriteString(mentionDisplay(part))
		} else {
			out.WriteString(part.raw)
		}
	}
	return out.String()
}

func (a *desktop) managedMessages() []dmMessage {
	out := make([]dmMessage, len(a.managedChat.messages))
	for i, m := range a.managedChat.messages {
		out[i] = m.dmMessage
	}
	return out
}

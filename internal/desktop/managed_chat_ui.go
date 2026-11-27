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
	presenceChanges         map[string]presenceChange
	presenceRecent          []string
	auth                    *passSession
	origin                  string
	room                    managedRoom
	conn                    *managedConnection
	drafts                  map[string]*dmDraft
	messages                []managedMessage
	online                  []string
	ready, more             bool
	mode, problem, status   string
	pending, historyRequest string
	historyAfter            bool
	sentAt, historyAt       time.Time
	list                    ui.ListState
	epoch                   int
	focusDraft              bool
}

func (a *desktop) closeManagedChat() {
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
	d := &a.managedChat
	if d.auth != a.pass {
		a.closeManagedChat()
		d.auth = a.pass
		d.origin = accountOrigin
	}
	a.panel = "room-chat"
	if d.room.ID != room.ID || d.conn == nil {
		d.room = room
		a.reconnectManagedChat()
	}
}
func (a *desktop) reconnectManagedChat() {
	d := &a.managedChat
	if d.auth == nil {
		return
	}
	if d.conn != nil {
		d.conn.cancel()
	}
	d.conn = connectManaged(d.auth, d.origin, d.room.ID)
	d.ready = false
	d.messages = nil
	d.online = nil
	d.presenceChanges = nil
	d.presenceRecent = nil
	d.more = false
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
		draft.ClientID = randomToken()
	}
	d.pending = a.managedCommand(map[string]any{"type": "send", "kind": "text", "text": draft.Text, "clientMessageId": draft.ClientID})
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
			body["afterSeq"] = d.messages[len(d.messages)-1].Seq
		} else {
			body["beforeSeq"] = d.messages[0].Seq
		}
	}
	d.historyRequest = a.managedCommand(body)
	d.historyAfter = after
	d.historyAt = time.Now()
}
func (a *desktop) mergeManaged(messages []managedMessage) {
	d := &a.managedChat
	draft := a.managedDraft()
	known := map[int64]bool{}
	for _, m := range d.messages {
		known[m.Seq] = true
	}
	for _, m := range messages {
		if !known[m.Seq] {
			d.messages = append(d.messages, m)
			known[m.Seq] = true
		}
		if draft.ClientID != "" && m.ClientID == draft.ClientID && m.SenderID == d.auth.profile.ID && m.Kind == "text" && m.Text == draft.Text {
			draft.Text = ""
			draft.ClientID = ""
			d.pending = ""
			d.focusDraft = a.panel == "room-chat"
		}
	}
	sort.Slice(d.messages, func(i, j int) bool { return d.messages[i].Seq < d.messages[j].Seq })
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
	if d.conn == nil {
		return
	}
	for i := 0; i < 64; i++ {
		select {
		case e := <-d.conn.events:
			if e.err != nil {
				a.clearAlertScope(a.alertScopeFor("room-chat", d.room.ID))
				d.conn.cancel()
				d.conn = nil
				d.ready = false
				d.messages = nil
				d.online = nil
				d.presenceChanges = nil
				d.presenceRecent = nil
				d.pending = ""
				d.historyRequest = ""
				d.epoch++
				d.status = "已断开，已清除当前历史"
				d.problem = e.err.Error()
				return
			}
			if e.renewing {
				d.ready = false
				d.status = "正在续期身份…"
				continue
			}
			f := e.frame
			switch f.Type {
			case "ready":
				d.ready = true
				d.status = "用户房已连接"
				d.mode = e.mode
				d.room = a.acceptRoomMetadata(*f.Room)
				a.observeManagedPresence(f.Online, e.initial)
				if e.initial {
					d.more = f.More
					a.mergeManaged(f.Messages)
				}
			case "presence":
				a.observeManagedPresence(f.Online, !d.ready)
			case "changed":
				if f.Room != nil {
					d.room = a.acceptRoomMetadata(*f.Room)
				}
			case "message", "ack":
				if f.Type == "message" && d.ready {
					a.managedMessageAlert(*f.Message)
				}
				a.mergeManaged([]managedMessage{*f.Message})
			case "history":
				if f.RequestID == d.historyRequest {
					d.historyRequest = ""
					a.mergeManaged(f.Messages)
					if !d.historyAfter {
						d.more = f.More
					} else if f.More {
						d.problem = "还有后续消息，请再次加载新消息"
					}
				}
			case "error":
				d.problem = (&roomsError{Code: f.Code}).Error()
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
				}
			}
		default:
			goto drained
		}
	}
drained:
	if d.pending != "" && time.Since(d.sentAt) > 15*time.Second {
		d.pending = ""
		d.problem = "请求未确认。消息草稿及编号保留；请先核对历史，再重试"
	}
	if d.historyRequest != "" && time.Since(d.historyAt) > 15*time.Second {
		d.historyRequest = ""
		d.problem = "历史读取超时，请重试"
	}
	c.After(50 * time.Millisecond)
}
func (a *desktop) managedChatPanel(c *ui.Context) {
	d := &a.managedChat
	ui.Column(c.Key(fmt.Sprintf("managed-chat-%d", d.epoch))).Label("用户房聊天").Grow(1).MinWidth(0).FillHeight().Children(func() {
		a.accountPanelHeader(c, d.room.Name, "房间管理", a.openRooms)
		if d.auth == nil {
			a.empty(c, "登录后进入用户房", "请先在用户房管理中选择已加入的房间。")
			return
		}
		ui.Row(c).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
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
		ui.List(c.Key("managed-log"), &d.list, len(d.messages), func(i int) {
			m := d.messages[i]
			ui.Column(c.Key(fmt.Sprintf("room-msg-%d", m.Seq))).Padding(10, 16).Gap(4).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, m.Sender.DisplayName).FontSize(13).Bold()
					ui.Text(c, time.UnixMilli(m.Timestamp).Local().Format("01-02 15:04")).FontSize(11).TextColor(a.theme.TextMuted)
					ui.Spacer(c)
					ui.Button(c, "复制").Label(fmt.Sprintf("复制用户房消息 %d", m.Seq)).OnClick(func() { c.Services().WriteClipboard(m.Text) })
				})
				if m.ReplyTo > 0 {
					ui.Text(c, fmt.Sprintf("回复 #%d", m.ReplyTo)).FontSize(11)
				}
				if m.Kind == "sticker" {
					ui.Text(c, "[贴纸] "+m.Text).Wrap()
				} else {
					ui.Text(c, managedDisplayText(m.Text)).Label(fmt.Sprintf("用户房正文 %d", m.Seq)).Wrap().Selectable().FontSize(15)
				}
			})
		}).Grow(1).MinHeight(0)
		draft := a.managedDraft()
		ui.Column(c).Padding(12, 16).Gap(8).Children(func() {
			input := ui.TextArea(c, &draft.Text).Label("用户房消息输入").FillWidth().Lines(2, 4).MaxHeight(100).Disabled(draft.ClientID != "").Placeholder("发送文字到用户房").OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					a.sendManagedChat()
					return true
				}
				return false
			})
			if d.focusDraft && draft.ClientID == "" {
				input.Focus()
				d.focusDraft = false
			}
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				label := "发送用户房消息"
				if draft.ClientID != "" {
					label = "重试用户房消息"
				}
				ui.PrimaryButton(c, label).Disabled(!d.ready || d.pending != "" || d.mode != "on" || d.room.Status != "active").OnClick(a.sendManagedChat)
				ui.Text(c, fmt.Sprintf("%d / 256", len(utf16.Encode([]rune(draft.Text))))).FontSize(11)
				if draft.ClientID != "" && d.pending == "" {
					ui.Button(c, "保留文字重新编辑").OnClick(func() { draft.ClientID = ""; d.problem = "原消息可能已保存；重新发送前请核对历史" })
				}
			})
			if draft.ClientID != "" {
				a.muted(c, "等待确认或使用原编号重试；重新编辑前请先核对历史。")
			}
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

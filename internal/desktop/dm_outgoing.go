package desktop

import (
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

// UI owns these immutable payloads and all mutations. Workers only return values.
// A draft is separate from its optimistic messages so typing and switching
// conversations cannot change a request that is already in flight.
type dmOutgoing struct {
	conversation string
	draft        dmDraft
	job          *dmJob
	problem      string
}

func (a *desktop) cancelDMSends() {
	for _, items := range a.dm.outgoing {
		for _, item := range items {
			if item.job != nil {
				item.job.cancel()
			}
		}
	}
}
func (a *desktop) dmConversation(id string) *dmConversation {
	for i := range a.dm.conversations {
		if a.dm.conversations[i].ID == id {
			return &a.dm.conversations[i]
		}
	}
	return nil
}
func (a *desktop) enqueueDM() {
	d := &a.dm
	cv := a.dmSelected()
	draft := a.dmDraft()
	if d.auth == nil || d.auth != a.pass || cv == nil || cv.Hidden || d.mode != "on" || !d.ready {
		return
	}
	if cv.State != "none" && cv.State != "accepted" {
		d.problem = "请等待私信申请被接受"
		return
	}
	if strings.TrimSpace(draft.Text) == "" || utf16Length(draft.Text) > 256 {
		d.problem = "请输入不超过 256 UTF-16 单位的私信"
		return
	}
	a.preparePrivateDraft(draft)
	item := &dmOutgoing{conversation: cv.ID, draft: *draft}
	item.draft.caret = nil
	item.draft.complete = privateCompletion{}
	if d.outgoing == nil {
		d.outgoing = map[string][]*dmOutgoing{}
	}
	d.outgoing[cv.ID] = append(d.outgoing[cv.ID], item)
	*draft = dmDraft{}
	d.focusDraft = true
	d.problem = ""
	d.list.ScrollToEnd()
	a.startDMSend(item)
}
func (a *desktop) startDMSend(item *dmOutgoing) {
	d := &a.dm
	cv := a.dmConversation(item.conversation)
	if item.job != nil || d.auth == nil || d.auth != a.pass || cv == nil || cv.Hidden || d.mode != "on" || !d.ready {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	job := &dmJob{cancel: cancel, result: make(chan dmResult, 1), kind: "send", id: item.conversation}
	item.job = job
	item.problem = ""
	auth, origin, body := d.auth, d.origin, item.draft.payload()
	go func() {
		response, err := dmRequest(ctx, auth, origin, "POST", dmPath(job.id, "/messages"), body)
		job.result <- dmResult{response: response, err: err}
	}()
}
func (a *desktop) reconcileDMSends(id string, messages []dmMessage) {
	d := &a.dm
	if d.auth == nil {
		return
	}
	remaining := d.outgoing[id][:0]
	for _, item := range d.outgoing[id] {
		confirmed := false
		for _, m := range messages {
			if m.ClientID == item.draft.ClientID && m.SenderID == d.auth.profile.ID && item.draft.matches(m) {
				confirmed = true
				break
			}
		}
		if confirmed {
			if item.job != nil {
				item.job.cancel()
			}
		} else {
			remaining = append(remaining, item)
		}
	}
	if len(remaining) == 0 {
		delete(d.outgoing, id)
	} else {
		d.outgoing[id] = remaining
	}
}
func (a *desktop) advanceDMSync() {
	d := &a.dm
	if !d.syncInitialized {
		return
	}
	for _, m := range d.messages {
		if m.Seq == d.syncedSeq+1 {
			d.syncedSeq++
		}
	}
}
func (a *desktop) pollDMSends() bool {
	d := &a.dm
	for id, items := range d.outgoing {
		// Reconciliation may compact the original slice while applying this response.
		for _, item := range append([]*dmOutgoing(nil), items...) {
			if item.job == nil {
				continue
			}
			select {
			case result := <-item.job.result:
				item.job.cancel()
				item.job = nil
				if result.err == nil {
					m := result.response.Message
					cv := result.response.Conversation
					if m == nil || cv == nil || cv.ID != id || m.ClientID != item.draft.ClientID || m.SenderID != d.auth.profile.ID || !item.draft.matches(*m) {
						result.err = errors.New("发送结果未确认，请沿用原消息编号重试。")
					}
				}
				if result.err != nil {
					if errors.Is(result.err, errLoginExpired) {
						a.receive(serverEvent{Type: "auth-error", Error: result.err.Error()})
						return false
					}
					item.problem = result.err.Error()
					continue
				}
				a.dmChanged(*result.response.Conversation, result.response.Revision, true)
				cv := a.dmConversation(id)
				if cv != nil && !cv.Hidden && d.selected == id {
					a.mergeDM([]dmMessage{*result.response.Message})
				} else {
					a.reconcileDMSends(id, []dmMessage{*result.response.Message})
				}
				// ACKs must not jump across a peer message not yet fetched.
				d.dirty = true
			default:
			}
		}
	}
	return true
}
func (a *desktop) visibleDMSends(id string) []*dmOutgoing {
	if cv := a.dmConversation(id); cv == nil || cv.Hidden {
		return nil
	}
	return a.dm.outgoing[id]
}
func (a *desktop) dmOutgoingRow(c *ui.Context, item *dmOutgoing) {
	m := dmMessage{SenderID: a.dm.auth.profile.ID, Kind: item.draft.Kind, Text: item.draft.WireText, ReplyTo: item.draft.ReplyTo}
	// Optimistic rows have no server sequence, timestamp, or reply action.
	row := ui.Row(c.Key(item.draft.ClientID)).Label("待发送私信 "+item.draft.ClientID).TabStop(true).FillWidth().Padding(10, a.mobileSize(24, 16)).Gap(10).AlignItems(ui.Start)
	row.OnShortcut(0, ui.KeyEscape, func() { a.dm.composer.Focus(c) })
	row.Children(func() {
		ui.Box(c).Grow(1)
		width, _ := c.Size()
		maximum := min(float32(560), (width-navigationWidth-328)*.72)
		if a.dmCompact(c) {
			maximum = width - 108
		}
		ui.Column(c).MaxWidth(maximum).MinWidth(0).Gap(6).Children(func() {
			ui.Text(c, a.dm.auth.profile.DisplayName).FontSize(13).FontWeight(600).AlignSelf(ui.End)
			ui.Column(c).Padding(a.mobileSize(10, 9), a.mobileSize(14, 12)).Radius(a.radius(8)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .12)).Children(func() {
				if item.draft.ReplyTo > 0 {
					a.mainDMQuote(c, item.draft.ReplyLabel, item.draft.ReplyTo)
				}
				a.privateMessageBody(c, m, false)
			})
			ui.Row(c).Gap(8).Wrap().Justify(ui.End).AlignItems(ui.Center).Children(func() {
				status := "发送中…"
				if item.job == nil {
					status = item.problem
					if status == "" {
						status = "发送结果未确认，请重试。"
					}
				}
				ui.Text(c, status).FontSize(12).TextColor(a.theme.TextMuted).Wrap().MaxWidth(maximum)
				if item.job == nil {
					ui.Button(c, "重试发送").Label("重试私信 "+item.draft.ClientID).FontSize(13).MinHeight(32).Padding(6, 12).Background(ui.Transparent).Border(0, ui.Transparent).TextColor(a.theme.TextMuted).Disabled(!a.dm.ready || a.dm.mode != "on").OnClick(func() { a.startDMSend(item) })
				}
			})
		})
		a.avatar(c, memberFor(serverUser{ID: m.SenderID, Name: a.dm.auth.profile.DisplayName}), a.mobileSize(34, 28))
	})
}

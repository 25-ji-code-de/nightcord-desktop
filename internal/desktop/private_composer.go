package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) preparePrivateDraft(d *dmDraft) {
	d.Kind, d.WireText = "text", d.Text
	code := strings.TrimSpace(d.Text)
	for _, s := range a.stickers {
		if code == "["+s.code+"]" {
			d.Kind, d.WireText = "sticker", s.category+"/"+s.label
			break
		}
	}
	d.ClientID = randomToken()
}

func (d *dmDraft) wireContent() (string, string) {
	if d.Kind == "" {
		return "text", d.Text
	}
	return d.Kind, d.WireText
}

func (d *dmDraft) payload() map[string]any {
	kind, text := d.wireContent()
	body := map[string]any{"kind": kind, "text": text, "clientMessageId": d.ClientID}
	if d.ReplyTo > 0 {
		body["replyTo"] = d.ReplyTo
	}
	return body
}

func (d *dmDraft) matches(m dmMessage) bool {
	kind, text := d.wireContent()
	return (m.Kind == kind || m.Kind == "" && kind == "text") && m.Text == text && m.ReplyTo == d.ReplyTo
}

func (a *desktop) setPrivateReply(d *dmDraft, m dmMessage, name string) {
	if d.ClientID != "" {
		return
	}
	d.ReplyTo = m.Seq
	if a.panel == "room-chat" && m.Kind != "sticker" {
		m.Text = readableMessage(m.Text)
	}
	d.ReplyLabel = privateQuoteText(name, m)
}

func privateQuoteText(name string, m dmMessage) string {
	text := m.Text
	if m.Kind == "sticker" {
		text = "[贴纸]"
	}
	text = strings.Join(strings.Fields(text), " ")
	chars := []rune(text)
	if len(chars) > 70 {
		text = string(chars[:70]) + "…"
	}
	return name + "：" + text
}

func (a *desktop) privateReplyPreview(c *ui.Context, d *dmDraft, focus func()) {
	if d.ReplyTo == 0 {
		return
	}
	if !a.devFeatures && a.panel == "dm" {
		ui.Row(c).Label("正在回复").FillWidth().Gap(8).Margin(0, 0, 12, 0).Padding(0, 0, 8, 4).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["message-reply"]).Size(16, 16).TextColor(a.theme.TextMuted)
			ui.Text(c, d.ReplyLabel).FontSize(12).SingleLine().Grow(1).MinWidth(0).TextColor(a.theme.TextMuted)
			a.dmIcon(c, "取消回复", "close").OnClick(func() { d.ReplyTo = 0; d.ReplyLabel = ""; focus() })
		})
		return
	}
	ui.Row(c).Label("正在回复").FillWidth().Gap(8).Padding(8, 12).Radius(a.radius(6)).Background(a.colors.sidebar).Transition(hoverMotion(150)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "回复 · "+d.ReplyLabel).FontSize(12).MaxLines(2).Grow(1).MinWidth(0)
		ui.Button(c, "取消回复").Disabled(d.ClientID != "").OnClick(func() { d.ReplyTo = 0; d.ReplyLabel = ""; focus() })
	})
}

func (a *desktop) privateQuote(c *ui.Context, seq int64, messages []dmMessage, name func(string) string, list *ui.ListState, managed bool) {
	if managed && !a.devFeatures {
		scope := &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID}
		preview, _ := a.managedReplyPreview(seq)
		a.replyChip(c, fmt.Sprintf("引用消息 %d", seq), preview, func() {
			if scope.valid(a) {
				a.locatePrivateMessage(seq, true)
			}
		})
		return
	}

	label := fmt.Sprintf("回复较早的消息 #%d", seq)
	found := false
	for _, m := range messages {
		if m.Seq == seq {
			if managed {
				m.Text = readableMessage(m.Text)
			}
			label = privateQuoteText(name(m.SenderID), m)
			found = true
			break
		}
	}
	if !managed && !a.devFeatures {
		a.mainDMQuote(c, label, seq)
		return
	}
	b := ui.ButtonBase(c).Label(fmt.Sprintf("引用消息 %d", seq)).Tooltip(label).FillWidth().Padding(6, 10).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .08)).Radius(a.radius(4))
	if !found {
		label += " · 点击查找"
	}
	var scope *messageRenderScope
	if managed {
		scope = &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID}
	}
	b.OnClick(func() {
		if scope.valid(a) {
			a.locatePrivateMessage(seq, managed)
		}
	})
	b.Children(func() { ui.Text(c, label).FontSize(12).MaxLines(2).TextColor(a.theme.TextMuted) })
}

func (a *desktop) privateDraftSelection(input ui.Element, d *dmDraft, focus *bool) {
	if *focus && d.ClientID == "" {
		input.Focus()
		*focus = false
	}
	if d.caret != nil {
		input.SetTextSelection(*d.caret, *d.caret)
		d.caret = nil
	}
	// TextSelection remains available when the toolbar has keyboard focus.
	d.start, d.end = input.TextSelection()
}

// The main DM picker gets first refusal before completion and plain Enter.
func (a *desktop) privateDraftKey(c *ui.Context, draft *dmDraft, k ui.TextKey, send func()) bool {
	if a.privateCompletionKey(c, draft, k) {
		return true
	}
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	draft.Text = k.Text()
	send()
	return true
}

func (d *dmDraft) resumeEditing() {
	d.ClientID, d.Kind, d.WireText = "", "", ""
}

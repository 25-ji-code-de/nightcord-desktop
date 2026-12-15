package desktop

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) mainDMLog(c *ui.Context, cv *dmConversation) {
	d := &a.dm
	pending := a.visibleDMSends(d.selected)
	d.list.Key = func(i int) any {
		if i < len(d.messages) {
			return d.messages[i].Seq
		}
		return pending[i-len(d.messages)].draft.ClientID
	}
	d.list.FollowAnimation = &privateFollowMotion
	ui.List(c.Key("dm-log-"+d.selected), &d.list, len(d.messages)+len(pending), func(i int) {
		if i >= len(d.messages) {
			a.dmOutgoingRow(c, pending[i-len(d.messages)])
			return
		}
		a.dmHistoryRow(c, cv, i)
	}).Grow(1).MinHeight(0).Padding(16, 0)
}

// Only the development panel blocks replies while a sync job is in flight.
func (a *desktop) dmHistoryRow(c *ui.Context, cv *dmConversation, i int) {
	d := &a.dm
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
		d.ready && (!a.devFeatures || d.job == nil) && d.mode == "on" && cv.State == "accepted" && a.dmDraft().ClientID == "",
		func() { a.setPrivateReply(a.dmDraft(), m, name); d.focusDraft = true },
		func() {
			a.privateQuote(c, m.ReplyTo, d.messages, func(id string) string {
				if id == d.auth.profile.ID {
					return "你"
				}
				return cv.Peer.DisplayName
			}, &d.list, false)
		})
}

func (a *desktop) mainDMComposer(c *ui.Context, cv *dmConversation) {
	d := &a.dm
	draft := a.dmDraft()
	composer := ui.Column(c.Key("dm-composer")).Label("私信输入栏").Padding(a.mobileSize(16, 10), a.mobileSize(24, 12)).Gap(6)
	composer.Children(func() {
		box := ui.Column(c).FillWidth().Padding(a.mobileSize(12, 10), a.mobileSize(12, 8), a.mobileSize(6, 4), a.mobileSize(12, 8)).Radius(a.radius(12)).Background(a.colors.composer)
		if box.FocusWithin() {
			box.InsetShadow(0, 0, 0, 1, alpha(a.theme.Accent, .35))
		}
		box.Children(func() {
			a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
			input := ui.TextArea(c.Key("dm-draft"), &draft.Text).Bind(&d.composer).Label("私信输入框").Placeholder("写一条私信…").Lines(1, 6).MaxHeight(140).MinHeight(25).FillWidth().Padding(0, 4).FontSize(a.mobileSize(15, 16)).LineHeight(1.65).Background(ui.Transparent).Border(0, ui.Transparent).Disabled(draft.ClientID != "").OnTextKey(func(k ui.TextKey) bool {
				if a.dmPickerKey(draft, k) {
					return true
				}
				return a.privateDraftKey(c, draft, k, a.dmSend)
			})
			a.privateDraftSelection(input, draft, &d.focusDraft)
			ui.Row(c).FillWidth().Gap(4).Margin(8, 0, 0, 0).AlignItems(ui.Center).Children(func() {
				for _, kind := range []string{"emoji", "sticker"} {
					label, icon := "选择表情", "emoji"
					if kind == "sticker" {
						label, icon = "选择贴纸", "sticker"
					}
					a.dmIcon(c, label, icon).Disabled(draft.ClientID != "" || !d.ready).OnClick(func() {
						if a.privatePicker.open && a.privatePicker.state.kind == kind {
							a.closePrivatePicker()
							return
						}
						a.privatePicker = privatePickerState{open: true, focus: true, auth: a.pass, source: "dm", id: cv.ID, text: draft.Text, state: completionState{kind: kind}}
						if kind == "sticker" {
							a.loadStickers()
						}
					})
				}
				ui.Box(c).Grow(1)
				count := len(utf16.Encode([]rune(draft.Text)))
				if count >= 200 {
					ui.Text(c, fmt.Sprintf("%d / 256", count)).FontSize(11).TextColor(a.theme.TextMuted)
				}
				label := "发送私信"
				if draft.ClientID != "" {
					label = "重试发送"
				}
				a.dmIcon(c, label, "plane").TextColor(a.theme.Accent).Disabled(!d.ready || strings.TrimSpace(draft.Text) == "" || count > 256).OnClick(a.dmSend)
			})
		})
		if draft.ClientID != "" && d.job == nil {
			a.muted(c, "原消息可能已保存，重试沿用消息编号。")
			ui.Button(c, "保留文字并重新编辑").OnClick(func() { draft.resumeEditing(); d.focusDraft = true })
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
	a.dmMediaPicker(c, composer)
}

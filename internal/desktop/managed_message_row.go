package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Retain the historical fixture; current main uses the shared public message surface.
func (a *desktop) managedMessageRow(c *ui.Context, m managedMessage, canReply bool, reply, quote func()) {
	if !a.devFeatures {
		a.mainManagedMessageRow(c, m, canReply, reply, quote)
		return
	}
	ui.Column(c.Key(m.Seq)).Label(fmt.Sprintf("用户房消息 %d", m.Seq)).FillWidth().Padding(0, a.mobileSize(16, 10)).Children(func() {
		row := ui.Column(c).FillWidth().Padding(12, 0).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(136, 136, 136, .2)).Transition(hoverMotion(180))
		j := &a.managedChat.jump
		if j.highlight == m.Seq && time.Now().Before(j.until) {
			row.Background(alpha(a.theme.Accent, .22))
		}
		row.Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, m.Sender.DisplayName).Label(fmt.Sprintf("消息发送者 %d", m.Seq)).FontSize(16).Bold().MinWidth(0)
				ui.Text(c, time.UnixMilli(m.Timestamp).Local().Format("15:04:05")).FontSize(12).TextColor(alpha(a.theme.Text, .6)).Tooltip(time.UnixMilli(m.Timestamp).Local().Format("2006-01-02 15:04:05"))
			})
			if m.ReplyTo > 0 {
				quote()
			}
			ui.Column(c).FillWidth().Margin(6, 0).Children(func() { a.privateMessageBody(c, m.dmMessage, true) })
			ui.Row(c).Wrap().Gap(8).Children(func() {
				ui.Button(c, fmt.Sprintf("回复 #%d", m.Seq)).Label(fmt.Sprintf("回复用户房消息 %d", m.Seq)).FontSize(13).Disabled(!canReply).OnClick(reply)
				ui.Button(c, "复制").Label(fmt.Sprintf("复制用户房消息 %d", m.Seq)).FontSize(13).OnClick(func() {
					c.Services().WriteClipboard(m.Text)
					c.Toast("已复制消息")
				})
			})
		})
	})
}

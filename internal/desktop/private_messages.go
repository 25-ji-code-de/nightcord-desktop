package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

var privateFollowMotion = ui.Animation{Duration: 160 * time.Millisecond}

func privateMessageGroup(current dmMessage, previous *dmMessage) (newDay, grouped bool) {
	day := time.UnixMilli(current.Timestamp).Local().Format("2006-01-02")
	newDay = previous == nil || time.UnixMilli(previous.Timestamp).Local().Format("2006-01-02") != day
	if previous != nil {
		delta := current.Timestamp - previous.Timestamp
		grouped = !newDay && current.SenderID == previous.SenderID && delta >= 0 && delta < 300000 && current.ReplyTo == 0
	}
	return
}

func (a *desktop) dmMessageRow(c *ui.Context, m dmMessage, previous *dmMessage, name string, own, canReply bool, reply, quote func()) {
	if !a.devFeatures {
		a.mainDMMessageRow(c, m, previous, name, own, canReply, reply, quote)
		return
	}
	newDay, grouped := privateMessageGroup(m, previous)
	label := "私信"
	ui.Column(c.Key(m.Seq)).Label(fmt.Sprintf("%s %d", label, m.Seq)).FillWidth().Children(func() {
		if newDay {
			day := time.UnixMilli(m.Timestamp).Local().Format("2006年1月2日")
			ui.Row(c).Label("消息日期 "+day).FillWidth().Padding(12, 16).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).Height(1).Background(alpha(a.theme.Text, .12))
				ui.Text(c, day).FontSize(11).TextColor(a.theme.TextMuted)
				ui.Box(c).Grow(1).Height(1).Background(alpha(a.theme.Text, .12))
			})
		}
		gap := float32(8)
		if grouped {
			gap = 2
		}
		ui.Row(c).FillWidth().Padding(gap, 16, 2, 16).Gap(10).AlignItems(ui.Start).Children(func() {
			if own {
				ui.Spacer(c)
			}
			avatar := func() {
				size := a.mobileSize(34, 28)
				box := ui.Box(c).Size(size, size).Shrink(0).Tooltip(name + " · " + m.SenderID)
				if !grouped {
					box.Label(fmt.Sprintf("消息头像 %d", m.Seq)).Children(func() { a.avatar(c, memberFor(serverUser{ID: m.SenderID, Name: name}), size) })
				}
			}
			if !own {
				avatar()
			}
			bg := a.colors.sidebar
			if own {
				bg = alpha(a.theme.Accent, .12)
			}
			j := &a.dm.jump
			border := ui.Transparent
			if j.highlight == m.Seq && time.Now().Before(j.until) {
				border = a.theme.Accent
				bg = alpha(a.theme.Accent, .22)
			}
			ui.Column(c).MaxWidth(640).MaxWidthPercent(88).MinWidth(0).Padding(8, 12).Gap(4).Radius(a.radius(10)).Background(bg).Border(1, border).Transition(hoverMotion(180)).Tooltip(time.UnixMilli(m.Timestamp).Local().Format("2006-01-02 15:04:05")).Children(func() {
				actions := func() {
					ui.Button(c, "回复").Label(fmt.Sprintf("回复%s %d", label, m.Seq)).Height(26).FontSize(12).Disabled(!canReply).OnClick(reply)
					ui.Button(c, "复制").Label(fmt.Sprintf("复制%s %d", label, m.Seq)).Height(26).FontSize(12).OnClick(func() { c.Services().WriteClipboard(m.Text); c.Toast("已复制消息") })
				}
				if grouped {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).MinWidth(0).Grow(1).Children(func() { a.privateMessageBody(c, m, false) })
						actions()
					})
					return
				}
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, name).Label(fmt.Sprintf("消息发送者 %d", m.Seq)).Bold().FontSize(13).SingleLine().MinWidth(0).MaxWidth(160)
					ui.Text(c, time.UnixMilli(m.Timestamp).Local().Format("15:04")).Tooltip(time.UnixMilli(m.Timestamp).Local().Format("2006-01-02 15:04:05")).FontSize(11).TextColor(a.theme.TextMuted)
					ui.Spacer(c)
					actions()
				})
				if m.ReplyTo > 0 {
					quote()
				}
				a.privateMessageBody(c, m, false)
			})
			if own {
				avatar()
			} else {
				ui.Spacer(c)
			}
		})
	})
}

func (a *desktop) privateLatestButton(c *ui.Context, list *ui.ListState, count int) {
	if count > 0 && !list.AtEnd() {
		ui.Button(c, "回到最新消息").AlignSelf(ui.Center).Height(28).FontSize(12).OnClick(func() {
			if !a.devFeatures && list == &a.managedChat.list {
				a.managedChat.reading.engaged = true
			}
			list.ScrollToEnd()
		})
	}
}

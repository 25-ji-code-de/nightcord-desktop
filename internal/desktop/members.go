package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) memberPanel(c *ui.Context) {
	ui.Column(c.Key("members")).Label("成员栏").Width(membersWidth).FillHeight().Shrink(0).Background(a.colors.sidebar).Children(func() {
		ui.Row(c).Label("服务器标题栏").DragWindow().Height(48).Shrink(0).Padding(0, 16).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
			ui.Icon(c, icons["nightcord-logotype"]).Size(95.111, 24).Translate(-2, 2)
			ui.Spacer(c)
			ui.Icon(c, icons["chevron-down"]).Size(20, 20)
		})
		if a.mentionPicker {
			a.mentionPanel(c)
		} else {
			a.memberList(c)
		}
		ui.Row(c).Label("账号栏").Height(56).Shrink(0).Padding(0, 8).Gap(4).AlignItems(ui.Center).Background(alpha(a.colors.canvas, .55)).Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Padding(0, 4).Gap(8).AlignItems(ui.Center).Children(func() {
				a.profileAvatar(c, a.members[0], 32)
				ui.Text(c, a.members[0].name).FontSize(14).FontWeight(600)
			})
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(28).Center().Children(func() { ui.Icon(c, icons["camera"]).Size(20, 20).TextColor(a.colors.icon) })
				mic := "mic-off"
				if a.voiceJoined && !a.voiceMuted {
					mic = "mic"
				}
				a.iconButton(c, "account-mic", mic, "打开语音房间", 28, 20).Height(44).Radius(a.radius(2)).OnClick(func() { a.voiceOpen = true })
				a.iconButton(c, "account-profile", "info", "查看个人资料", 32, 20).Height(44).Radius(a.radius(2)).OnClick(func() { a.profile = a.members[0]; a.profileOpen = true })
			})
		})
	})
}

func (a *desktop) memberList(c *ui.Context) {
	ui.Scroll(c.Key("member-list")).Grow(1).MinHeight(0).Padding(12, 8, 0, 8).Children(func() {
		r := float32(1)
		if a.classicMembers {
			r = 6
		}
		ui.ButtonBase(c.Key("channel")).Label("作业频道").Height(40).Shrink(0).Padding(8).Margin(0, 0, 8, 0).Radius(a.radius(r)).Background(a.colors.canvas).OnClick(func() { a.goChat(false) }).Children(func() {
			ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
				logo := ui.Icon(c, icons["channel"]).Size(24, 24)
				if a.classicMembers {
					logo.Margin(0, 10)
				}
				ui.Text(c, "作业").FontSize(15).Grow(1)
				if !a.classicMembers {
					ui.Text(c, "+").FontSize(20)
				}
			})
		})
		if !a.classicMembers {
			a.memberHeading(c, "text", "文字聊天", len(a.members))
		}
		for _, m := range a.visibleOnlineMembers() {
			a.memberRow(c, m, r, true)
		}
		a.memberHeading(c, "speaker", "语音聊天", len(a.voiceState.Members))
		for _, participant := range a.voiceState.Members {
			ui.Row(c.Key("voice-"+participant.MemberID)).Padding(6, 8).Gap(8).AlignItems(ui.Center).Children(func() {
				a.profileAvatar(c, memberFor(participant.User), 28)
				ui.Row(c).Grow(1).MinWidth(0).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, participant.User.Name).FontSize(14).SingleLine().MinWidth(0)
					verifiedBadge(c, participant.User)
				})
				mic := "mic-off"
				if participant.Publishing && participant.Microphone {
					mic = "mic"
				}
				ui.Icon(c, icons[mic]).Size(16, 16).TextColor(a.theme.TextMuted)
			})
		}
		a.memberHeading(c, "offline", "离线", len(a.offlineRoomMembers()))
		for _, m := range a.offlineRoomMembers() {
			a.memberRow(c, m, r, false)
		}
	})
}

func (a *desktop) memberHeading(c *ui.Context, icon, label string, count int) {
	top := float32(16)
	if icon == "offline" {
		top = 12
	}
	ui.Row(c.Key(icon+"-heading")).Margin(top, 0, 4, 8).Height(16).Gap(3.3).AlignItems(ui.Center).Children(func() {
		if a.classicMembers {
			ui.Icon(c, icons["chevron-down"]).Size(8, 12).Rotate(-90)
		} else {
			ui.Icon(c, icons[icon]).Size(16, 16)
		}
		ui.Text(c, label).FontSize(12).TextColor(a.theme.TextMuted)
	})
}

func (a *desktop) memberRow(c *ui.Context, m member, r float32, online bool) {
	height, size := float32(44), float32(32)
	if a.classicMembers {
		height, size = 40, 28
	}
	row := ui.ButtonBase(c.Key(m.id)).Label("成员 "+m.name).Height(height).Shrink(0).Padding(6, 8).Radius(a.radius(r)).Transition(hoverMotion(200)).OnClick(func() { a.profile = m; a.profileOpen = true })
	if row.Hovered() {
		row.Background(a.colors.canvas)
	}
	row.Children(func() {
		ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(size, size).Shrink(0).Children(func() {
				a.profileAvatar(c, m, size)
				status, color := "在线", a.colors.online
				if !online {
					status, color = "离线", a.theme.TextMuted
				}
				ui.Box(c).Label(status).Absolute().Right(-1).Bottom(-1).Size(10, 10).Radius(a.radius(5)).Border(1.5, a.colors.sidebar).Background(color)
			})
			ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m.name).FontSize(14).FontWeight(600).SingleLine().MinWidth(0)
				verifiedBadge(c, m.profile)
			})
		})
	})
}

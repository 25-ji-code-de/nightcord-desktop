package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) memberPanel(c *ui.Context) {
	ui.Column(c.Key("members")).Label("成员栏").Width(membersWidth).MaxWidthPercent(100).MinWidth(0).Shrink(1).FillHeight().Background(a.colors.sidebar).Children(func() {
		headerHeight := float32(48)
		w, h := c.Size()
		if w <= 768 && w > h {
			headerHeight = 41
		}
		header := ui.Row(c).Label("服务器标题栏").DragWindow().Height(headerHeight).Shrink(0).Padding(0, 16).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Transition(hoverMotion(200))
		if header.Hovered() {
			header.Background(alpha(a.theme.SurfaceHover, .5))
		}
		header.Children(func() {
			ui.Icon(c, icons["nightcord-logotype"]).Size(95.111, 24).Translate(-2, 2)
			ui.Spacer(c)
			ui.Icon(c, icons["chevron-down"]).Size(20, 20)
		})
		if a.mentionPicker {
			a.mentionPanel(c)
		} else if !a.devFeatures && a.managedChat.auth != nil {
			a.managedMemberList(c)
		} else {
			a.memberList(c)
		}
		ui.Row(c).Label("账号栏").Height(56).Shrink(0).Padding(0, 8).Gap(4).AlignItems(ui.Center).Background(alpha(a.colors.canvas, .55)).Children(func() {
			profile := ui.ButtonBase(c.Key("account-profile-name")).Label("我的资料").Grow(1).Shrink(1).MinWidth(0).Height(44).Padding(0, 4).Radius(a.radius(2))
			a.memberProfileTrigger(c, profile, a.members[0], "account")
			if profile.Hovered() {
				profile.Background(ui.RGBA(255, 255, 255, .06))
			}
			profile.Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					a.avatar(c, a.members[0], 32)
					ui.Text(c, a.members[0].name).SingleLine().MinWidth(0).FontSize(14).FontWeight(600)
				})
			})
			ui.Row(c).Shrink(0).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Width(28).Center().Children(func() { ui.Icon(c, icons["camera"]).Size(20, 20).TextColor(a.colors.icon) })
				mic := "mic-off"
				if a.voiceJoined && !a.voiceMuted {
					mic = "mic"
				}
				a.voiceTrigger(c, a.iconButton(c, "account-mic", mic, "打开语音房间", 28, 20).Disabled(!a.devFeatures && a.managedChat.auth != nil).Height(44).Radius(a.radius(2)), "account")
				a.iconButton(c, "account-profile", "info", "查看个人资料", a.mobileSize(32, 44), 20).Height(44).Radius(a.radius(2)).OnClick(func() { a.profile = a.members[0]; a.profileOpen = true })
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
		ui.ButtonBase(c.Key("channel")).Label("作业频道").Height(40).Shrink(0).Padding(8).Margin(0, 0, 8, 0).Radius(a.radius(r)).Background(a.colors.canvas).OnClick(func() { a.goChat(true); a.drawerOpen = false; a.composer.Focus(c) }).Children(func() {
			ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
				logo := ui.Icon(c, icons["channel"]).Size(24, 24)
				if a.classicMembers {
					logo.Margin(0, 10)
				}
				ui.Text(c, a.publicRoomName()).FontSize(15).Grow(1).MinWidth(0).SingleLine()
				if !a.classicMembers {
					ui.Box(c).Size(16, 16).Shrink(0).Center().Children(func() {
						ui.Box(c).Size(12.8, 12.8).Radius(6.4).Background(a.theme.Text)
						ui.Box(c).Absolute().Left(4.8).Top(7.4).Size(6.4, 1.2).Background(a.colors.canvas)
						ui.Box(c).Absolute().Left(7.4).Top(4.8).Size(1.2, 6.4).Background(a.colors.canvas)
					})
				}
			})
		})
		if a.devFeatures {
			a.roomNavigation(c)
		}
		if !a.classicMembers {
			a.memberHeading(c, "text", "文字聊天", len(a.members))
		}
		if a.devFeatures {
			a.messageTabs(c)
		}
		voiceIDs := map[string]bool{}
		for _, v := range a.voiceState.Members {
			voiceIDs[v.User.ID] = true
		}
		for _, m := range a.visibleOnlineMembers() {
			if voiceIDs[m.id] {
				continue
			}
			a.memberRow(c, m, r, true)
		}
		a.memberHeading(c, "speaker", "语音聊天", len(a.voiceState.Members))
		for _, participant := range a.voiceState.Members {
			m := memberFor(participant.User)
			for _, known := range a.members {
				if known.id == m.id {
					m = known
					break
				}
			}
			a.memberRow(c, m, r, true)
		}
		a.memberHeading(c, "offline", "离线", len(a.offlineRoomMembers()))
		for _, m := range a.offlineRoomMembers() {
			if voiceIDs[m.id] {
				continue
			}
			a.memberRow(c, m, r, false)
		}
	})
}

func (a *desktop) memberHeading(c *ui.Context, icon, label string, count int) {
	top, height, gap, font := float32(12), float32(20), float32(6), float32(13)
	color := a.theme.Text
	if a.classicMembers {
		top, height, gap, font, color = 16, 17, 3.3, 12, a.theme.TextMuted
	}
	ui.Row(c.Key(icon+"-heading")).Label(label+"分组").Margin(top, 0, 4, 8).Height(height).Gap(gap).AlignItems(ui.Center).TextColor(color).Children(func() {
		if a.classicMembers {
			ui.Icon(c, icons["section-chevron"]).Size(8, 12).Scale(1.08, 1.08)
		} else {
			ui.Icon(c, icons[icon]).Size(16, 16)
		}
		ui.Text(c, label).FontSize(font).LineHeight(height / font)
	})
}

func (a *desktop) memberRow(c *ui.Context, m member, r float32, online bool) {
	height, size := float32(44), float32(32)
	if a.classicMembers {
		height, size = 40, 28
	}
	row := ui.ButtonBase(c.Key(m.id)).Label("成员 "+m.name).Tooltip(m.name).Height(height).Shrink(0).Padding(6, 8).Radius(a.radius(r)).Transition(hoverMotion(200))
	a.memberProfileTrigger(c, row, m, "member:"+m.id)
	surface := a.colors.sidebar
	if row.Hovered() || row.FocusVisible() {
		surface = a.colors.canvas
		row.Background(surface)
	}
	row.TextColor(ui.Hex("#EEEBF4"))
	if !online {
		row.TextColor(ui.Hex("#89829F"))
	}
	row.Children(func() {
		ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
			avatar := ui.Box(c).Size(size, size).Shrink(0)
			avatar.Children(func() {
				face := ui.Box(c).Fill()
				if !online {
					face.Effect(offlineAvatarEffect).Opacity(.45)
				}
				face.Children(func() { a.avatar(c, m, size) })
				if online {
					if m.profile.IsMobile {
						ui.Box(c).Label("移动端在线 "+m.id).Absolute().Right(-1).Bottom(-1).Size(10, 16).Radius(1).Background(ui.Hex("#28283F")).Shadow(0, 0, 0, 1.5, surface).Children(func() { ui.Icon(c, icons["presence-mobile"]).Size(10, 16).TextColor(a.colors.online) })
					} else {
						ui.Box(c).Label("在线").Absolute().Right(-1).Bottom(-1).Size(10, 10).Radius(5).Border(1.5, surface).Background(a.colors.online)
					}
				}
			})
			ui.Row(c).Grow(1).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, m.name).FontSize(14).LineHeight(20.0 / 14).FontWeight(600).SingleLine().MinWidth(0)
				if m.profile.Authenticated {
					badge := ui.Box(c).Shrink(0)
					if !online {
						badge.Opacity(.5)
					}
					badge.Children(func() { verifiedBadge(c, m.profile) })
				}
			})
			for _, v := range a.voiceState.Members {
				if v.User.ID == m.id {
					if !a.classicMembers {
						ui.Icon(c, icons["camera"]).Size(18, 16).TextColor(ui.Hex("#BDB5D0"))
					}
					mic, on := "mic-off", v.Publishing && v.Microphone
					if v.MemberID == a.voiceState.SelfID {
						on = a.voiceState.Microphone
					}
					if on {
						mic = "mic"
					}
					icon := ui.Icon(c, icons[mic]).Label("成员麦克风 "+m.id).Size(14, 16).TextColor(ui.Hex("#BDB5D0"))
					if !on {
						icon.Opacity(.75)
						if a.classicMembers {
							icon.Opacity(.45)
						}
					}
					break
				}
			}
		})
	})
}

// Remember the explicit opener: a pointer click can open the child dialog
// before the modal engine has committed that button as its focus owner.
func (a *desktop) memberProfileTrigger(c *ui.Context, button ui.Element, m member, key string) {
	button.OnClick(func() { a.profile = m; a.profileReturn = key; a.profileOpen = true; a.profileRestore = false })
	if a.profileRestore && a.profileReturn == key {
		button.Focus()
		a.profileReturn = ""
		a.profileRestore = false
	}
}

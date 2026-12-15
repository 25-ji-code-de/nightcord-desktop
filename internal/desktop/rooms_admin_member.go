package desktop

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomAdminMember(c *ui.Context, m managedMember) {
	person := memberFor(m.roomProfile.serverUser())
	status := a.roomMemberStatus(m)
	ui.Row(c.Key(m.ID)).Label("房间成员 "+m.ID).FillWidth().MinHeight(109).Padding(12, 0).Gap(a.mobileSize(16, 12)).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			a.roomMemberProfile(c, m, person)
			if a.mobile {
				ui.Text(c, status).FontSize(12).Margin(0, 0, 0, 56).TextColor(a.theme.TextMuted)
			}
		})
		if !a.mobile {
			ui.Text(c, status).FontSize(12).TextColor(a.theme.TextMuted)
		}
		if a.pass != nil && m.ID == a.pass.profile.ID {
			ui.Text(c, "我").Width(44).FontSize(12).TextAlign(ui.Center).TextColor(a.theme.TextMuted)
			return
		}
		a.roomMemberMenu(c, m, person)
	})
}

func (a *desktop) roomMemberStatus(m managedMember) string {
	if m.Status == "banned" {
		return "已禁止加入"
	}
	status := "成员"
	if m.ID == a.rooms.current.OwnerID {
		status = "房主"
	}
	if slices.Contains(a.managedChat.online, m.ID) {
		return status + " · 在线"
	}
	return status + " · 离线"
}

func (a *desktop) roomMemberProfile(c *ui.Context, m managedMember, person member) {
	b := ui.ButtonBase(c).Label("查看 " + m.DisplayName + " 的资料").FillWidth().Padding(4).Radius(a.radius(6)).OnClick(func() { a.showProfile(person, false) })
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .04))
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			a.avatar(c, person, 40)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, m.DisplayName).FontSize(14).FontWeight(500).Wrap()
				name := m.ID
				if m.Username != "" {
					name = "@" + m.Username
				}
				ui.Text(c, name).FontSize(12).TextColor(a.theme.TextMuted).Wrap()
			})
		})
	})
}

func (a *desktop) roomMemberMenu(c *ui.Context, m managedMember, person member) {
	r := &a.rooms
	trigger := a.iconButton(c, "room-member-"+m.ID, "more", m.DisplayName+" 的成员操作", 44, 20).OnClick(func() {
		if r.admin.memberMenu == m.ID {
			r.admin.memberMenu = ""
		} else {
			r.admin.memberMenu = m.ID
		}
	})
	if r.admin.focusMember == m.ID {
		trigger.Focus(ui.FocusOptions{PreventScroll: true})
	}
	open := r.admin.memberMenu == m.ID
	ui.PopoverBase(c, trigger, &open, func(panel ui.Element) {
		available := positionRoomMemberMenu(c, panel, trigger)
		panel.Label("成员操作菜单").Width(180).Padding(6).Radius(a.radius(8)).Background(a.roomPanelColor()).Border(1, alpha(a.theme.Text, .2)).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
			ui.Scroll(c).MaxHeight(max(float32(44), min(float32(320), available)-14)).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					a.roomMemberOptions(c, m, person)
				})
			})
		})
	})
	if !open && r.admin.memberMenu == m.ID {
		r.admin.memberMenu = ""
		trigger.Focus(ui.FocusOptions{PreventScroll: true})
	}
}

func positionRoomMemberMenu(c *ui.Context, panel, trigger ui.Element) float32 {
	_, height := c.Size()
	anchor := trigger.Bounds()
	below, above := height-anchor.Y-anchor.H-12, anchor.Y-chatHeaderHeight(c)-12
	available := below
	panel.AttachTo(trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Top(4)
	if below < 300 && above > below {
		available = above
		panel.AttachTo(trigger, ui.AnchorTopRight, ui.AnchorBottomRight).Top(0).Bottom(4)
	}
	return available
}

func (a *desktop) roomMemberOptions(c *ui.Context, m managedMember, person member) {
	r := &a.rooms
	option := func(label string, disabled, danger bool, action func()) {
		b := a.roomButton(c, label, false).Label(m.DisplayName + "：" + label).FillWidth().TextAlign(ui.Start).MinHeight(44).Shrink(0).Background(ui.Transparent).Disabled(disabled).OnClick(func() { r.admin.memberMenu = ""; action() })
		if b.Hovered() {
			b.Background(alpha(a.theme.Text, .08))
		}
		if danger {
			b.TextColor(mix(a.theme.Text, ui.Hex("#E57373"), .45))
		}
	}
	busy := r.job != nil
	if m.Status == "active" {
		if r.current.Status == "active" && r.config.Mode == "on" {
			option("提及", busy, false, func() {
				a.openManagedChat(*r.current)
				draft := a.managedDraft()
				if draft.ClientID == "" {
					draft.Text += mentionToken(person) + " "
					a.managedChat.focusDraft = true
				}
			})
		}
		option("发私信", busy || a.dmMode() != "on", false, func() { a.createDMFrom(person, r.current.ID, "managed") })
		a.followMemberIn(c, person, a.alertScopeFor("room-chat", r.current.ID))
	}
	if r.role == "owner" && r.config.Mode == "on" && m.ID != r.current.OwnerID {
		actions := [][2]string{{"remove", "移出房间"}, {"ban", "禁止加入"}, {"transfer", "转让房主"}}
		if m.Status == "banned" {
			actions = [][2]string{{"unban", "解除禁止"}}
		}
		for _, action := range actions {
			option(action[1], busy || action[0] == "transfer" && r.current.Status != "active", action[0] == "remove" || action[0] == "ban", func() { a.askRoomAction(action[0], m.ID, m.DisplayName, action[1]) })
		}
	}
}

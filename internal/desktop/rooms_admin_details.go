package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomSection(c *ui.Context, title, description string, body func()) {
	ui.Column(c.Key("room-section-" + title)).Label(title + "分区").FillWidth().Gap(16).Children(func() {
		ui.Column(c).Gap(6).Children(func() {
			ui.Text(c, title).FontSize(15).FontWeight(600).LineHeight(1.5)
			if description != "" {
				ui.Text(c, description).FontSize(13).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
			}
		})
		body()
	})
}

func (a *desktop) roomDetails(c *ui.Context) {
	r := &a.rooms
	room := r.current
	if room == nil {
		return
	}
	a.roomSummary(c, room)
	a.roomFacts(c, room)
	if r.screen == "preview" {
		a.roomButton(c, "确认使用邀请加入", true).Disabled(r.job != nil || r.config.Mode != "on").OnClick(func() { a.roomsDo("accept", room.ID, map[string]string{"secret": r.previewSecret}) })
		return
	}
	if r.role == "" {
		a.roomButton(c, "加入此房间", true).Disabled(r.job != nil || r.config.Mode != "on" || room.JoinPolicy != "open" || room.Status != "active").OnClick(func() { a.roomsDo("join", room.ID, map[string]any{}) })
		return
	}
	if room.Status == "active" {
		description := "已登录用户可通过此链接加入房间。"
		if room.JoinPolicy == "invite" {
			description = "房间链接仅供已有成员访问。邀请新成员需由房主生成邀请链接。"
		}
		a.roomSection(c, "分享房间", description, func() { a.roomShare(c, accountOrigin+"/?room="+room.ID) })
	}
	a.roomManagementLinks(c, room)
	if r.role == "member" {
		a.roomSection(c, "退出房间", "退出后将无法查看消息，重新加入需满足房间的加入条件。", func() {
			a.roomDangerButton(c, "退出房间").Disabled(r.job != nil).OnClick(func() {
				r.confirm = &roomConfirmation{Room: room.ID, Action: "leave", Name: room.Name, Title: "退出房间"}
			})
		})
	}
}

func (a *desktop) roomSummary(c *ui.Context, room *managedRoom) {
	ui.Row(c).FillWidth().Gap(a.mobileSize(20, 16)).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Size(a.mobileSize(64, 52), a.mobileSize(64, 52)).Shrink(0).Radius(a.radius(12)).Border(1, alpha(a.theme.Text, .12)).Background(a.colors.sidebar).Center().Children(func() { ui.Icon(c, icons["channel"]).Size(32, 32) })
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
			if a.rooms.role != "" {
				ui.Text(c, "已加入").AlignSelf(ui.Start).FontSize(12).LineHeight(1.5).Padding(2, 6).Border(1, alpha(a.theme.Text, .14)).Radius(a.radius(3)).TextColor(a.theme.TextMuted)
			}
			ui.Text(c, room.Name).FontSize(a.mobileSize(24, 20)).FontWeight(600).LineHeight(1.4).Wrap()
			description := room.Description
			if description == "" {
				description = "暂无房间简介。"
			}
			ui.Text(c, description).FontSize(14).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
		})
	})
}

func (room *managedRoom) facts(membership string) [][2]string {
	mode := "仅限邀请"
	if room.Discoverability == "listed" {
		mode = "公开展示"
	} else if room.JoinPolicy == "open" {
		mode = "链接加入"
	}
	policy := map[string]string{"online": "不允许隐藏状态", "offline": "允许显示为离线"}[room.VisibilityPolicy]
	if policy == "" {
		policy = "允许完全隐藏"
	}
	role := "尚未加入"
	if membership == "owner" {
		role = "房主"
	} else if membership != "" {
		role = "成员"
	}
	status := "正常"
	if room.Status == "archived" {
		status = "已归档 · 仅可阅读"
	}
	return [][2]string{{"加入方式", mode}, {"成员显示规则", policy}, {"当前身份", role}, {"房间状态", status}}
}

func (a *desktop) roomFacts(c *ui.Context, room *managedRoom) {
	ui.Column(c).FillWidth().Padding(18, 0).Gap(14).BorderWidth(1, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		facts := room.facts(a.rooms.role)
		for start := 0; start < len(facts); {
			count := 1
			if !a.mobile {
				count = min(3, len(facts)-start)
			}
			ui.Row(c).FillWidth().Gap(20).Children(func() {
				for _, fact := range facts[start : start+count] {
					b := ui.Column(c).Grow(1).MinWidth(0).Gap(8)
					if a.mobile {
						b.Row().Justify(ui.SpaceBetween)
					}
					b.Children(func() {
						ui.Text(c, fact[0]).FontSize(12).TextColor(a.theme.TextMuted)
						ui.Text(c, fact[1]).FontSize(14).Wrap()
					})
				}
			})
			start += count
		}
	})
}

func (a *desktop) roomManagementLinks(c *ui.Context, room *managedRoom) {
	r := &a.rooms
	title := "房间成员"
	if r.role == "owner" {
		title = "房间管理"
	}
	a.roomSection(c, title, "", func() {
		ui.Column(c).FillWidth().BorderWidth(1, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
			title, copy := "查看成员", "查看成员资料，提及成员或发送私信"
			if r.role == "owner" {
				title, copy = "成员管理", "查看成员资料、管理加入权限与房主身份"
			}
			a.roomAdminLink(c, title, copy, "at", func() {
				a.roomAdminPage("members")
				r.members = nil
				r.memberCursor = ""
				a.roomsDo("members", room.ID, nil)
			})
			if r.role == "owner" {
				a.roomAdminLink(c, "邀请管理", "生成邀请链接，查看使用情况或撤销邀请", "plane", func() { a.roomAdminPage("invites"); r.invites = nil; a.roomsDo("invites", room.ID, nil) })
				a.roomAdminLink(c, "房间设置", "编辑房间资料、加入方式、成员显示规则与归档房间", "gear", func() { a.roomAdminPage("settings") })
			}
		})
	})
}

func (a *desktop) roomShare(c *ui.Context, value string) {
	row := ui.Row(c.Key("room-share")).FillWidth().Gap(8)
	if a.mobile {
		row.Column().AlignItems(ui.Start)
	}
	row.Children(func() {
		input := ui.TextInput(c, &value).Label("房间链接").ReadOnly(true).MinWidth(0).FillWidth().MinHeight(44).FontSize(13).Padding(10, 12).Background(a.colors.composer)
		if a.rooms.screen == "invites" && a.rooms.admin.focusInvite {
			input.Focus().SetTextSelection(0, len(value))
			a.rooms.admin.focusInvite = false
		}
		a.roomButton(c, "复制链接", false).MinHeight(44).OnClick(func() { c.Services().WriteClipboard(value); a.rooms.notice = "链接已复制。" })
	})
}

func (a *desktop) roomAdminLink(c *ui.Context, title, description, icon string, action func()) {
	b := ui.ButtonBase(c.Key(title)).Label(title).FillWidth().Padding(a.mobileSize(18, 16), 8).Radius(a.radius(6)).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .08)).Disabled(a.rooms.job != nil).Transition(hoverMotion(150)).OnClick(action)
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .05))
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(a.mobileSize(16, 12)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons[icon]).Size(20, 20).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(14).FontWeight(500)
				ui.Text(c, description).FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
			})
			ui.Icon(c, icons["format-chevron-right"]).Size(16, 16).Shrink(0)
		})
	})
}

func (a *desktop) roomArchiveSection(c *ui.Context) {
	r := &a.rooms
	description := "归档后停止加入和发送消息，现有成员仍可阅读历史。此操作无法撤销。"
	if r.current.Status == "archived" {
		description = "此房间已归档。现有成员可继续查看历史消息，无法发送消息或邀请新成员。"
	}
	ui.Column(c).FillWidth().Padding(24, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		a.roomSection(c, "归档房间", description, func() {
			a.roomDangerButton(c, "归档房间").Disabled(r.job != nil || r.config.Mode != "on" || r.current.Status != "active").OnClick(func() {
				action := func() { a.askRoomAction("archive", "", r.current.Name, "归档房间") }
				if !a.guardRoomNavigation(action) {
					action()
				}
			})
		})
	})
}

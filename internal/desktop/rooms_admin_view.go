package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomDiscardDialog(c *ui.Context) {
	r := &a.rooms
	if r.admin.leave == nil {
		return
	}
	if a.panel != "rooms" || r.auth != a.pass {
		r.admin.leave = nil
		return
	}
	open := true
	a.dialog(c, "room-discard", &open, func(backdrop, panel ui.Element) {
		w, h := c.Size()
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		panel.Width(min(float32(420), w-38)).MaxHeight(h-32).Padding(a.mobileSize(28, 24)).Radius(a.radius(8)).Background(a.roomPanelColor()).Border(1, alpha(a.theme.Text, .18)).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, .5)).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				ui.Text(c, "放弃未保存的修改？").FontSize(20).FontWeight(600).LineHeight(1.4).Wrap()
				ui.Text(c, "离开后，本次修改将不会保存。").FontSize(14).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
				ui.Row(c).Gap(12).Margin(12, 0, 0, 0).Justify(ui.End).Children(func() {
					a.roomButton(c, "取消", false).MinHeight(44).OnClick(func() { r.admin.leave = nil })
					a.roomButton(c, "放弃修改", true).MinHeight(44).OnClick(func() {
						next := r.admin.leave
						r.admin.leave = nil
						r.form = r.admin.saved
						r.admin.bypass = true
						next()
						a.rooms.admin.bypass = false
						open = false
					})
				})
			})
		})
	})
	if !open {
		r.admin.leave = nil
	}
}

func (a *desktop) roomAdminHeader(c *ui.Context, title string) {
	r := &a.rooms
	parent := "房间信息"
	if r.screen == "create" || r.screen == "preview" {
		parent = "返回大厅"
	} else if r.screen == "detail" {
		parent = "返回聊天"
	}
	ui.Row(c).Label("房间管理标题栏").Height(chatHeaderHeight(c)).Shrink(0).DragWindow().Padding(0, a.mobileSize(24, 12)).Gap(a.mobileSize(12, 8)).AlignItems(ui.Center).Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
		a.iconButton(c, "room-admin-menu", "menu", "切换成员列表", a.mobileSize(36, 44), 22).Bind(&a.drawerToggle).OnClick(func() { a.drawerOpen = true })
		if !a.mobile {
			ui.Icon(c, icons["rooms"]).Size(20, 20).TextColor(a.colors.icon)
		}
		heading := ui.Text(c, title).Label("房间管理标题").TabStop(false).FontSize(a.mobileSize(16, 15)).FontWeight(600).MinWidth(0).SingleLine()
		if r.admin.focusTitle {
			heading.Focus(ui.FocusOptions{PreventScroll: true})
			r.admin.focusTitle = false
		}
		if !a.mobile && r.current != nil && r.screen != "create" {
			ui.Text(c, r.current.Name).FontSize(12).TextColor(a.theme.TextMuted).MinWidth(0).SingleLine()
		}
		ui.Box(c).Grow(1)
		ui.ButtonBase(c).Label(parent).Padding(8, 4).MinHeight(a.mobileSize(36, 44)).OnClick(a.roomAdminBack).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["format-chevron-left"]).Size(16, 16).TextColor(a.theme.TextMuted)
				ui.Text(c, parent).FontSize(13).TextColor(a.theme.TextMuted)
			})
		})
		a.windowButtons(c)
	})
}

func (a *desktop) mainRoomAdmin(c *ui.Context) {
	a.ensureRoomAdmin()
	r := &a.rooms
	if (r.screen == "settings" || r.screen == "invites") && (r.current == nil || r.role != "owner") {
		r.admin = roomAdminState{}
		r.screen = "detail"
		if r.current != nil {
			r.form = settingsForRoom(*r.current)
		}
		a.ensureRoomAdmin()
	}
	title, description := "房间信息", "查看房间资料、成员和加入方式。"
	switch r.screen {
	case "create":
		title, description = "创建房间", "填写房间资料，并选择成员加入的方式。"
	case "settings":
		title, description = "房间设置", "修改房间资料与加入方式，保存后生效。"
	case "members":
		title, description = "成员管理", "查看成员资料，或通过成员操作管理加入权限。"
		if r.role != "owner" {
			title, description = "房间成员", "查看成员资料，提及成员或发送私信。"
		}
	case "invites":
		title, description = "邀请管理", "创建邀请链接，并管理有效期和可加入人数。"
	case "preview":
		title, description = "房间邀请", "确认房间资料后加入。"
	}
	form := r.screen == "create" || r.screen == "settings"
	_, height := c.Size()
	sticky := form && height > 500
	ui.Column(c.Key("room-admin-" + r.screen)).Label("用户房管理").Grow(1).MinWidth(0).FillHeight().Children(func() {
		a.roomAdminHeader(c, title)
		ui.Scroll(c).Label("房间管理内容").TrackScroll(&r.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(824).AlignSelf(ui.Center).Padding(a.mobileSize(32, 24), a.mobileSize(32, 20), a.mobileSize(40, 28), a.mobileSize(32, 20)).Gap(a.mobileSize(28, 24)).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					if a.mobile && r.current != nil && r.screen != "detail" && r.screen != "create" {
						ui.Text(c, r.current.Name).FontSize(12).TextColor(a.theme.TextMuted)
					}
					ui.Text(c, title).FontSize(22).FontWeight(600).LineHeight(1.4).Wrap()
					ui.Text(c, description).FontSize(a.mobileSize(14, 13)).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
				})
				if !form {
					a.roomAdminFeedback(c)
				}
				if a.pass == nil {
					a.empty(c, "登录后管理用户房", "使用 SEKAI Pass 创建房间或加入已有房间。")
					return
				}
				if r.config.Mode != "on" && r.config.Mode != "read-only" {
					a.empty(c, "用户房尚未开放", "当前服务器未启用用户房。")
					return
				}
				a.roomActionConfirmation(c)
				switch r.screen {
				case "create", "settings":
					a.roomsSettings(c, r.job != nil || r.config.Mode != "on" || r.creation != nil || r.current != nil && r.screen == "settings" && r.current.Status != "active")
					if !sticky {
						a.roomSavebar(c)
					}
					if r.screen == "settings" && r.current != nil {
						a.roomArchiveSection(c)
					}
				case "detail", "preview":
					a.roomDetails(c)
				case "members":
					a.roomAdminMembers(c)
				case "invites":
					a.roomAdminInvites(c)
				}
			})
		})
		if sticky {
			ui.Column(c).FillWidth().MaxWidth(824).AlignSelf(ui.Center).Padding(0, a.mobileSize(32, 20)).Children(func() { a.roomSavebar(c) })
		}
	})
}

func (a *desktop) roomAdminFeedback(c *ui.Context) {
	defer func() {
		r := &a.rooms
		if r.problem != "" && r.admin.loadAction != "" && r.current != nil && r.job == nil {
			a.roomButton(c, "重新加载", false).OnClick(func() { a.roomsDo(r.admin.loadAction, r.current.ID, nil) })
		}
	}()
	r := &a.rooms
	text := r.notice
	if r.job != nil {
		text = "正在处理，请稍候。"
	} else if r.syncing {
		text = "目录或成员信息仍在同步，请稍后重新读取。"
	} else if r.config.Mode == "read-only" {
		text = "当前为只读模式，暂时无法修改设置。"
	}
	if r.problem != "" {
		text = r.problem
	}
	if text != "" {
		feedback := ui.Text(c, text).Label("房间操作反馈").Role(ui.RoleStatus).FillWidth().FontSize(13).LineHeight(1.7).Padding(10, 12).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.colors.sidebar, .6)).Wrap()
		if r.problem != "" {
			feedback.Role(ui.RoleAlert).BorderColor(ui.Hex("#E57373"))
		}
	}
}

func (a *desktop) roomSavebar(c *ui.Context) {
	r := &a.rooms
	create := r.screen == "create"
	ui.Column(c).Label("房间保存栏").FillWidth().Padding(14, 0).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .12)).Background(a.colors.canvas).Children(func() {
		a.roomAdminFeedback(c)
		row := ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center)
		if a.mobile {
			row.Column().AlignItems(ui.Stretch)
		}
		row.Children(func() {
			note := "尚未修改"
			if r.admin.savedNotice {
				note = "所有修改已保存"
			}
			if a.roomFormDirty() {
				note = "有未保存的修改"
			}
			if create {
				note = "创建后可邀请成员加入。"
			}
			if create && r.creation != nil {
				note = "创建尚未确认，请重试。成功后可修改房间资料。"
			}
			n := ui.Text(c, note).FontSize(12).TextColor(a.theme.TextMuted).Wrap()
			if !a.mobile {
				n.Grow(1)
			}
			ui.Row(c).Gap(8).Children(func() {
				cancel := a.roomButton(c, "取消", false).MinHeight(44).Disabled(r.job != nil).OnClick(a.roomAdminBack)
				label := "保存设置"
				if create {
					label = "创建房间"
					if r.creation != nil {
						label = "重试创建"
					}
				}
				save := a.roomButton(c, label, true).MinHeight(44).Disabled(r.job != nil || r.config.Mode != "on" || create && !r.config.Create || !create && (!a.roomFormDirty() || r.current == nil || r.current.Status != "active")).OnClick(func() {
					if create {
						a.roomsCreate()
						return
					}
					if err := validateRoomSettings(r.form); err != nil {
						r.problem = err.Error()
						return
					}
					a.roomsDo("update", r.current.ID, r.form)
				})
				if create {
					save.Label("确认创建房间")
					if r.creation != nil {
						save.Label("重试创建房间")
					}
				}
				if a.mobile {
					cancel.Grow(1)
					save.Grow(1)
				}
			})
		})
	})
}

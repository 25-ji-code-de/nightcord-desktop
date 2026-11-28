package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type roomAdminState struct {
	memberQuery, memberMenu string
	focusMember             string
	loadAction              string
	banned                  bool
	page, room              string
	saved                   roomSettings
	savedNotice             bool
	leave                   func()
	bypass                  bool
	focusTitle              bool
	focusInvite             bool
}

func (a *desktop) roomPanelColor() ui.Color {
	if a.paletteName == "plum-orchid" {
		return ui.Hex("#261D33")
	}
	return a.settingsPanelColor()
}

func normalizedRoomForm(f roomSettings) roomSettings {
	f.Name = strings.TrimSpace(f.Name)
	if f.VisibilityPolicy == "" {
		f.VisibilityPolicy = "hidden"
	}
	return f
}
func (a *desktop) roomFormDirty() bool {
	r := &a.rooms
	return !a.devFeatures && a.panel == "rooms" && (r.screen == "create" || r.screen == "settings") && normalizedRoomForm(r.form) != normalizedRoomForm(r.admin.saved)
}

// Run navigation only after the current form's owner has confirmed discarding it.
// The closure lives in roomsState, so logout/revocation discards it with that scope.
func (a *desktop) guardRoomNavigation(action func()) bool {
	r := &a.rooms
	if a.devFeatures || a.panel != "rooms" || r.admin.bypass {
		return false
	}
	if r.job != nil && (r.job.action == "directory" || r.screen != "list" && r.screen != "") {
		if roomReadAction(r.job.action) {
			// Loads do not lock navigation. Dropping this job also prevents its
			// late result from restoring a page the user has already left.
			r.job.cancel()
			r.job = nil
		} else {
			r.notice = "正在处理，请稍候。"
			return true
		}
	}
	if !a.roomFormDirty() {
		if a.roomDestination != nil || r.enterID != "" {
			r.joinSecret, r.previewSecret, r.joinID, r.enterID = "", "", "", ""
		}
		a.roomDestination = nil
		r.generatedSecret, r.generatedInviteID = "", ""
		r.admin.memberMenu = ""
		return false
	}
	r.admin.leave = action
	return true
}
func (a *desktop) roomAdminPage(page string) {
	r := &a.rooms
	if a.guardRoomNavigation(func() { a.roomAdminPage(page) }) {
		return
	}
	r.screen = page
	r.scroll = ui.ScrollState{}
	r.generatedSecret, r.generatedInviteID = "", ""
	r.problem, r.notice = "", ""
	r.admin.page = ""
	if page == "settings" && r.current != nil {
		r.form = settingsForRoom(*r.current)
	}
	a.ensureRoomAdmin()
}
func (a *desktop) ensureRoomAdmin() {
	r := &a.rooms
	id := ""
	if r.current != nil {
		id = r.current.ID
	}
	if r.admin.page == r.screen && r.admin.room == id {
		return
	}
	r.admin = roomAdminState{page: r.screen, room: id, saved: r.form, focusTitle: true}
	r.scroll = ui.ScrollState{}
}
func (a *desktop) roomAdminBack() {
	if a.guardRoomNavigation(a.roomAdminBack) {
		return
	}
	switch a.rooms.screen {
	case "create", "preview", "entry":
		a.openRoomLobby()
	case "detail":
		if a.rooms.current != nil && a.rooms.role != "" {
			a.openManagedChat(*a.rooms.current)
		} else {
			a.openRoomLobby()
		}
	default:
		a.roomAdminPage("detail")
	}
}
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
	ui.Row(c).FillWidth().Gap(a.mobileSize(20, 16)).AlignItems(ui.Start).Children(func() {
		ui.Box(c).Size(a.mobileSize(64, 52), a.mobileSize(64, 52)).Shrink(0).Radius(a.radius(12)).Border(1, alpha(a.theme.Text, .12)).Background(a.colors.sidebar).Center().Children(func() { ui.Icon(c, icons["channel"]).Size(32, 32) })
		ui.Column(c).Grow(1).MinWidth(0).Gap(10).Children(func() {
			if r.role != "" {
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
	if r.role == "owner" {
		role = "房主"
	} else if r.role != "" {
		role = "成员"
	}
	status := "正常"
	if room.Status == "archived" {
		status = "已归档 · 仅可阅读"
	}
	ui.Column(c).FillWidth().Padding(18, 0).Gap(14).BorderWidth(1, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		facts := [][2]string{{"加入方式", mode}, {"成员显示规则", policy}, {"当前身份", role}, {"房间状态", status}}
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
	if r.role == "member" {
		a.roomSection(c, "退出房间", "退出后将无法查看消息，重新加入需满足房间的加入条件。", func() {
			a.roomDangerButton(c, "退出房间").Disabled(r.job != nil).OnClick(func() {
				r.confirm = &roomConfirmation{Room: room.ID, Action: "leave", Name: room.Name, Title: "退出房间"}
			})
		})
	}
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

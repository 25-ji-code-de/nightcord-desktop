package desktop

import (
	"fmt"
	"net/url"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomsSettings(c *ui.Context, disabled bool) {
	if !a.devFeatures {
		a.mainRoomSettings(c, disabled)
		return
	}
	r := &a.rooms
	ui.Text(c, "房间名称").FontSize(12)
	ui.TextInput(c, &r.form.Name).Label("用户房名称").FillWidth().Disabled(disabled)
	ui.Text(c, "简介").FontSize(12)
	ui.TextArea(c, &r.form.Description).Label("用户房简介").Lines(2, 3).MaxHeight(80).FillWidth().Disabled(disabled)
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for _, m := range []struct{ label, discovery, join string }{{"公开大厅", "listed", "open"}, {"链接加入", "unlisted", "open"}, {"仅限邀请", "unlisted", "invite"}} {
			selected := r.form.Discoverability == m.discovery && r.form.JoinPolicy == m.join
			ui.Button(c, m.label).Selected(selected).Disabled(disabled).OnClick(func() { r.form.Discoverability = m.discovery; r.form.JoinPolicy = m.join })
		}
	})
	a.muted(c, "公开大厅可被发现并自由加入；链接加入不展示在大厅；仅限邀请需要有效邀请。")
	ui.Text(c, "成员显示规则").FontSize(14).FontWeight(600).Margin(16, 0, 0, 0)
	ui.Column(c).Gap(8).Children(func() {
		for _, o := range [][2]string{{"online", "不允许隐藏状态"}, {"offline", "允许显示为离线"}, {"hidden", "允许完全隐藏"}} {
			selected := r.form.VisibilityPolicy == o[0] || r.form.VisibilityPolicy == "" && o[0] == "hidden"
			ui.Button(c, o[1]).Selected(selected).Disabled(disabled).OnClick(func() { r.form.VisibilityPolicy = o[0] })
		}
	})
	a.muted(c, "收紧规则后，不符合规则的成员需自行确认新的显示状态；不会自动将其公开。")

}

func (a *desktop) roomsPanel(c *ui.Context) {
	r := &a.rooms
	switch {
	case a.devFeatures:
		a.devRoomsPanel(c)
	case r.screen == "entry" || a.pass == nil && r.screen == "create" || r.enterID != "" && r.role == "":
		a.roomEntryView(c)
	case r.screen != "" && r.screen != "list":
		a.mainRoomAdmin(c)
	default:
		a.roomDirectory(c)
	}
}

func (a *desktop) devRoomsPanel(c *ui.Context) {
	r := &a.rooms
	ui.Column(c.Key(fmt.Sprintf("rooms-%d", a.roomsEpoch))).Label("用户房管理").Grow(1).MinWidth(0).FillHeight().Children(func() {
		a.accountPanelHeader(c, "用户房", "返回聊天", func() { a.goChat(false) })
		ui.Scroll(c).TrackScroll(&r.scroll).Grow(1).MinHeight(0).Padding(20).Gap(12).Children(func() {
			if a.pass == nil {
				a.empty(c, "登录后管理用户房", "使用 SEKAI Pass 创建房间或加入已有房间。")
				ui.Button(c, "登录 SEKAI Pass").OnClick(a.openConnection)
				return
			}
			busy := r.job != nil
			if busy {
				ui.Text(c, "正在请求服务器…").FontSize(12)
				if r.config.Mode == "" {
					return
				}
			}
			if r.problem != "" {
				ui.Text(c, r.problem).Label("用户房错误").Wrap().Selectable()
			}
			if r.notice != "" {
				ui.Text(c, r.notice).Wrap()
			}
			if r.syncing {
				ui.Text(c, "目录或成员信息仍在同步，请稍后重新读取；尚不能视为同步完成。").Label("用户房同步中").Wrap()
			}
			if r.config.Mode != "on" && r.config.Mode != "read-only" {
				a.empty(c, "用户房尚未开放", "当前服务器未启用用户房。可返回官方频道继续聊天。")
				ui.Button(c, "重新检查用户房").Disabled(busy).OnClick(func() { a.roomsDo("list", "", nil) })
				return
			}
			if r.config.Mode == "read-only" {
				a.muted(c, "服务器处于只读模式，创建、加入和修改暂不可用。")
			}
			a.muted(c, "已加入的房间可进入聊天；支持文字收发与历史。")
			write := !busy && r.config.Mode == "on"
			if r.screen != "list" {
				ui.Button(c, "返回房间列表").Disabled(busy).OnClick(func() {
					a.closeManagedChat()
					r.current = nil
					r.generatedSecret, r.generatedInviteID = "", ""
					r.previewSecret = ""
					r.joinSecret = ""
					a.roomsEpoch++
					a.roomsDo("list", "", nil)
				})
			}
			a.roomActionConfirmation(c)
			switch r.screen {
			case "create":
				a.devRoomCreate(c, busy, write)
			case "detail", "preview", "members", "invites":
				a.devRoomDetail(c, busy, write)
			default:
				a.devRoomList(c, busy, write)
			}
		})
	})
}

func (a *desktop) devRoomCreate(c *ui.Context, busy, write bool) {
	r := &a.rooms
	ui.Text(c, "创建用户房").FontSize(20).Bold()
	a.roomsSettings(c, !write || r.creation != nil)
	label := "确认创建"
	if r.creation != nil {
		label = "沿用原编号重试创建"
		a.muted(c, "请求可能已成功。重试保持原参数和编号，避免重复占用房间额度。")
	}
	ui.PrimaryButton(c, label).Disabled(!write || !r.config.Create).OnClick(a.roomsCreate)
	if r.creation != nil {
		ui.Button(c, "保留资料并开始新请求").Disabled(busy).OnClick(func() { r.creation = nil; r.notice = "原房间可能已创建；请先查看我的房间再新建。" })
	}
}

func (a *desktop) devRoomDetail(c *ui.Context, busy, write bool) {
	r := &a.rooms
	room := r.current
	if room == nil {
		return
	}
	ui.Text(c, room.Name).FontSize(20).Bold()
	ui.Text(c, room.Description).Wrap()
	ui.Text(c, room.ID).FontSize(12).Selectable()
	ui.Row(c).Gap(8).Wrap().Children(func() {
		ui.Button(c, "复制房间 ID").OnClick(func() { c.Services().WriteClipboard(room.ID) })
		ui.Text(c, map[string]string{"owner": "房主", "member": "成员", "": "尚未加入"}[r.role]+" · "+map[string]string{"active": "开放中", "archived": "已归档"}[room.Status]).FontSize(12)
		ui.Button(c, "重新读取资料").Disabled(busy).OnClick(func() { r.generatedSecret, r.generatedInviteID = "", ""; a.roomsDo("get", room.ID, nil) })
	})
	if r.screen == "preview" {
		ui.PrimaryButton(c, "确认使用邀请加入").Disabled(!write).OnClick(func() { a.roomsDo("accept", room.ID, map[string]string{"secret": r.previewSecret}) })
		return
	}
	if r.role == "" {
		ui.PrimaryButton(c, "加入此房间").Disabled(!write || room.JoinPolicy != "open" || room.Status != "active").OnClick(func() { a.roomsDo("join", room.ID, map[string]any{}) })
		return
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		ui.Button(c, "查看正式成员").Disabled(busy).OnClick(func() { a.roomsDo("members", room.ID, nil) })
		if r.role == "owner" {
			ui.Button(c, "查看邀请").Disabled(busy).OnClick(func() { a.roomsDo("invites", room.ID, nil) })
		}
		ui.Button(c, "进入用户房聊天").Disabled(busy).OnClick(func() { a.openManagedChat(*room) })
		if r.role == "member" {
			ui.Button(c, "退出此房间").Disabled(busy).OnClick(func() { a.roomsDo("leave", room.ID, map[string]any{}) })
		}
	})
	if r.screen == "members" {
		for _, m := range r.members {
			ui.Text(c, m.DisplayName+" · "+a.managedMemberStatus(m)).FontSize(14)
			ui.Text(c, m.ID).FontSize(11).Selectable()
			a.roomMemberActions(c, m, busy)
		}
		return
	}
	if r.screen == "invites" {
		if r.role == "owner" {
			a.roomInviteControls(c, !write || room.Status != "active")
		}
		if len(r.invites) == 0 {
			a.muted(c, "暂无有效邀请。")
		}
		for _, invite := range r.invites {
			ui.Text(c, fmt.Sprintf("%d / %d 次 · %s 到期", invite.Uses, invite.MaxUses, time.UnixMilli(invite.ExpiresAt).Local().Format("01-02 15:04"))).FontSize(13)
			ui.Button(c, "撤销邀请").Label("撤销邀请 " + invite.ID).Disabled(busy).OnClick(func() { a.roomsDo("invites/"+url.PathEscape(invite.ID)+"/revoke", room.ID, map[string]any{}) })
		}
		return
	}
	if r.role == "owner" {
		ui.Button(c, "归档房间").Disabled(busy || room.Status != "active").OnClick(func() { a.askRoomAction("archive", "", room.Name, "归档房间") })
		ui.Divider(c)
		a.roomsSettings(c, !write || room.Status != "active")
		ui.PrimaryButton(c, "保存房间资料").Disabled(!write || room.Status != "active").OnClick(func() {
			if err := validateRoomSettings(r.form); err != nil {
				r.problem = err.Error()
				return
			}
			a.roomsDo("update", room.ID, r.form)
		})
		a.roomInviteControls(c, !write || room.Status != "active")
	}
}

func (a *desktop) devRoomList(c *ui.Context, busy, write bool) {
	r := &a.rooms
	ui.Row(c).Gap(8).Children(func() {
		ui.Button(c, "刷新房间列表").Disabled(busy).OnClick(func() { a.roomsDo("list", "", nil) })
		ui.PrimaryButton(c, "创建用户房").Disabled(!write || !r.config.Create).OnClick(func() {
			r.screen = "create"
			if r.creation == nil {
				r.form = roomSettings{Discoverability: "unlisted", JoinPolicy: "open"}
			} else {
				r.form = r.creation.roomSettings
			}
		})
	})
	ui.Text(c, "房间 ID 或邀请").FontSize(14).Bold()
	ui.TextInput(c, &r.joinID).Label("用户房 ID 或邀请").Placeholder("房间 ID 或 https://nightcord.de5.net/…").FillWidth().Disabled(busy)
	ui.Row(c).Gap(8).Children(func() {
		ui.Button(c, "查看 / 预览邀请").Disabled(busy).OnClick(func() {
			id, secret, err := parseRoomInvite(r.joinID)
			if err != nil {
				r.problem = err.Error()
				return
			}
			r.joinSecret = secret
			// Discard the pasted secret once parsed; keep it only for this preview.
			r.joinID = id
			if secret != "" {
				a.roomsDo("preview", id, nil)
			} else {
				a.roomsDo("get", id, nil)
			}

		})
	})
	for _, section := range []struct {
		title string
		rows  []managedRoom
	}{{"我的房间", r.mine}, {"公开大厅", r.public}} {
		ui.Text(c, section.title).FontSize(17).Bold()
		if len(section.rows) == 0 {
			a.muted(c, "暂无房间；可刷新列表核对同步结果。")
		}
		for _, room := range section.rows {
			ui.Button(c, room.Name).Label("用户房 " + room.ID).FillWidth().MinHeight(42).Disabled(busy).OnClick(func() { a.roomsDo("get", room.ID, nil) })
		}
	}
}

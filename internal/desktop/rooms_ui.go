package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type roomsResult struct {
	memberCursor string
	response     roomsResponse
	config       roomsResponse
	mine, public []managedRoom
	members      []managedMember
	invites      []roomInvite
	notice       string
	err          error
}
type roomsJob struct {
	noticeAfterLoad    string
	directoryKey       roomDirectoryKey
	cancel             context.CancelFunc
	result             chan roomsResult
	action, id, secret string
}
type roomsState struct {
	directory                                          roomDirectoryState
	memberCursor                                       string
	admin                                              roomAdminState
	policyFocus                                        string
	directoryMine                                      bool
	enterID                                            string
	inviteHours, inviteUses                            string
	scroll                                             ui.ScrollState
	confirm                                            *roomConfirmation
	versions                                           map[string]managedRoom
	auth                                               *passSession
	origin                                             string
	config                                             roomsResponse
	job                                                *roomsJob
	mine, public                                       []managedRoom
	current                                            *managedRoom
	role, screen, problem, notice                      string
	form                                               roomSettings
	creation                                           *roomCreation
	joinID, joinSecret, previewSecret, generatedSecret string
	members                                            []managedMember
	invites                                            []roomInvite
	syncing                                            bool
	generatedInviteID                                  string
}

func (a *desktop) closeRooms() {
	a.closeManagedChat()
	if a.rooms.job != nil {
		a.rooms.job.cancel()
	}
	a.rooms = roomsState{}
	a.roomsEpoch++
}
func (a *desktop) openRoomLobby() {
	if a.guardRoomNavigation(a.openRoomLobby) {
		return
	}
	a.roomDestination = nil
	a.rooms.admin = roomAdminState{}
	if a.managedChat.auth != nil {
		a.closeManagedChat()
	}
	if a.rooms.job != nil {
		a.rooms.job.cancel()
		a.rooms.job = nil
	}
	a.captureReading()
	a.persist()
	a.rooms.enterID = ""
	a.rooms.directoryMine = false
	a.rooms.current = nil
	a.rooms.screen, a.rooms.role = "list", ""
	a.rooms.generatedSecret, a.rooms.generatedInviteID, a.rooms.previewSecret, a.rooms.joinSecret = "", "", "", ""
	a.rooms.confirm = nil
	a.roomsEpoch++
	a.openRooms()
	if !a.devFeatures && a.rooms.job == nil {
		a.loadRoomDirectory(false, "", false)
	}
}

// Opening settings/members within a room keeps its transport and draft.
// Only the lobby, another destination or account revocation leaves the room.
func (a *desktop) openRooms() {
	a.loginOpen = false
	a.panel = "rooms"
	a.mentionPicker = false
	if a.managedChat.auth != nil && a.managedChat.auth == a.pass {
		d := &a.managedChat
		r := &a.rooms
		r.auth = a.pass
		r.origin = d.origin
		r.config.Mode = d.mode
		room := d.room
		r.current = &room
		r.screen = "detail"
		r.role = "member"
		if room.OwnerID == a.pass.profile.ID {
			r.role = "owner"
		}
		r.form = roomSettings{Name: room.Name, Description: room.Description, Discoverability: room.Discoverability, JoinPolicy: room.JoinPolicy, VisibilityPolicy: room.VisibilityPolicy}
		return
	}
	if a.rooms.auth != a.pass || a.rooms.config.Mode == "" && a.rooms.job == nil {
		if !a.live && a.pass == nil {
			return
		}
		a.closeRooms()
		a.rooms.auth = a.pass
		a.rooms.origin = accountOrigin
		a.roomsDo("list", "", nil)
	}
}
func (a *desktop) roomsDo(action, id string, body any) {
	r := &a.rooms
	if !a.devFeatures && action == "list" {
		a.loadRoomDirectory(r.directoryMine, "", true)
		return
	}
	if (r.auth == nil && action != "list") || r.job != nil {
		return
	}
	if action != "list" && action != "config" && action != "create" && !managedRoomID.MatchString(id) {
		r.problem = "请输入有效的 r_ 房间 ID"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	job := &roomsJob{cancel: cancel, result: make(chan roomsResult, 1), action: action, id: id}
	if action == "preview" {
		job.secret = r.joinSecret
		if !roomSecret.MatchString(job.secret) {
			cancel()
			r.problem = "请输入邀请中的 64 位密钥"
			return
		}
		body = map[string]string{"secret": job.secret}
	}
	if action == "get" || action == "list" {
		r.confirm = nil
	}
	r.job = job
	r.problem = ""
	r.notice = ""
	s, origin := r.auth, r.origin
	mainMembers := !a.devFeatures
	memberCursor := r.memberCursor
	if mainMembers && (action == "members" || action == "members-more" || action == "invites") {
		r.admin.loadAction = action
	}
	if s == nil {
		s = &passSession{server: strings.TrimRight(a.serverURL, "/")}
	}
	if origin == "" {
		origin = accountOrigin
	}
	go func() {
		var out roomsResult
		request := func(method, path string, body any) roomsResponse {
			if out.err != nil {
				return roomsResponse{}
			}
			value, err := roomsRequest(ctx, s, origin, method, path, body)
			out.err = err
			return value
		}
		switch action {
		case "config":
			out.config = request("GET", "/api/rooms/config", nil)
		case "list":
			out.config = request("GET", "/api/rooms/config", nil)
			if out.err == nil && (out.config.Mode == "on" || out.config.Mode == "read-only") {
				if s.oauth != nil {
					out.mine, out.err = roomPages(ctx, s, origin, "/api/me/rooms")
				}
				if out.err == nil && out.config.Discovery {
					out.public, out.err = roomPages(ctx, s, origin, "/api/rooms")
					if out.err != nil {
						out.notice = "公开目录读取失败；我的房间已更新"
						out.err = nil
					}
				}
			}
		case "get":
			out.response = request("GET", managedPath(id, ""), nil)
		case "create":
			out.response = request("POST", "/api/rooms", body)
		case "update":
			out.response = request("PATCH", managedPath(id, ""), body)
		case "members", "members-more":
			if mainMembers {
				cursor := ""
				if action == "members-more" {
					cursor = memberCursor
				}
				page := request("GET", managedPath(id, "/members?cursor="+url.QueryEscape(cursor)), nil)
				out.members, out.memberCursor = page.Members, page.Cursor
				if page.Cursor != "" && (page.Cursor == cursor || len(page.Cursor) > 200) {
					out.err = errors.New("成员分页无法继续")
				}
				break
			}
			cursor := ""
			seen := map[string]bool{}
			for i := 0; i < 100; i++ {
				page := request("GET", managedPath(id, "/members?cursor="+url.QueryEscape(cursor)), nil)
				out.members = append(out.members, page.Members...)
				if out.err != nil || page.Cursor == "" {
					break
				}
				if seen[page.Cursor] || i == 99 {
					out.err = errors.New("成员分页无法继续")
					break
				}
				seen[page.Cursor] = true
				cursor = page.Cursor
			}
		case "invites":
			out.response = request("GET", managedPath(id, "/invites"), nil)
			out.invites = out.response.Invites
		case "preview":
			out.response = request("POST", managedPath(id, "/invites/preview"), body)
		case "accept":
			out.response = request("POST", managedPath(id, "/invites/accept"), body)
		case "invite":
			out.response = request("POST", managedPath(id, "/invites"), body)
		default:
			out.response = request("POST", managedPath(id, "/"+action), body)
		}
		job.result <- out
	}()
}
func (a *desktop) pollRooms(c *ui.Context) {
	a.resumeRoomDestination()
	r := &a.rooms
	if r.auth == nil && r.job == nil {
		return
	}
	if r.auth != a.pass {
		a.closeRooms()
		return
	}
	if r.job == nil {
		return
	}
	select {
	case result := <-r.job.result:
		job := r.job
		job.cancel()
		r.job = nil
		if job.action == "directory" {
			a.finishRoomDirectory(job, result)
			return
		}
		if !a.devFeatures && result.err == nil && !roomReadAction(job.action) {
			// Even an incomplete success payload may have changed the directory.
			// Dynamic member/invitation endpoint IDs are writes as well.
			r.directory.cache = nil
		}
		if !a.devFeatures && result.err == nil && ((job.action == "update" && result.response.Room == nil) || (job.action == "create" && result.response.Room == nil && result.response.RoomID == "")) {
			result.err = errors.New("操作结果尚未确认，请保留当前资料并重试。")
		}
		if result.err != nil {
			if job.action == "config" {
				a.roomDestination = nil
			}
			r.problem = result.err.Error()
			var denied *roomsError
			if errors.As(result.err, &denied) && (denied.Status == 401 || denied.Status == 403 || denied.Status == 404) {
				if a.managedChat.room.ID == job.id {
					a.closeManagedChat()
				}
				r.current = nil
				r.confirm = nil
				r.role = ""
				r.members = nil
				r.invites = nil
				r.generatedSecret, r.generatedInviteID = "", ""
				r.previewSecret = ""
				r.joinSecret = ""
				r.joinID = ""
				r.form = roomSettings{}
				r.screen = "list"
				r.admin = roomAdminState{}
				a.roomsEpoch++
			}
			return
		}
		r.notice = result.notice
		if job.noticeAfterLoad != "" {
			r.notice = job.noticeAfterLoad
			r.admin.focusTitle = true
		}
		if !a.devFeatures {
			r.confirm = nil
		}
		switch job.action {
		case "config":
			r.config = result.config
			a.resumeRoomDestination()
			return
		case "list":
			r.config = result.config
			r.mine = result.mine
			r.public = result.public
			r.screen = "list"
		case "members", "members-more":
			if job.action == "members" {
				r.members = nil
			}
			for _, m := range result.members {
				found := false
				for i, old := range r.members {
					if old.ID == m.ID {
						r.members[i] = m
						found = true
						break
					}
				}
				if !found {
					r.members = append(r.members, m)
				}
			}
			r.memberCursor = result.memberCursor
			r.admin.loadAction = ""
			r.screen = "members"
		case "invites":
			r.admin.loadAction = ""
			r.invites = result.invites
			r.screen = "invites"
		case "update":
			if !a.devFeatures {
				r.screen = "settings"
				r.admin.savedNotice = true
				r.notice = "房间设置已保存。"
			} else {
				r.screen = "detail"
			}
		case "preview":
			r.previewSecret = job.secret
			r.joinID = job.id
			r.joinSecret = ""
			a.roomsEpoch++
			r.screen = "preview"
		case "leave":
			if a.managedChat.room.ID == job.id {
				a.closeManagedChat()
			}
			r.current = nil
			r.role = ""
			r.generatedSecret, r.generatedInviteID = "", ""
			r.previewSecret = ""
			r.members = nil
			r.invites = nil
			a.roomsEpoch++
			a.roomsDo("list", "", nil)
			return
		default:
			r.screen = "detail"
		}
		if result.response.Room != nil {
			room := a.acceptRoomMetadata(*result.response.Room)
			r.current = &room
			if result.response.Room.Revision >= room.Revision {
				r.role = result.response.Role
			}
			if r.role != "" && r.auth != nil {
				r.role = "member"
				if room.OwnerID == r.auth.profile.ID {
					r.role = "owner"
				}
			}
			r.form = roomSettings{VisibilityPolicy: r.current.VisibilityPolicy, Name: r.current.Name, Description: r.current.Description, Discoverability: r.current.Discoverability, JoinPolicy: r.current.JoinPolicy}
		}
		if !a.devFeatures && job.action == "update" {
			r.admin.saved = r.form
		}
		if !a.devFeatures && job.action == "create" && result.response.Room != nil && r.current != nil && r.role != "" {
			r.enterID = ""
			a.openManagedChat(*r.current)
		}
		if r.current != nil && r.role != "" && r.enterID == r.current.ID && (job.action == "get" || job.action == "preview" || job.action == "join" || job.action == "accept") {
			r.enterID = ""
			r.joinSecret, r.previewSecret = "", ""
			a.openManagedChat(*r.current)
		}
		if job.action != "list" && job.action != "members" {
			r.syncing = result.response.Syncing
		}
		if job.action == "create" {
			r.creation = nil
			if result.response.Room == nil && result.response.RoomID != "" {
				r.current = nil
				r.role = ""
				r.form = roomSettings{}
				r.admin = roomAdminState{}
				r.joinID = result.response.RoomID
				r.notice = "房间已创建；当前账号已不是成员，请在我的房间核对"
				r.screen = "list"
			}
		}
		if job.action == "accept" {
			r.joinSecret = ""
			r.previewSecret = ""
			a.roomsEpoch++
		}
		if job.action == "invite" && result.response.Secret != "" {
			r.generatedSecret = result.response.Secret
			r.generatedInviteID = result.response.InviteID
			r.screen = "detail"
			if !a.devFeatures {
				r.screen = "invites"
				r.admin.focusInvite = true
				a.roomsDo("invites", job.id, nil)
			}
		}
		if memberMutation(job.action) {
			if !a.devFeatures {
				r.screen = "members"
			}
			r.generatedSecret, r.generatedInviteID = "", ""
			r.invites = nil
			a.roomsDo("members", job.id, nil)
			if !a.devFeatures && r.job != nil {
				r.job.noticeAfterLoad = roomMemberActionNotice(job.action)
			}
		}
		if job.action == "archive" {
			if !a.devFeatures {
				r.screen = "settings"
				r.admin.saved = r.form
				r.notice = "房间已归档。"
			}
			r.generatedSecret, r.generatedInviteID = "", ""
			r.invites = nil
		}
		if strings.HasSuffix(job.action, "/revoke") {
			if !a.devFeatures {
				r.screen = "invites"
			}
			if r.generatedInviteID == "" || job.action == "invites/"+url.PathEscape(r.generatedInviteID)+"/revoke" {
				r.generatedSecret, r.generatedInviteID = "", ""
			}
			a.roomsDo("invites", job.id, nil)
			if !a.devFeatures && r.job != nil {
				r.job.noticeAfterLoad = "邀请已撤销。"
			}
		}
	default:
		schedulePoll(c, 50*time.Millisecond)
	}
}
func (a *desktop) roomsCreate() {
	r := &a.rooms
	if r.job != nil || r.config.Mode != "on" || !r.config.Create {
		return
	}
	if r.creation == nil {
		if err := validateRoomSettings(r.form); err != nil {
			r.problem = err.Error()
			return
		}
		r.creation = &roomCreation{roomSettings: r.form, RequestID: randomToken()}
	}
	a.roomsDo("create", "", *r.creation)
}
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
	if !a.devFeatures && (r.screen == "entry" || a.pass == nil && r.screen == "create" || r.enterID != "" && r.role == "") {
		a.roomEntryView(c)
		return
	}
	if !a.devFeatures && r.screen != "" && r.screen != "list" {
		a.mainRoomAdmin(c)
		return
	}
	if !a.devFeatures && (r.screen == "" || r.screen == "list") {
		a.roomDirectory(c)
		return
	}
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
			case "detail", "preview", "members", "invites":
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
			default:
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
		})
	})
}

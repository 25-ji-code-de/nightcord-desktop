package desktop

import (
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
)

type roomConfirmation struct{ Room, Action, Account, Name, Title string }

func roomReadAction(action string) bool {
	switch action {
	case "list", "directory", "get", "config", "preview", "members", "members-more", "invites":
		return true
	default:
		return false
	}
}

func settingsForRoom(r managedRoom) roomSettings {
	return roomSettings{VisibilityPolicy: r.VisibilityPolicy, Name: r.Name, Description: r.Description, Discoverability: r.Discoverability, JoinPolicy: r.JoinPolicy}
}

// HTTP reads, mutations and WS broadcasts can finish out of order. Share the
// newest metadata between management and chat without replacing edited fields.
func (a *desktop) acceptRoomMetadata(room managedRoom) managedRoom {
	r := &a.rooms
	if r.versions == nil {
		r.versions = map[string]managedRoom{}
	}
	if known, ok := r.versions[room.ID]; ok && known.Revision > room.Revision {
		room = known
	}
	r.versions[room.ID] = room
	if r.current != nil && r.current.ID == room.ID && room.Revision >= r.current.Revision {
		if r.form == settingsForRoom(*r.current) {
			r.form = settingsForRoom(room)
			r.admin.saved = r.form
		}
		if r.current.OwnerID != room.OwnerID {
			r.confirm = nil
			r.generatedSecret, r.generatedInviteID = "", ""
			r.invites = nil
		}
		r.current = &room
		if r.role != "" && r.auth != nil {
			r.role = "member"
			if room.OwnerID == r.auth.profile.ID {
				r.role = "owner"
			}
		}
	}
	if a.managedChat.room.ID == room.ID && room.Revision >= a.managedChat.room.Revision {
		a.managedChat.room = room
	}
	return room
}

func (a *desktop) askRoomAction(action, account, name, title string) {
	r := &a.rooms
	if r.current == nil || r.role != "owner" || r.job != nil || account != "" && account == r.current.OwnerID {
		return
	}
	r.confirm = &roomConfirmation{Room: r.current.ID, Action: action, Account: account, Name: name, Title: title}
	if a.devFeatures {
		r.scroll.X, r.scroll.Y = 0, 0
	}
}
func (a *desktop) confirmRoomAction() {
	r := &a.rooms
	q := r.confirm
	if q != nil && q.Action == "leave" && r.current != nil && q.Room == r.current.ID && r.role == "member" && r.config.Mode == "on" && r.job == nil {
		r.confirm = nil
		a.roomsDo("leave", q.Room, map[string]any{})
		return
	}
	if q == nil || r.current == nil || q.Room != r.current.ID || r.role != "owner" || r.config.Mode != "on" || r.auth == nil || r.current.OwnerID != r.auth.profile.ID || r.job != nil {
		r.confirm = nil
		return
	}
	if q.Action == "transfer" && (r.config.Mode != "on" || r.current.Status != "active") {
		r.confirm = nil
		return
	}
	action := q.Action
	body := map[string]string{}
	if action == "transfer" {
		body["accountId"] = q.Account
	} else if q.Account != "" {
		action = "members/" + url.PathEscape(q.Account) + "/" + action
	}
	r.confirm = nil
	a.roomsDo(action, q.Room, body)
}
func (a *desktop) roomActionConfirmation(c *ui.Context) {
	if !a.devFeatures {
		return
	}
	r := &a.rooms
	q := r.confirm
	if q == nil {
		return
	}
	ui.Column(c.Key("room-confirm")).Label("确认房间操作").Padding(16).Gap(8).Radius(a.radius(8)).Border(1, a.theme.Accent).Children(func() {
		ui.Text(c, q.Title+" · "+q.Name).Bold().Wrap()
		detail := "请确认操作对象。"
		switch q.Action {
		case "leave":
			detail = "您将失去此房间的访问权限。"
		case "archive":
			detail = "归档后停止新消息和新成员加入，已有历史保留。"
		case "transfer":
			detail = "转让后你将成为普通成员，现有邀请会失效。"
		case "ban":
			detail = "该成员将被移出，解除禁止前无法重新加入。"
		case "unban":
			detail = "解除禁止后不会自动重新加入，需要再次加入或取得新邀请。"
		case "remove":
			detail = "该成员将被移出，但仍可按房间策略重新加入。"
		}
		ui.Text(c, detail).FontSize(13).Wrap()
		ui.Row(c).Gap(8).Children(func() {
			ui.PrimaryButton(c, "确认"+q.Title).Disabled(r.job != nil).OnClick(a.confirmRoomAction)
			ui.Button(c, "取消操作").OnClick(func() { r.confirm = nil })
		})
	})
}
func (a *desktop) roomMemberActions(c *ui.Context, m managedMember, busy bool) {
	r := &a.rooms
	if r.current != nil && a.pass != nil && r.role != "" && m.Status == "active" && m.ID != a.pass.profile.ID {
		ui.Row(c).Gap(8).Wrap().Children(func() {
			ui.Button(c, "提及成员").Label("用户房提及 " + m.ID).Disabled(busy || r.current.Status != "active").OnClick(func() {
				a.openManagedChat(*r.current)
				draft := a.managedDraft()
				if draft.ClientID != "" {
					a.managedChat.problem = "请先核对上次发送结果，再编辑草稿"
					return
				}
				draft.Text += mentionToken(memberFor(serverUser{ID: m.ID, Name: m.DisplayName, Authenticated: true})) + " "
				a.managedChat.focusDraft = true
			})
			ui.Button(c, "发私信").Label("用户房私信 " + m.ID).Hidden(!a.dmAvailable()).Disabled(busy || !a.devFeatures && a.dmMode() != "on").OnClick(func() {
				a.createDMFrom(memberFor(serverUser{ID: m.ID, Name: m.DisplayName, Authenticated: true}), r.current.ID, "managed")
			})
			scope := a.alertScopeFor("room-chat", r.current.ID)
			a.followMemberIn(c, memberFor(serverUser{ID: m.ID, Name: m.DisplayName}), scope)
		})
	}
	if r.current == nil || r.role != "owner" || m.ID == r.current.OwnerID {
		return
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		if m.Status == "banned" {
			ui.Button(c, "解除禁止").Label("解除禁止 " + m.ID).Disabled(busy).OnClick(func() { a.askRoomAction("unban", m.ID, m.DisplayName, "解除禁止") })
			return
		}
		for _, item := range [][2]string{{"remove", "移出成员"}, {"ban", "禁止加入"}, {"transfer", "转让房主"}} {
			ui.Button(c, item[1]).Label(item[1] + " " + m.ID).Disabled(busy || item[0] == "transfer" && (r.config.Mode != "on" || r.current.Status != "active")).OnClick(func() { a.askRoomAction(item[0], m.ID, m.DisplayName, item[1]) })
		}
	})
}
func memberMutation(action string) bool {
	return action == "transfer" || strings.HasPrefix(action, "members/")
}

func roomMemberActionNotice(action string) string {
	switch {
	case action == "transfer":
		return "房主已转让。"
	case strings.HasSuffix(action, "/remove"):
		return "已移出成员。"
	case strings.HasSuffix(action, "/ban"):
		return "已禁止该用户加入。"
	case strings.HasSuffix(action, "/unban"):
		return "已解除禁止。"
	default:
		return ""
	}
}

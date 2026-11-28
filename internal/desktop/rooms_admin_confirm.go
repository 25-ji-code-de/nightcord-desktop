package desktop

import "github.com/egoist/mygo/ui"

func roomActionDescription(action string) string {
	switch action {
	case "leave":
		return "您将失去此房间的访问权限。"
	case "archive":
		return "所有邀请链接将失效，成员无法继续加入或发送消息。历史消息会保留，归档后无法恢复。"
	case "transfer":
		return "您将成为普通成员，失去房间管理权限；现有邀请链接将全部失效。"
	case "remove":
		return "移出后，对方将无法访问房间，但仍可按房间的加入条件重新加入。"
	case "ban":
		return "对方将被移出房间，且无法通过房间链接或邀请重新加入。"
	case "unban":
		return "解除后，对方可按房间的加入条件重新加入，不会自动恢复成员身份。"
	default:
		return "此链接将立即失效。已经加入的成员不受影响。"
	}
}
func (a *desktop) roomConfirmDialog(c *ui.Context) {
	r := &a.rooms
	q := r.confirm
	if a.devFeatures || q == nil {
		return
	}
	if a.panel != "rooms" || r.auth != a.pass || r.current == nil || r.current.ID != q.Room || (q.Action == "leave" && r.role != "member") || (q.Action != "leave" && r.role != "owner") {
		r.confirm = nil
		return
	}
	open := true
	a.dialog(c, "room-action", &open, func(backdrop, panel ui.Element) {
		w, h := c.Size()
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		panel.Width(min(float32(420), w-38)).MaxHeight(h-32).Padding(a.mobileSize(28, 24)).Radius(a.radius(8)).Background(a.roomPanelColor()).Border(1, alpha(a.theme.Text, .18)).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, .5)).Children(func() {
			ui.Scroll(c).MaxHeight(h - 34 - 2*a.mobileSize(28, 24)).Children(func() {
				ui.Column(c).Gap(12).Children(func() {
					ui.Text(c, q.Title+"："+q.Name).FontSize(20).FontWeight(600).LineHeight(1.4).Wrap()
					ui.Text(c, roomActionDescription(q.Action)).FontSize(14).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
					if r.problem != "" {
						ui.Text(c, r.problem).FontSize(13).Role(ui.RoleAlert).Wrap()
					}
					ui.Row(c).Gap(12).Margin(12, 0, 0, 0).Justify(ui.End).Children(func() {
						a.roomButton(c, "取消操作", false).MinHeight(44).Disabled(r.job != nil).OnClick(func() { open = false })
						a.roomButton(c, "确认"+q.Title, true).MinHeight(44).Disabled(r.job != nil || r.config.Mode != "on").OnClick(func() {
							a.confirmRoomAction()
							if r.job != nil {
								r.confirm = q
							}
						})
					})
				})
			})
		})
	})
	if !open && r.job == nil {
		r.confirm = nil
		if r.screen == "members" {
			r.admin.focusMember = q.Account
		}
	}
}

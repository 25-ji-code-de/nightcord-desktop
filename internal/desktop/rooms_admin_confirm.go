package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomDangerButton(c *ui.Context, label string) ui.Element {
	b := a.roomButton(c, label, false).MinHeight(44)
	danger := ui.Hex("#E57373") // main's --sekai-danger, independent of palette.
	b.Background(alpha(danger, .06)).BorderColor(alpha(danger, .35))
	if b.Hovered() {
		b.Background(alpha(danger, .15)).BorderColor(alpha(danger, .6))
	}
	return b
}

func roomConfirmationTitle(q *roomConfirmation) string {
	switch q.Action {
	case "archive":
		return "归档「" + q.Name + "」？"
	case "leave":
		return "退出「" + q.Name + "」？"
	default:
		if strings.HasSuffix(q.Action, "/revoke") {
			return "撤销此邀请？"
		}
		return q.Title + "：" + q.Name
	}
}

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

func (a *desktop) cancelRoomAction(q *roomConfirmation) {
	r := &a.rooms
	if r.confirm != q || r.job != nil {
		return
	}
	r.confirm = nil
	if r.screen == "members" {
		r.admin.focusMember = q.Account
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
					ui.Text(c, roomConfirmationTitle(q)).FontSize(20).FontWeight(700).LineHeight(1.4).Wrap()
					ui.Text(c, roomActionDescription(q.Action)).FontSize(14).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
					if r.problem != "" {
						ui.Text(c, r.problem).FillWidth().Padding(10, 12).FontSize(13).LineHeight(1.7).Role(ui.RoleAlert).TextColor(a.theme.Text).Background(alpha(a.colors.sidebar, .6)).BorderWidth(0, 0, 0, 2).BorderColor(ui.Hex("#E57373")).Wrap()
					}
					ui.Row(c).Gap(12).Margin(12, 0, 0, 0).Justify(ui.End).Children(func() {
						a.roomButton(c, "取消", false).Label("取消操作").MinHeight(44).Disabled(r.job != nil).OnClick(func() { a.cancelRoomAction(q) })
						button := a.roomDangerButton(c, q.Title)
						if q.Action == "unban" {
							button.Background(a.theme.AccentPressed).BorderColor(alpha(a.theme.Accent, .25)).FontWeight(600)
							if button.Hovered() {
								button.Background(alpha(a.theme.AccentPressed, .8)).BorderColor(alpha(a.theme.Accent, .55))
							}
						}
						button.Label("确认" + q.Title).Disabled(r.job != nil || r.config.Mode != "on").OnClick(func() {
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
		a.cancelRoomAction(q)
	}
}

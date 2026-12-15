package desktop

import (
	"fmt"
	"net/url"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomAdminInvites(c *ui.Context) {
	r := &a.rooms
	if r.current == nil || r.role != "owner" {
		return
	}
	a.roomSection(c, "生成邀请", "邀请链接可转发给其他人。请根据需要设置有效期和使用次数。", func() {
		a.roomAdminInviteFields(c, r.job != nil || r.config.Mode != "on" || r.current.Status != "active")
	})
	a.roomSection(c, "邀请记录", "展示尚未到期且未撤销的邀请。撤销不会移出已加入的成员。", func() {
		if len(r.invites) == 0 {
			a.muted(c, "暂无有效邀请。生成链接后，可在这里查看使用情况。")
		}
		for _, invite := range r.invites {
			ui.Row(c.Key(invite.ID)).FillWidth().Gap(20).Padding(18, 0).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
					status := "可使用"
					if invite.Uses >= invite.MaxUses {
						status = "次数已用尽"
					}
					ui.Text(c, status).FontSize(14)
					ui.Text(c, fmt.Sprintf("已使用 %d / %d 次", invite.Uses, invite.MaxUses)).FontSize(12).TextColor(a.theme.TextMuted)
					ui.Text(c, time.UnixMilli(invite.ExpiresAt).Local().Format("2006/01/02 15:04:05")+" 到期").FontSize(12).TextColor(a.theme.TextMuted).Wrap()
				})
				a.roomDangerButton(c, "撤销邀请").Label("撤销邀请 " + invite.ID).Disabled(r.job != nil || r.config.Mode != "on").OnClick(func() {
					a.askRoomAction("invites/"+url.PathEscape(invite.ID)+"/revoke", "", "此邀请", "撤销邀请")
				})
			})
		}
	})
}

func (a *desktop) roomAdminInviteFields(c *ui.Context, disabled bool) {
	r := &a.rooms
	if r.inviteHours == "" {
		r.inviteHours = "24"
	}
	if r.inviteUses == "" {
		r.inviteUses = "1"
	}
	ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Start).Children(func() {
		field := func(label, hint string, value *string) {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Gap(8).Children(func() {
				ui.Text(c, label).FontSize(14).LineHeight(1.5)
				ui.TextInput(c, value).Label(label).FillWidth().MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(a.mobileSize(14, 16)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .16)).Radius(a.radius(6)).Disabled(disabled)
				a.roomFieldHint(c, hint)
			})
		}
		field("有效期（小时）", "1–168 小时，最长 7 天。", &r.inviteHours)
		field("使用次数", "1–50 次，每位成员加入使用 1 次。", &r.inviteUses)
	})
	a.roomButton(c, "生成邀请", true).Label("生成邀请链接").AlignSelf(ui.Start).MinHeight(44).Disabled(disabled).OnClick(func() {
		body, err := roomInviteParameters(r.inviteHours, r.inviteUses)
		if err != nil {
			r.problem = err.Error()
			return
		}
		a.roomsDo("invite", r.current.ID, body)
	})
	if r.generatedSecret != "" {
		ui.Column(c).FillWidth().Padding(a.mobileSize(20, 16)).Gap(12).Radius(a.radius(6)).Border(1, alpha(a.theme.Accent, .35)).Background(alpha(a.theme.Accent, .04)).Children(func() {
			ui.Text(c, "邀请已生成").FontSize(15).FontWeight(600)
			ui.Text(c, "请复制并妥善保存此链接。离开页面后无法再次查看完整链接。").FontSize(14).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
			a.roomShare(c, roomInviteLink(r.current.ID, r.generatedSecret))
		})
	}
}

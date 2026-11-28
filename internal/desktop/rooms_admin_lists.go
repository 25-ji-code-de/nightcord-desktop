package desktop

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomAdminMembers(c *ui.Context) {
	r := &a.rooms
	room := r.current
	if room == nil {
		return
	}
	bar := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if a.mobile {
		bar.Column().Gap(12).AlignItems(ui.Stretch)
	}
	bar.Children(func() {
		ui.Row(c).Gap(28).Children(func() {
			for _, banned := range []bool{false, true} {
				if banned && r.role != "owner" {
					continue
				}
				label := "当前成员"
				if banned {
					label = "禁止加入"
				}
				selected := r.admin.banned == banned
				b := a.roomButton(c, label, false).MinHeight(44).Padding(10, 0).Radius(0).Background(ui.Transparent).TextColor(a.theme.TextMuted).AccessSelected(selected).OnClick(func() { r.admin.banned = banned; r.admin.memberMenu = "" })
				if selected {
					b.BorderWidth(0, 0, 2, 0).BorderColor(a.theme.Accent).TextColor(a.theme.Text).FontWeight(600)
				}
			}
		})
		input := ui.TextInput(c, &r.admin.memberQuery).Label("搜索成员").Placeholder("搜索昵称或账号").MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(a.mobileSize(14, 16)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .16)).Radius(a.radius(6))
		if a.mobile {
			input.FillWidth()
		} else {
			input.Width(260)
		}
	})
	if r.role != "owner" {
		r.admin.banned = false
	}

	query := strings.ToLower(strings.TrimSpace(r.admin.memberQuery))
	matches := []managedMember{}
	for _, m := range r.members {
		if (m.Status == "banned") == r.admin.banned && (query == "" || strings.Contains(strings.ToLower(m.DisplayName+" "+m.Username+" "+m.ID), query)) {
			matches = append(matches, m)
		}
	}
	label := "成员"
	if r.admin.banned {
		label = "禁止加入的用户"
	}
	prefix := "共 "
	if r.memberCursor != "" {
		prefix = "已加载 "
	}
	ui.Text(c, fmt.Sprintf(prefix+"%d 位%s", len(matches), label)).Margin(0, 0, -16, 0).FontSize(12).TextColor(a.theme.TextMuted)
	ui.Column(c).FillWidth().BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		for _, m := range matches {
			a.roomAdminMember(c, m)
		}
		if len(matches) == 0 {
			empty := "暂无成员。"
			if query != "" {
				empty = "没有找到匹配的成员。"
			} else if r.admin.banned {
				empty = "暂无禁止加入的用户。"
			}
			ui.Text(c, empty).FontSize(14).Padding(24, 0).TextColor(a.theme.TextMuted)
		}
	})
	// A removed/filtered row must not steal focus when it reappears later.
	r.admin.focusMember = ""
	if r.memberCursor != "" {
		a.roomButton(c, "加载更多成员", false).MinHeight(44).Disabled(r.job != nil).OnClick(func() { a.roomsDo("members-more", r.current.ID, nil) })
	}
}
func (a *desktop) roomAdminMember(c *ui.Context, m managedMember) {
	r := &a.rooms
	person := memberFor(serverUser{ID: m.ID, Name: m.DisplayName, Username: m.Username, Authenticated: m.Authenticated, IsMobile: m.IsMobile})
	status := "成员"
	if m.ID == r.current.OwnerID {
		status = "房主"
	}
	online := false
	for _, id := range a.managedChat.online {
		online = online || id == m.ID
	}
	if online {
		status += " · 在线"
	} else {
		status += " · 离线"
	}
	if m.Status == "banned" {
		status = "已禁止加入"
	}
	ui.Row(c.Key(m.ID)).Label("房间成员 "+m.ID).FillWidth().MinHeight(109).Padding(12, 0).Gap(a.mobileSize(16, 12)).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			b := ui.ButtonBase(c).Label("查看 " + m.DisplayName + " 的资料").FillWidth().Padding(4).Radius(a.radius(6)).OnClick(func() { a.profile = person; a.profileOpen = true })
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
			_, height := c.Size()
			anchor := trigger.Bounds()
			below, above := height-anchor.Y-anchor.H-12, anchor.Y-chatHeaderHeight(c)-12
			available := below
			panel.AttachTo(trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Top(4)
			if below < 300 && above > below {
				available = above
				panel.AttachTo(trigger, ui.AnchorTopRight, ui.AnchorBottomRight).Top(0).Bottom(4)
			}
			panel.Label("成员操作菜单").Width(180).Padding(6).Radius(a.radius(8)).Background(a.roomPanelColor()).Border(1, alpha(a.theme.Text, .2)).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
				ui.Scroll(c).MaxHeight(max(float32(44), min(float32(320), available)-14)).Children(func() {
					ui.Column(c).FillWidth().Children(func() {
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
					})
				})
			})
		})
		if !open && r.admin.memberMenu == m.ID {
			r.admin.memberMenu = ""
			trigger.Focus(ui.FocusOptions{PreventScroll: true})
		}
	})
}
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

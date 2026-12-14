package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) friendControls(c *ui.Context, p friendPerson) {
	busy := a.friends.job != nil
	command := func(label, action string) {
		a.socialButton(c, label, action == "request" || action == "accept").MinHeight(44).Disabled(busy).OnClick(func() { a.friendsDo("action", p, action) })
	}
	if a.pass == nil {
		a.socialButton(c, "登录后即可添加好友", true).OnClick(func() { a.profileOpen = false; a.loginOpen = true; a.startOAuth(c) })
		return
	}
	if !validFriendState(p.State) {
		if busy {
			ui.Text(c, "正在获取好友状态……").FontSize(14).TextColor(a.theme.TextMuted).Wrap()
		} else {
			a.socialButton(c, "重试获取好友状态", false).OnClick(func() { a.friendsDo("relationship", p, "") })
		}
		return
	}
	switch p.State {
	case "friends":
		ui.Text(c, "已是好友").FontSize(14).TextColor(a.theme.TextMuted)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			if a.dmAvailable() {
				a.socialButton(c, "发送私信", true).MinHeight(44).OnClick(func() { a.profileOpen = false; a.createDMFrom(memberFor(p.Profile.serverUser()), "", "friend") })
			}
			if a.friends.confirm == p.Profile.ID {
				command("确认删除", "remove")
			} else {
				a.socialButton(c, "删除好友", false).MinHeight(44).OnClick(func() { a.friends.confirm = p.Profile.ID })
			}
		})
	case "incoming":
		ui.Text(c, "对方想加您为好友").FontSize(14).TextColor(a.theme.TextMuted)
		ui.Row(c).Gap(8).Children(func() { command("接受", "accept"); command("拒绝", "decline") })
	case "outgoing":
		ui.Text(c, "请求已发送，等待对方确认").FontSize(14).TextColor(a.theme.TextMuted).Wrap()
		command("取消请求", "cancel")
	default:
		command("添加好友", "request")
	}
}

func (a *desktop) socialButton(c *ui.Context, label string, primary bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).MinHeight(44).Padding(8, 14).Radius(a.radius(12)).Border(1, a.settingsDividerColor()).FocusRingColor(a.theme.Accent).FocusRingOffset(3)
	bg := ui.RGBA(255, 255, 255, .05)
	if primary {
		bg = alpha(a.theme.Accent, .18)
		b.BorderColor(alpha(a.theme.Accent, .6))
	}
	if b.Hovered() {
		bg = ui.RGBA(255, 255, 255, .1)
	}
	return b.Background(bg).Center().Children(func() { ui.Text(c, label).FontSize(14).LineHeight(1.6).Wrap() })
}

func (a *desktop) friendsPanel(c *ui.Context) {
	f := &a.friends
	ui.Column(c.Key("friends-panel")).Label("好友页面").Fill().MinWidth(0).Background(a.colors.canvas).Children(func() {
		pad := float32(24)
		if a.mobile {
			pad = 12
		}
		ui.Row(c).Height(49).Shrink(0).Padding(0, 16, 0, pad).Gap(12).AlignItems(ui.Center).Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
			if a.mobile {
				a.iconButton(c, "friends-menu", "menu", "打开导航", 36, 22).OnClick(func() { a.drawerOpen = true })
			} else {
				ui.Icon(c, icons["friends"]).Size(20, 20).TextColor(a.colors.icon)
			}
			ui.Text(c, "好友").FontSize(16).Bold().Grow(1)
			if a.pass != nil {
				a.socialButton(c, "我的个人资料卡", false).MinHeight(36).Padding(6, 14).OnClick(a.openProfileCard)
			}
			ui.ButtonBase(c).Label("返回聊天").MinHeight(44).Padding(8).OnClick(func() { a.goCurrentChat(false) }).Children(func() { ui.Text(c, "返回聊天").FontSize(13).TextColor(a.theme.TextMuted) })
			if a.window != nil {
				a.windowButtons(c)
			}
		})
		ui.Scroll(c.Key("friends-scroll")).TrackScroll(&f.scroll).Fill().Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
				pad, top := float32(40), float32(36)
				title := float32(24)
				if a.mobile {
					pad, top, title = 20, 24, 22
				}
				ui.Column(c).FillWidth().MaxWidth(1104).Padding(top, pad, 40, pad).Children(func() {
					ui.Column(c).FillWidth().Gap(8).Margin(0, 0, 28, 0).Children(func() {
						ui.Text(c, "好友").FontSize(title).FontWeight(600).LineHeight(1.5)
						ui.Text(c, "管理您的好友、处理好友请求，或通过 SEKAI ID、用户名或昵称查找用户。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
					})
					if a.pass == nil {
						ui.Text(c, "登录 SEKAI Pass 即可添加好友、管理好友请求并分享您的个人资料卡。").FontSize(14).LineHeight(1.8).TextColor(a.theme.TextMuted).Wrap().Margin(40, 0)
						a.socialButton(c, "使用 SEKAI Pass 登录", true).AlignSelf(ui.Start).OnClick(func() { a.loginOpen = true; a.startOAuth(c) })
					} else {
						a.friendsTabs(c)
					}
					a.friendsSearchControls(c)
					a.friendsResults(c)
				})
			})
		})
	})
}

func (a *desktop) friendsTabs(c *ui.Context) {
	f := &a.friends
	ui.Row(c).FillWidth().Gap(28).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).Margin(0, 0, 24, 0).Children(func() {
		for _, tab := range []struct{ id, label string }{{"friends", "我的好友"}, {"requests", "好友请求"}, {"search", "添加好友"}} {
			b := ui.ButtonBase(c.Key(tab.id)).Label(tab.label).MinHeight(48).Padding(10, 0).OnClick(func() {
				f.tab = tab.id
				f.sharedID = ""
				f.status = ""
				f.confirm = ""
				f.scroll.ScrollTo(0, 0, ui.Animation{})
				if f.job != nil {
					f.job.cancel()
					f.job = nil
				}
				if tab.id != "search" {
					a.friendsDo("list", friendPerson{}, "")
				} else {
					f.focus = true
				}
			})
			if f.tab == tab.id {
				b.BorderWidth(0, 0, 2, 0).BorderColor(a.theme.Accent)
			}
			b.Children(func() {
				text := ui.Text(c, tab.label).FontSize(14)
				if f.tab == tab.id {
					text.FontWeight(600)
				} else {
					text.TextColor(a.theme.TextMuted)
				}
			})
		}
	})
}

func (a *desktop) friendsSearchControls(c *ui.Context) {
	f := &a.friends
	if f.tab == "search" || a.pass == nil {
		ui.Column(c).FillWidth().MaxWidth(680).Gap(8).Margin(0, 0, 0, 0).Children(func() {
			label := "SEKAI ID、用户名或昵称"
			if a.pass == nil {
				label = "个人资料卡链接"
			}
			ui.Text(c, label).FontSize(14)
			ui.Row(c).FillWidth().Gap(12).Children(func() {
				ui.TextInput(c, &f.query).Label(label).Placeholder("输入 ID、@用户名或个人资料卡链接").Bind(&f.input).Grow(1).MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(16).Radius(12).Background(a.colors.composer).Border(1, a.settingsDividerColor()).OnChange(func() {
					f.sharedID = ""
					if f.job != nil {
						f.job.cancel()
						f.job = nil
					}
					f.results = nil
					f.status = ""
				}).OnSubmit(a.searchFriends)
				a.socialButton(c, "搜索", true).OnClick(a.searchFriends)
			})
		})
		if f.focus {
			f.input.Focus(c)
			f.focus = false
		}
	} else {
		a.socialButton(c, "刷新列表", false).AlignSelf(ui.Start).Disabled(f.job != nil).OnClick(func() { a.friendsDo("list", friendPerson{}, "") })
	}
}

func (a *desktop) friendRow(c *ui.Context, p friendPerson) {

	var row ui.Element
	if a.mobile {
		row = ui.Column(c.Key(p.Profile.ID))
	} else {
		row = ui.Row(c.Key(p.Profile.ID))
	}
	row = row.Label("好友 "+p.Profile.ID).FillWidth().Gap(24).Padding(22, 4).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).AlignItems(ui.Center)
	if a.mobile {
		row.Gap(16).AlignItems(ui.Stretch)
	}
	row.Children(func() {
		info := ui.ButtonBase(c).Label("查看好友 " + p.Profile.ID).MinWidth(0).OnClick(func() { a.showSocialProfile(p.Profile) })
		if !a.mobile {
			info.Grow(1)
		} else {
			info.FillWidth()
		}
		info.Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				if source := safeAvatarURL(p.Profile.AvatarURL); source != "" {
					a.avatar(c, memberFor(p.Profile.serverUser()), 48)
				} else {
					ui.Box(c).Size(48, 48).Shrink(0).Radius(24).Background(alpha(a.theme.Accent, .25)).Center().Children(func() { ui.Text(c, memberFor(p.Profile.serverUser()).initial).FontSize(16).FontWeight(600) })
				}
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, p.Profile.DisplayName).FontSize(16).Bold().Wrap()
					handle := "SEKAI Pass 用户"
					if p.Profile.Username != "" {
						handle = "@" + p.Profile.Username
					}
					ui.Text(c, handle).FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
					ui.Text(c, p.Profile.ID).Font(referenceMono()).FontSize(12).TextColor(a.theme.TextMuted).Wrap()
				})
			})
		})
		actions := ui.Column(c).MinWidth(0).Gap(8).AlignItems(ui.Start)
		if !a.mobile {
			actions.MaxWidth(340).AlignItems(ui.End)
		}
		actions.Children(func() { a.friendControls(c, p) })
	})
}

func (a *desktop) friendsResults(c *ui.Context) {
	f := &a.friends
	status := f.status
	if status == "" && f.tab == "search" && len(f.results) == 0 {
		status = "您可以搜索曾登录过 Nightcord 的账号。若有多个账号重名，请核对用户名及 ID。"
	}
	people := f.people
	if f.tab == "search" {
		people = f.results
	}
	count := 0
	for _, p := range people {
		if f.tab == "friends" && p.State != "friends" || f.tab == "requests" && p.State == "friends" {
			continue
		}
		count++
	}
	if status == "" && f.job == nil && a.pass != nil && f.tab != "search" {
		if count == 0 {
			status = "目前暂无好友请求。"
			if f.tab == "friends" {
				status = "暂无好友。前往“添加好友”页面输入 ID 或用户名，或分享您自己的个人资料卡。"
			}
		} else {
			status = fmt.Sprintf("%d 位好友", count)
			if f.tab == "requests" {
				status = fmt.Sprintf("%d 条待处理或已发送的请求", count)
			}
		}
	}
	if status != "" {
		ui.Text(c, status).Label("好友状态").Role(ui.RoleStatus).FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap().Margin(20, 0, 0, 0)
	}
	for _, p := range people {
		if f.tab == "friends" && p.State != "friends" || f.tab == "requests" && p.State == "friends" {
			continue
		}
		a.friendRow(c, p)
	}
}

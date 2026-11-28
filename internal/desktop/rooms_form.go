package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) mainRoomSettings(c *ui.Context, disabled bool) {
	r := &a.rooms
	ui.Column(c.Key("main-room-fields")).Label("房间设置字段").FillWidth().MaxWidth(760).AlignSelf(ui.Center).Gap(28).Children(func() {
		ui.Column(c).FillWidth().Gap(16).Children(func() {
			ui.Text(c, "基本信息").FontSize(15).FontWeight(600).LineHeight(1.5)
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, "房间名称").FontSize(13).LineHeight(1.5).TextColor(a.theme.TextMuted)
				ui.TextInput(c, &r.form.Name).Label("用户房名称").FillWidth().MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(a.mobileSize(14, 16)).Radius(a.radius(6)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .16)).Disabled(disabled)
				a.roomFieldHint(c, "必填，最多 60 个字符。")
			})
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				ui.Text(c, "简介").FontSize(13).LineHeight(1.5).TextColor(a.theme.TextMuted)
				ui.TextArea(c, &r.form.Description).Label("用户房简介").FillWidth().MinWidth(0).Lines(3, 6).MinHeight(104).MaxHeight(180).Padding(10, 12).FontSize(a.mobileSize(14, 16)).LineHeight(1.6).Radius(a.radius(6)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .16)).Disabled(disabled)
				a.roomFieldHint(c, "选填，最多 280 个字符。向成员说明房间的用途。")
			})
		})
		mode := "invite"
		if r.form.Discoverability == "listed" {
			mode = "listed"
		} else if r.form.JoinPolicy == "open" {
			mode = "link"
		}
		a.roomPolicyCards(c, "加入方式", mode, [][3]string{
			{"invite", "仅限邀请", "不在大厅展示，受邀成员使用有效邀请链接加入。"},
			{"link", "链接加入", "不在大厅展示，已登录用户可通过房间链接加入。"},
			{"listed", "公开展示", "展示在大厅公开列表中，已登录用户可直接加入。"},
		}, disabled, func(value string) {
			r.form.Discoverability, r.form.JoinPolicy = "unlisted", "open"
			if value == "invite" {
				r.form.JoinPolicy = "invite"
			} else if value == "listed" {
				r.form.Discoverability = "listed"
			}
		})
		policy := r.form.VisibilityPolicy
		if policy == "" {
			policy = "hidden"
		}
		ui.Column(c).FillWidth().Gap(12).Children(func() {
			a.roomPolicyCards(c, "成员显示规则", policy, [][3]string{
				{"online", "不允许隐藏状态", "成员只能正常显示，在线时出现在在线列表中。"},
				{"offline", "允许显示为离线", "成员可选择正常显示或显示为离线，不能从成员列表隐藏。"},
				{"hidden", "允许完全隐藏", "成员可选择正常显示、显示为离线或从成员列表隐藏。"},
			}, disabled, func(value string) { r.form.VisibilityPolicy = value })
			a.roomFieldHint(c, "规则同样适用于房主。收紧规则后，不符合新规则的成员会暂停收发，确认新状态后才能继续；不会自动改为在线。")
		})
	})
}
func (a *desktop) roomFieldHint(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
}
func (a *desktop) roomPolicyCards(c *ui.Context, title, value string, options [][3]string, disabled bool, choose func(string)) {
	ui.Column(c.Key(title)).Label(title).Role(ui.RoleRadioGroup).FillWidth().Children(func() {
		ui.Text(c, title).FontSize(15).FontWeight(600).Margin(0, 0, 12, 0)
		for index, option := range options {
			selected := option[0] == value
			b := ui.ButtonBase(c.Key(option[0])).Label(option[1]).Role(ui.RoleRadio).Checked(selected).TabStop(selected).FillWidth().Margin(8, 0, 0, 0).Padding(14, 16).Radius(a.radius(6)).Border(1, alpha(a.theme.Text, .12)).Disabled(disabled).Transition(hoverMotion(150)).OnClick(func() { choose(option[0]) })
			if selected {
				b.BorderColor(alpha(a.theme.Accent, .65)).Background(alpha(a.theme.Accent, .06))
			} else if b.Hovered() {
				b.Background(alpha(a.theme.Text, .04))
			}
			if a.rooms.policyFocus == title+option[0] {
				b.Focus()
				a.rooms.policyFocus = ""
			}
			for _, key := range []ui.Key{ui.KeyLeft, ui.KeyUp, ui.KeyRight, ui.KeyDown} {
				b.OnShortcut(0, key, func() {
					if disabled {
						return
					}
					delta := 1
					if key == ui.KeyLeft || key == ui.KeyUp {
						delta = -1
					}
					next := options[(index+delta+len(options))%len(options)][0]
					choose(next)
					a.rooms.policyFocus = title + next
				})
			}
			b.Children(func() {
				ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
					ring := ui.Box(c).Size(16, 16).Shrink(0).Margin(3, 0, 0, 0).Radius(8).Border(1, a.theme.TextMuted).Center()
					if selected {
						ring.BorderColor(a.theme.Accent)
						ring.Children(func() { ui.Box(c).Size(8, 8).Radius(4).Background(a.theme.Accent) })
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c, option[1]).FontSize(14).FontWeight(500).LineHeight(1.5).Wrap()
						ui.Text(c, option[2]).FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
					})
				})
			})
		}
	})
}

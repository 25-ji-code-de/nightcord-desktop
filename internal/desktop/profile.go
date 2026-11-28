package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) profileAvatar(c *ui.Context, m member, size float32) {
	ui.ButtonBase(c).Label("查看资料 "+m.name).Tooltip("查看 "+m.name+" 的资料").Size(size, size).Shrink(0).Radius(a.radius(size / 2)).
		OnClick(func() { a.profile = m; a.profileOpen = true; a.voiceOpen = false }).Children(func() { a.avatar(c, m, size) })
}

func (a *desktop) profileDialog(c *ui.Context) {
	a.dialog(c, "profile-dialog", &a.profileOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 18, .62))
		width, _ := c.Size()
		m := a.profile
		panel.Label("个人资料卡").Width(min(float32(420), width-32)).Radius(a.radius(24)).Background(a.colors.navigation).Transition(profileMotion()).Children(func() {
			ui.Column(c).Padding(20).Gap(14).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "个人资料").FontSize(12).TextColor(a.theme.TextMuted).Grow(1)
					ui.Button(c, "关闭").Label("关闭个人资料").Height(26).OnClick(func() { a.profileOpen = false })
				})
				ui.Row(c).Gap(16).AlignItems(ui.Center).Children(func() {
					a.avatar(c, m, 68)
					ui.Column(c).Gap(8).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, m.name).FontSize(24).Bold().SingleLine().MinWidth(0)
							verifiedBadge(c, m.profile)
						})
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							dot := a.colors.online
							if !a.memberOnline(m.id) {
								dot = a.theme.TextMuted
							}
							ui.Box(c).Size(7, 7).Radius(a.radius(4)).Background(dot)
							status := "在线 · 在 # " + a.roomName
							if !a.memberOnline(m.id) {
								status = "离线 · 在 # " + a.roomName
							}
							if len(a.members) > 0 && m.id == a.members[0].id && a.visibility.value == "hidden" {
								status = "已从成员列表隐藏"
							}
							if m.id == "nako" {
								status = "AI 助手 · 尚未连接"
							}
							ui.Text(c, status).FontSize(12).TextColor(a.theme.TextMuted)
						})
					})
				})
				ui.Divider(c)
				ui.Text(c, "关于我").Bold().FontSize(12)
				bio := map[string]string{"k": "在 25 时，继续把想传达的心情写成曲子。", "yuki": "正在听新曲。", "ena": "绘画中，稍后回来。", "amia": "一起完成今天的作业吧。", "nako": "房间里的 AI 助手，服务接入后可回答提问。"}[m.id]
				if a.live {
					bio = m.profile.Bio
					if bio == "" {
						bio = "还没有填写个性签名。"
					}
				}
				ui.Text(c, bio).FontSize(14).LineHeight(1.6)
				a.muted(c, "Nightcord · # 作业")
				ui.Row(c).Gap(8).Wrap().Children(func() {
					if m.id == a.members[0].id {
						ui.Button(c, "外观设置").OnClick(func() { a.profileOpen = false; a.settingsOpen = true })
						if m.profile.Authenticated || a.oauth != nil {
							ui.Button(c, "编辑资料").OnClick(func() { a.openLink(c, passBase+"/settings") })
							if a.oauth != nil {
								ui.Button(c, "退出登录").Disabled(a.authBusy).OnClick(a.logoutOAuth)
							}
						} else {
							ui.Button(c, "登录 SEKAI Pass").OnClick(func() { a.profileOpen = false; a.loginOpen = true; a.startOAuth(c) })
						}
					} else {
						ui.PrimaryButton(c, "提及成员").Label("资料卡提及").OnClick(func() { a.profileOpen = false; a.insertMention(m, c) })
						a.followMember(c, m)
						if a.devFeatures {
							ui.Button(c, "发送私信").Disabled(a.pass == nil || !m.profile.Authenticated).OnClick(func() { a.profileOpen = false; a.createDM(m) })
						}
					}
				})
			})
		})
	})
}

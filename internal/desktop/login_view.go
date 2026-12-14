package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) loginDialog(c *ui.Context) {
	a.dialog(c, "login", &a.loginOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 18, .65))
		width, height := c.Size()
		panel.Label("加入 Nightcord").Width(min(float32(478), width-32)).MaxHeight(height - 32).Padding(48).Radius(a.radius(24)).Background(a.colors.navigation).Transition(profileMotion()).Children(func() {
			ui.Column(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["channel"]).Size(60, 60).Margin(0, 0, 8, 0)
				ui.Text(c, "Nightcord").FontSize(24).FontWeight(700)
				ui.Text(c, "请输入你的昵称以加入").FontSize(14).TextColor(a.theme.TextMuted)
				ui.TextInput(c, &a.nickname).Label("昵称").Placeholder("昵称").FillWidth().Height(50).Disabled(a.authBusy || a.oauth != nil).OnSubmit(func() {
					if !a.authBusy && a.oauth == nil {
						a.connect()
					}
				})
				if a.connectionError != "" {
					ui.Text(c, a.connectionError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
				}
				label := "进入 Nightcord"
				if a.connecting {
					label = "正在连接…"
				}
				if a.oauth != nil {
					label = "恢复 SEKAI Pass 连接"
				}
				ui.PrimaryButton(c, label).FillWidth().Height(48).Disabled(a.connecting || a.authBusy || a.oauth == nil && strings.TrimSpace(a.nickname) == "").OnClick(a.connect)
				ui.Button(c, "使用 SEKAI Pass 登录").FillWidth().Height(44).Disabled(a.authBusy).OnClick(func() { a.startOAuth(c) })
				ui.Button(c, "在系统浏览器中登录").FillWidth().Height(32).Disabled(a.authBusy && a.authFlow == nil).OnClick(func() { a.startOAuthMode(c, true) })
				if a.authCancel != nil {
					ui.Button(c, "取消登录").OnClick(a.cancelOAuth)
				} else if a.oauth != nil {
					ui.Button(c, "退出 SEKAI Pass").Disabled(a.authBusy).OnClick(a.logoutOAuth)
				}
				if a.authStatus != "" {
					ui.Text(c, a.authStatus).FontSize(12).TextColor(a.theme.TextMuted)
				}
				if a.authError != "" {
					ui.Text(c, a.authError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
				}
			})
		})
	})
}

func (a *desktop) connectionLabel() string {
	if a.connecting {
		return "连接中…"
	}
	if a.connected {
		return ""
	}
	if a.live {
		return "连接已断开"
	}
	return ""
}

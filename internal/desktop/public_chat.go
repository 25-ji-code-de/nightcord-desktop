package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) chat(c *ui.Context) {
	if !a.devFeatures && a.managedChat.auth != nil {
		return
	}
	titleHeight := chatHeaderHeight(c)
	ui.Column(c.Key("chat")).Label("聊天主区").Hidden(a.panel != "chat").Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c).Label("聊天标题栏").DragWindow().Height(titleHeight).Shrink(0).Padding(0, 16, 0, a.mobileSize(16, 8)).Gap(0).AlignItems(ui.Center).
			Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
			if a.mobile {
				toggle := a.iconButton(c, "drawer-toggle", "menu", "切换成员列表", 44, 24).Margin(0, 4, 0, 0).OnClick(func() { a.drawerOpen = true })
				if a.panel == "chat" {
					toggle.Bind(&a.drawerToggle)
				}
			}
			ui.Icon(c, icons["channel"]).Size(24, 24).Margin(0, 10)
			ui.Text(c, a.publicRoomName()).Label("当前房间名称").FontWeight(600).FontSize(16).SingleLine().MinWidth(0)
			ui.Spacer(c)
			if status := a.connectionLabel(); status != "" {
				ui.Text(c, status).FontSize(12).TextColor(a.theme.TextMuted).SingleLine().MinWidth(0)
			}
			ui.Row(c).Shrink(0).Gap(a.mobileSize(16, 8)).Margin(0, 0, 0, a.mobileSize(12, 4)).AlignItems(ui.Center).Children(func() {
				if a.panel == "chat" {
					a.voiceToolbar(c)
				}
				if !a.mobile || a.window != nil {
					a.windowButtons(c)
				}
			})
		})
		a.prepareFolds("public:"+a.activeScope, a.messages)
		a.observeReading(c)
		a.reading.rows = map[int]ui.Rect{}
		ui.Column(c.Key("chat-log-area")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			list := ui.List(c.Key("messages"), &a.list, len(a.messages), func(i int) {
				ui.Column(c.Key(a.messages[i].id)).FillWidth().Children(func() {
					if i == 0 {
						a.publicHistoryControls(c)
					}
					a.foldRow(c, a.messages[i].id, func() { a.messageRow(c, a.messages[i]) })
				})
			}).Label("消息列表").TrackScroll(&a.reading.scroll).Fill().Padding(a.mobileSize(16, 12), 0).Gap(2)
			a.reading.bounds = list.Bounds()
			a.readingTop(c)
		})
		ui.Box(c.Key("reading-anchor")).Height(0).FillWidth().Children(func() { a.readingBottom(c) })
		a.messageComposer(c)
	})
}

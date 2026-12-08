package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// main stores its OAuth return destination in sessionStorage. Native OAuth
// returns to this process, so the invitation stays in memory only, never state.json.
type roomDestination struct{ id, secret, server, origin string }

func (a *desktop) enterRoomDestination(id, secret string) {
	if !managedRoomID.MatchString(id) || secret != "" && !roomSecret.MatchString(secret) {
		return
	}
	if a.guardRoomNavigation(func() { a.enterRoomDestination(id, secret) }) {
		return
	}
	a.captureReading()
	a.persist()
	a.profileOpen = false
	a.closeProfileCard()
	a.closeManagedChat()
	r := &a.rooms
	if r.job != nil {
		r.job.cancel()
		r.job = nil
	}
	r.admin = roomAdminState{}
	r.current, r.confirm = nil, nil
	r.screen, r.role, r.problem, r.notice = "entry", "", "", ""
	r.joinID, r.joinSecret, r.previewSecret, r.generatedSecret, r.generatedInviteID = id, "", "", "", ""
	r.enterID = id
	a.panel, a.loginOpen, a.drawerOpen = "rooms", false, false
	a.roomDestination = &roomDestination{id: id, secret: secret, server: strings.TrimRight(a.serverURL, "/"), origin: r.origin}
	a.resumeRoomDestination()
}

func (a *desktop) resumeRoomDestination() {
	p := a.roomDestination
	if p == nil {
		return
	}
	if a.panel != "rooms" || p.server != strings.TrimRight(a.serverURL, "/") {
		a.roomDestination = nil
		return
	}
	if a.pass == nil || a.rooms.job != nil {
		return
	}
	if a.pass.server != p.server {
		a.roomDestination = nil
		return
	}
	r := &a.rooms
	r.auth, r.origin = a.pass, p.origin
	r.screen, r.enterID, r.joinID = "entry", p.id, p.id
	r.joinSecret = p.secret
	if r.config.Mode == "" {
		a.roomsDo("config", "", nil)
		return
	}
	if r.config.Mode != "on" && r.config.Mode != "read-only" {
		a.roomDestination = nil
		r.problem = "用户房间暂未开放"
		return
	}
	a.roomDestination = nil
	if p.secret != "" {
		a.roomsDo("preview", p.id, nil)
	} else {
		a.roomsDo("get", p.id, nil)
	}
}

var roomLockIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M7 10V7a5 5 0 0 1 10 0v3M5 10h14v11H5zM12 14v3"/></svg>`))

func (a *desktop) roomEntryBack(c *ui.Context, label string, action func()) {
	b := ui.ButtonBase(c).Label(label).MinHeight(a.mobileSize(36, 44)).Padding(8, a.mobileSize(12, 4)).TextColor(a.theme.TextMuted).Radius(a.radius(6)).OnClick(action).FocusRingColor(a.theme.Accent).Transition(hoverMotion(150))
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .08))
	}
	b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["format-chevron-left"]).Size(20, 20)
			ui.Text(c, label).FontSize(13).LineHeight(1.4)
		})
	})
}

func (a *desktop) roomEntryView(c *ui.Context) {
	r := &a.rooms
	title := "用户房间"
	if r.screen == "create" {
		title = "创建房间"
	}
	ui.Column(c).Label("房间加入页面").Fill().MinWidth(0).Children(func() {
		ui.Row(c).Height(chatHeaderHeight(c)).Shrink(0).DragWindow().Padding(0, a.mobileSize(24, 12)).Gap(a.mobileSize(12, 8)).AlignItems(ui.Center).Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
			a.iconButton(c, "entry-menu", "menu", "切换成员列表", a.mobileSize(36, 44), 22).Bind(&a.drawerToggle).OnClick(func() { a.drawerOpen = true })
			if !a.mobile {
				ui.Icon(c, icons["rooms"]).Size(20, 20).TextColor(a.colors.icon)
			}
			heading := ui.Text(c, title).FontSize(a.mobileSize(16, 15)).FontWeight(600).SingleLine().MinWidth(0)
			if a.mobile {
				heading.Grow(1)
			}
			a.roomEntryBack(c, "返回大厅", a.openRoomLobby)
			if !a.mobile {
				ui.Box(c).Grow(1)
				a.roomEntryBack(c, "返回官方频道", func() { a.goChat(false) })
			}
			a.windowButtons(c)
		})
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1104).AlignSelf(ui.Center).Padding(a.mobileSize(32, 24), a.mobileSize(32, 20), a.mobileSize(40, 28), a.mobileSize(32, 20)).Gap(16).Children(func() {
				a.roomAdminFeedback(c)
				ui.Column(c).Label("房间加入状态").FillWidth().Padding(a.mobileSize(52, 36), a.mobileSize(20, 16)).Gap(12).AlignItems(ui.Center).Border(1, ui.Transparent).Radius(a.radius(8)).Draw(func(p *ui.Painter, r ui.Rect) { p.StrokeDashed(r, alpha(a.theme.Text, .16), a.radius(8), 1) }).Children(func() {
					icon := icons["room-chat"]
					heading, detail := "用户房间", "正在加载房间…"
					if a.pass == nil {
						icon = roomLockIcon
						heading, detail = "登录后使用房间功能", "创建或加入用户房间需要登录 SEKAI Pass。"
					} else if r.current != nil {
						heading = r.current.Name
						detail = r.current.Description
						if detail == "" {
							detail = "加入后可查看房间历史消息。"
						}
					} else if r.problem != "" {
						detail = "请核对房间链接或稍后重试。"
					}
					ui.Icon(c, icon).Size(32, 32).Margin(0, 0, 4, 0).TextColor(a.colors.icon)
					ui.Text(c, heading).FontSize(16).FontWeight(500).Wrap().TextAlign(ui.Center)
					ui.Text(c, detail).FontSize(13).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap().TextAlign(ui.Center).MaxWidth(494)
					if a.pass == nil {
						a.roomButton(c, "使用 SEKAI Pass 登录", true).Padding(8, 16).Margin(8, 0, 0, 0).OnClick(a.openConnection)
					} else if r.current != nil && r.role == "" {
						a.roomButton(c, "确认加入", true).Margin(8, 0, 0, 0).Disabled(r.job != nil || r.config.Mode != "on" || r.current.Status != "active").OnClick(func() {
							if r.previewSecret != "" {
								a.roomsDo("accept", r.current.ID, map[string]string{"secret": r.previewSecret})
							} else {
								a.roomsDo("join", r.current.ID, map[string]any{})
							}
						})
					} else if r.problem != "" && managedRoomID.MatchString(r.enterID) {
						a.roomButton(c, "重试", false).OnClick(func() { a.enterRoomDestination(r.enterID, r.joinSecret) })
					}
				})
			})
		})
	})
}

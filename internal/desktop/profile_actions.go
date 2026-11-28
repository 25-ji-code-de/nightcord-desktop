package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

func (a *desktop) canRefreshProfile() bool {
	if a.managedChat.auth != nil {
		return a.managedChat.auth == a.pass && a.managedChat.ready && a.managedChat.conn != nil && a.managedChat.conn.refresh != nil
	}
	return a.connected && a.client != nil && a.client.refreshNow != nil && a.client.refreshToken != nil
}
func (a *desktop) refreshProfile() {
	if !a.canRefreshProfile() {
		return
	}
	if d := &a.managedChat; d.auth != nil {
		select {
		case d.conn.refresh <- struct{}{}:
		default:
		}
		return
	}
	n := a.client
	n.mu.Lock()
	conn, ready := n.conn, n.ready
	n.mu.Unlock()
	if conn == nil || !ready {
		return
	}
	select {
	case n.refreshNow <- conn:
	default:
	}
}
func (a *desktop) openGuestName() {
	if !a.ownProfile(a.profile) || a.profile.profile.Authenticated || a.oauth != nil || a.connecting {
		return
	}
	a.profileOpen = false
	a.profileView.nameOpen = true
	a.profileView.name = a.profile.name
	a.profileView.nameError = ""
	a.profileView.nameOwner = a.profile.id
	a.profileView.nameServer = a.serverURL
}
func (a *desktop) saveGuestName() {
	p := &a.profileView
	if a.oauth != nil || a.pass != nil || a.serverURL != p.nameServer || len(a.members) == 0 || a.members[0].id != p.nameOwner {
		p.nameError = "身份已变化，请重新打开资料。"
		return
	}
	if a.connecting {
		p.nameError = "正在连接，请稍后重试。"
		return
	}
	name := strings.TrimSpace(p.name)
	if name == "" {
		p.nameError = "请输入昵称"
		return
	}
	if utf16Length(name) > 32 {
		p.nameError = "昵称太长了，请控制在 32 个字符以内"
		return
	}
	if name == a.nickname {
		p.nameOpen = false
		return
	}
	a.nickname = name
	// Reconnect with the existing signed guest cookie, just like main setUser.
	// Preserve drafts/history through the unchanged server/room/identity scope.
	a.captureReading()
	saved := a.guestSessions[a.serverURL]
	saved.Nickname = name
	a.guestSessions[a.serverURL] = saved
	a.persist()
	p.nameOpen = false
	if a.live {
		a.connect()
	} else {
		a.members[0] = memberFor(serverUser{ID: p.nameOwner, Name: name})
	}
}
func (a *desktop) guestNameDialog(c *ui.Context) {
	if a.profileView.nameWasOpen && !a.profileView.nameOpen {
		a.composer.Focus(c)
	}
	a.profileView.nameWasOpen = a.profileView.nameOpen
	a.dialog(c, "guest-name-dialog", &a.profileView.nameOpen, func(backdrop, panel ui.Element) {
		width, height := c.Size()
		padding := float32(48)
		if width <= 480 {
			padding = 24
		}
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		panel.Label("修改昵称").Width(min(float32(478), width-32)).MaxHeight(height - 32).Padding(padding).Radius(a.radius(24)).Background(a.settingsPanelColor()).Transition(profileMotion()).Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(height - 34 - 2*padding).Children(func() {
				ui.Column(c).FillWidth().Gap(16).Children(func() {
					ui.Text(c, "修改昵称").FontSize(24).FontWeight(700).TextAlign(ui.Center)
					ui.Text(c, "想要换个新名字吗？").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).TextAlign(ui.Center)
					input := ui.TextInput(c, &a.profileView.name).Label("新访客昵称").Placeholder("昵称").FillWidth().MinHeight(50).Padding(12, 16).Background(a.settingsInputColor()).Border(1, alpha(a.theme.Text, .2)).Radius(a.radius(12)).OnSubmit(a.saveGuestName).OnChange(func() { a.profileView.nameError = "" })
					mounted := ui.Local(input, "mounted", func() bool { return false })
					if !*mounted {
						input.Focus()
						*mounted = true
					}
					if a.profileView.nameError != "" {
						ui.Text(c, a.profileView.nameError).Role(ui.RoleAlert).Label("昵称错误").FontSize(12).TextColor(ui.Hex("#FFADB7")).Wrap()
					}
					a.profileAction(c, "确认修改", "edit", true, false).Disabled(a.connecting).OnClick(a.saveGuestName)
					a.profileAction(c, "取消修改", "close", false, true).OnClick(func() { a.profileView.nameOpen = false })
				})
			})
		})
	})
}

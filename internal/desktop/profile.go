package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type profileViewState struct {
	nameErrorSequence                      int
	nameFocusInput                         bool
	nameInput                              ui.Handle
	scope, known, snapshot, status         string
	identity                               bool
	nameOpen, nameWasOpen                  bool
	name, nameError, nameOwner, nameServer string
}

// Match main's HTTPS-only, credential-free profile image policy.
func safeAvatarURL(raw string) string {
	source, err := browserURL(raw)
	if err != nil || !strings.HasPrefix(source, "https://") {
		return ""
	}
	return source
}

// Keep refreshed presentation separate from immutable protocol session bindings.
func (a *desktop) accountMember() member {
	if a.pass != nil {
		if a.accountProfile.ID == a.pass.profile.ID {
			return memberFor(a.accountProfile)
		}
		return memberFor(a.pass.profile.serverUser())
	}
	if len(a.members) > 0 {
		return a.members[0]
	}
	return memberFor(serverUser{Name: "访客"})
}
func (a *desktop) ownProfile(m member) bool {
	if m.id == "" {
		return false
	}
	if a.pass != nil {
		return m.id == a.pass.profile.ID
	}
	return len(a.members) > 0 && m.id == a.members[0].id
}
func (a *desktop) showProfile(snapshot member, fromMessage bool) {
	a.ensureFriends()
	a.clearSharedProfile()
	a.friends.profile = nil
	a.friends.resolved = false
	resolved, current, known := snapshot, false, false
	if a.managedChat.auth != nil {
		for _, m := range a.managedChat.members {
			if m.ID == snapshot.id && snapshot.id != "" {
				resolved = memberFor(m.roomProfile.serverUser())
				current = true
				break
			}
		}
	} else {
		for _, m := range a.members {
			if m.id == snapshot.id && snapshot.id != "" {
				resolved = m
				current = true
				break
			}
		}
		if !current {
			for _, m := range a.knownMembers {
				if m.id == snapshot.id && snapshot.id != "" {
					resolved = m
					known = true
					break
				}
			}
		}
	}
	if a.pass != nil && snapshot.id == a.pass.profile.ID && a.accountProfile.ID == snapshot.id {
		resolved = memberFor(a.accountProfile)
		current = true
		known = false
	}
	a.profileView = profileViewState{scope: a.currentAlertScope()}
	if known {
		a.profileView.known = "最后已知资料"
	}
	if fromMessage && !current && !known {
		a.profileView.snapshot = "发送时昵称"
	} else if fromMessage && snapshot.name != resolved.name {
		a.profileView.snapshot = "发送时昵称：" + snapshot.name
	}
	a.profile, a.profileOpen, a.voiceOpen = resolved, true, false
	if socialID(resolved.id) && !a.ownProfile(resolved) {
		p := resolved.profile
		person := friendPerson{Profile: roomProfile{ID: p.ID, DisplayName: p.Name, Username: p.Username, AvatarURL: p.AvatarURL, Bio: p.Bio, Authenticated: p.Authenticated}}
		a.friends.profile = &person
		if a.pass != nil {
			a.friendsDo("relationship", person, "")
		}
	}
}
func (a *desktop) profileAvatar(c *ui.Context, m member, size float32) {
	ui.ButtonBase(c).Label("查看资料 "+m.name).Tooltip("查看 "+m.name+" 的资料").Size(size, size).Shrink(0).Radius(a.radius(size / 2)).OnClick(func() { a.showProfile(m, false) }).Children(func() { a.avatar(c, m, size) })
}

func (a *desktop) profileAction(c *ui.Context, label, icon string, primary, quiet bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).FillWidth().MinWidth(0).MinHeight(44).Padding(12, 16).Radius(a.radius(12)).Border(1, ui.Transparent).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Center().Transition(hoverMotion(150))
	ink, bg := a.theme.Text, ui.RGBA(255, 255, 255, .05)
	weight := 500
	if quiet {
		ink, bg = a.theme.TextMuted, ui.Transparent
	}
	if primary {
		ink, bg = a.settingsInputColor(), a.theme.Accent
		weight = 600
		b.MinHeight(48).BorderColor(bg)
	}
	if b.Hovered() {
		if primary {
			bg = a.theme.AccentHover
		} else {
			ink, bg = a.theme.Text, ui.RGBA(255, 255, 255, .08)
		}
	}
	if b.Pressed() {
		if primary {
			bg = a.theme.Accent
		} else {
			bg = alpha(a.theme.Accent, .16)
		}
	}
	return b.Background(bg).Children(func() {
		ui.Row(c).MinWidth(0).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, profileIcons[icon]).Size(18, 18).Shrink(0).TextColor(ink)
			ui.Text(c, label).MinWidth(0).FontSize(14).FontWeight(weight).LineHeight(1.5).TextColor(ink).Wrap()
		})
	})
}
func (a *desktop) profilePreferences(c *ui.Context, m member, inset float32) {
	if a.profileView.scope == "" {
		a.profileView.scope = a.currentAlertScope()
	}
	scope := a.profileView.scope
	p := a.alertsFor(scope)
	ui.Column(c.Key("profile-preferences")).FillWidth().Padding(0, inset).Children(func() {
		ui.Column(c).FillWidth().Padding(20, 0, 16, 0).BorderWidth(1, 0, 0, 0).BorderColor(a.settingsDividerColor()).Children(func() {
			ui.Text(c, "关注动态").FontSize(13).FontWeight(600).LineHeight(0)
			ui.Text(c, "仅提醒这个聊天室中的上线与下线。").FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(4, 0, 8, 0).Wrap()
			for _, online := range []bool{true, false} {
				label := "下线时提醒我"
				if online {
					label = "上线时提醒我"
				}
				follow := p.Followed[m.id]
				checked := follow.Offline
				if online {
					checked = follow.Online
				}
				toggle := ui.ButtonBase(c.Key(label)).Label(label).Role(ui.RoleSwitch).Checked(checked).Disabled(scope != a.currentAlertScope()).FillWidth().MinHeight(44).Padding(8, 0).FocusRingColor(a.theme.Accent).OnClick(func() {
					if scope != a.currentAlertScope() {
						return
					}
					f := p.Followed[m.id]
					f.Name = m.name
					if online {
						f.Online = !f.Online
					} else {
						f.Offline = !f.Offline
					}
					if !f.Online && !f.Offline {
						delete(p.Followed, m.id)
					} else {
						p.Followed[m.id] = f
					}
					a.saveAlertSettings()
					a.profileView.status = "已保存关注设置。"
					if a.storageError != "" {
						a.profileView.status = "无法保存，关注仅在当前页面保留。"
					}
					if p.Presence == "off" {
						a.profileView.status += " 当前已关闭成员动态，请在设置中开启。"
					}
				}).Children(func() {
					ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).FontSize(13).FontWeight(500).LineHeight(1.6).Grow(1).MinWidth(0).Wrap()
						a.settingsSwitch(c, checked)
					})
				})
				if !online {
					toggle.BorderWidth(1, 0, 0, 0).BorderColor(a.settingsDividerColor())
				}
			}
			ui.Text(c, "短暂掉线不会提醒。声音可在设置中调整。").FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(8, 0, 0, 0).Wrap()
			if a.profileView.status != "" {
				ui.Text(c, a.profileView.status).Label("关注设置状态").Role(ui.RoleStatus).FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(8, 0, 0, 0).Wrap()
			}
		})
	})
}

var profileIcons = func() map[string]*ui.SVG {
	paths := map[string]string{"card": "M3 5h18v14H3zM7 9h3v3H7zM14 9h3M14 13h3M7 16h10", "friends": "M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8M20 8v6M17 11h6", "close": "M18 6 6 18M6 6l12 12", "edit": "m16 3 5 5M3 21l5-1L20 8a3.54 3.54 0 0 0-5-5L3 15v6Z", "refresh": "M3 12a9 9 0 0 1 15.36-6.36L21 8M21 3v5h-5M21 12a9 9 0 0 1-15.36 6.36L3 16M8 16H3v5", "logout": "M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9", "login": "M15 5h4v14h-4M8 8l4 4-4 4M3 12h9", "message": "M21 15a3 3 0 0 1-3 3H7l-4 3V6a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v9Z", "chevron": "m8 10 4 4 4-4"}
	icons := map[string]*ui.SVG{}
	for key, path := range paths {
		icons[key] = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
	}
	return icons
}()

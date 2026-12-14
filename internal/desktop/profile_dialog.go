package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) profileDialog(c *ui.Context) {
	if a.profileOpen && a.profileView.scope != "" && a.profileView.scope != a.currentAlertScope() {
		a.profileOpen = false
	}
	a.dialog(c, "profile-dialog", &a.profileOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		width, height := c.Size()
		inset, size, titleSize := float32(32), float32(64), float32(24)
		if width <= 480 {
			inset, size, titleSize = 24, 56, 20
		}
		m, own := a.profile, a.ownProfile(a.profile)
		panel.Label("个人资料卡").Width(min(float32(400), width-32)).MaxHeight(height-32).Radius(a.radius(24)).Border(1, a.settingsDividerColor()).Background(a.settingsPanelColor()).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, .5)).Transition(profileMotion()).Children(func() {
			if a.friends.sharedOverlay && !a.friends.resolved {
				a.profileLookup(c, inset, height)
				return
			}
			ui.Scroll(c.Key("profile-scroll")).FillWidth().MaxHeight(height - 34).Children(func() {
				ui.Column(c).FillWidth().Children(func() {
					a.profileHeader(c, m, own, inset, size, titleSize)
					a.profileBio(c, m, inset)
					a.profileControls(c, m, own, inset)
					a.profileIdentity(c, m, own, inset)
					a.profileCloseButton(c)
				})
			})
		})
	})
	a.guestNameDialog(c)
}

func (a *desktop) profileCloseButton(c *ui.Context) {
	close := ui.ButtonBase(c.Key("profile-close")).Label("关闭个人资料").Tooltip("关闭").Absolute().Top(12).Right(12).Size(44, 44).Radius(a.radius(22)).Center().FocusRingColor(a.theme.Accent).OnClick(func() { a.profileOpen = false })
	ink := a.theme.TextMuted
	rotation := float32(0)
	scale := float32(1)
	if close.Hovered() {
		ink = a.theme.Text
		rotation = 90
		close.Background(ui.RGBA(255, 255, 255, .08))
	}
	if close.Pressed() {
		scale = .94
	}
	if c.Preferences().ReduceMotion {
		rotation = 0
		scale = 1
	}
	close.Children(func() {
		ui.Icon(c, profileIcons["close"]).Size(20, 20).TextColor(ink).Rotate(close.AnimateWith("rotation", rotation, 200*time.Millisecond, ui.CubicBezier(.2, .8, .2, 1))).Scale(close.Animate("scale", scale, 200*time.Millisecond), close.Animate("scale-y", scale, 200*time.Millisecond))
	})
}

func (a *desktop) profileLookup(c *ui.Context, inset, height float32) {
	ui.Scroll(c.Key("profile-lookup-scroll")).FillWidth().MaxHeight(height - 34).Children(func() {
		ui.Column(c.Key("profile-lookup")).FillWidth().Padding(32, inset).Gap(16).Children(func() {
			ui.Text(c, "成员资料").FontSize(20).Bold().Margin(0, 40, 0, 0)
			status := a.friends.status
			if a.friends.job != nil {
				status = "正在加载个人资料……"
			}
			ui.Text(c, status).Role(ui.RoleStatus).FontSize(14).LineHeight(1.7).Wrap()
			if a.friends.job == nil {
				a.socialButton(c, "重试加载资料", true).OnClick(func() {
					a.friendsDo("shared", friendPerson{Profile: roomProfile{ID: a.friends.sharedID}}, "")
				})
			}
		})
	})
	a.profileCloseButton(c)
}

func (a *desktop) profileHeader(c *ui.Context, m member, own bool, inset, size, titleSize float32) {
	ui.Column(c.Key("profile-header")).FillWidth().Padding(32, inset, 24, inset).Children(func() {
		label := "成员资料"
		if own {
			label = "我的资料"
		}
		ui.Text(c, label).FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted).Margin(0, 32, 20, 0)
		ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(size, size).Shrink(0).Radius(a.radius(size/2)).Shadow(0, 0, 0, 4, ui.RGBA(255, 255, 255, .05)).Children(func() { a.avatarText(c, m, size, 24) })
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, m.name).Label("资料姓名").FontSize(titleSize).FontWeight(700).LineHeight(1.3).Wrap().MinWidth(0)
					verifiedBadge(c, m.profile)
				})
				for _, note := range []string{a.profileView.known, a.profileView.snapshot} {
					if note != "" {
						ui.Text(c, note).FontSize(13).LineHeight(1.5).TextColor(a.theme.TextMuted).Margin(6, 0, 0, 0).Wrap()
					}
				}
				if m.profile.Username != "" {
					ui.Text(c, "@"+m.profile.Username).FontSize(13).LineHeight(1.5).TextColor(a.theme.TextMuted).Margin(6, 0, 0, 0).Wrap()
				}
			})
		})
	})
}

func (a *desktop) profileBio(c *ui.Context, m member, inset float32) {
	ui.Column(c.Key("profile-body")).FillWidth().Padding(0, inset, 20, inset).Children(func() {
		ui.Text(c, "个性签名").FontSize(12).FontWeight(500).LineHeight(1.5).TextColor(a.theme.TextMuted).Margin(0, 0, 8, 0)
		bio := m.profile.Bio
		empty := bio == ""
		if empty {
			if m.profile.Authenticated {
				bio = "还没有填写个性签名。"
			} else {
				bio = "您的访客资料存储在此设备中；清除本地数据或更换设备后，资料将会更改。登录 SEKAI Pass 即可在不同设备上使用同一账号并显示您的头像和签名。"
			}
		}
		b := ui.Text(c, bio).FontSize(14).LineHeight(1.7).Wrap()
		if empty {
			b.TextColor(a.theme.TextMuted)
		}
	})
}

func (a *desktop) profileControls(c *ui.Context, m member, own bool, inset float32) {
	if own || m.profile.Authenticated && a.pass != nil && a.dmAvailable() {
		ui.Column(c.Key("profile-actions")).FillWidth().Padding(0, inset, 20, inset).Gap(8).Children(func() {
			if own && m.profile.Authenticated {
				a.profileAction(c, "分享我的个人资料卡", "card", true, false).OnClick(a.openProfileCard)
				a.profileAction(c, "我的好友 · 添加好友", "friends", false, false).OnClick(func() { a.profileOpen = false; a.openFriends() })
				a.profileAction(c, "编辑 SEKAI Pass 资料", "edit", true, false).OnClick(func() { a.openLink(c, passBase+"/settings") })
				ui.Row(c).FillWidth().Gap(8).Children(func() {
					a.profileAction(c, "同步资料", "refresh", false, false).Grow(1).Basis(0).Disabled(!a.canRefreshProfile()).OnClick(func() { a.profileOpen = false; a.refreshProfile() })
					a.profileAction(c, "退出登录", "logout", false, true).Grow(1).Basis(0).Disabled(a.authBusy || a.oauth == nil).OnClick(a.logoutOAuth)
				})
			} else if own {
				a.profileAction(c, "使用 SEKAI Pass 登录", "login", true, false).Disabled(a.authBusy).OnClick(func() { a.profileOpen = false; a.loginOpen = true; a.startOAuth(c) })
				a.profileAction(c, "修改访客昵称", "edit", false, true).Disabled(a.connecting).OnClick(func() { a.openGuestName() })
			} else if !a.friends.resolved {
				a.profileAction(c, "发私信", "message", true, false).OnClick(func() { a.profileOpen = false; a.createDM(m) })
			}
		})
	}
	if !own && m.profile.Authenticated && socialID(m.id) {
		ui.Column(c.Key("profile-social")).FillWidth().Padding(0, inset, 20, inset).Gap(8).AlignItems(ui.Start).Children(func() {
			if a.friends.profile != nil && a.friends.profile.Profile.ID == m.id {
				a.friendControls(c, *a.friends.profile)
			}
			if a.friends.status != "" {
				ui.Text(c, a.friends.status).FontSize(14).Wrap()
			}
		})
	}
	if !own && m.id != "" {
		a.profilePreferences(c, m, inset)
	}
}

func (a *desktop) profileIdentity(c *ui.Context, m member, own bool, inset float32) {
	ui.Column(c.Key("profile-meta")).FillWidth().Padding(0, inset, 24, inset).Children(func() {
		ui.Box(c).FillWidth().Height(1).Background(a.settingsDividerColor())
		label, idLabel := "访客身份", "访客 ID"
		if m.profile.Authenticated {
			label, idLabel = "账号信息", "SEKAI ID"
		}
		b := ui.ButtonBase(c.Key("profile-identity")).Label(label).Expanded(a.profileView.identity).FillWidth().MinHeight(44).FocusRingColor(a.theme.Accent).FocusRingOffset(4).Radius(a.radius(4)).OnClick(func() { a.profileView.identity = !a.profileView.identity })
		ink := a.theme.TextMuted
		if b.Hovered() {
			ink = a.theme.Text
		}
		b.Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(12).LineHeight(1.5).TextColor(ink).Grow(1)
				rotation := float32(0)
				if a.profileView.identity {
					rotation = 180
				}
				ui.Icon(c, profileIcons["chevron"]).Size(16, 16).TextColor(ink).Rotate(b.AnimateWith("chevron", rotation, 200*time.Millisecond, ui.CubicBezier(.2, .8, .2, 1)))
			})
		})
		if a.profileView.identity {
			ui.Column(c.Key("profile-id-content")).FillWidth().Padding(12, 16).Margin(0, 0, 8, 0).Radius(a.radius(8)).Background(a.settingsInputColor()).Children(func() {
				ui.Text(c, idLabel).FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted).Margin(0, 0, 6, 0)
				id := m.id
				if id == "" {
					id = "未连接"
				}
				ui.Text(c, id).Label("资料账号 ID").Font(referenceMono()).FontSize(12).LineHeight(1.6).Wrap().Selectable()
			})
			// Native baseline shortcuts remain available in supporting details.
			if own {
				a.profileAction(c, "外观设置", "edit", false, true).OnClick(func() { a.profileOpen = false; a.openSettings() })
			} else {
				a.profileAction(c, "提及成员", "message", false, true).Label("资料卡提及").OnClick(func() {
					a.profileOpen = false
					if a.managedChat.auth != nil {
						a.insertManagedText("<$SEKAI:Mention:type=user;display="+encodeDescription(m.name)+":"+m.id+"> ", c)
					} else {
						a.insertMention(m, c)
					}
				})
			}
		}
	})
}

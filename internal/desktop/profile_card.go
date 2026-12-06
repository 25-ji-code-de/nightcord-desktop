package desktop

import (
	"bytes"
	"image"
	"image/png"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type profileCardState struct {
	open     bool
	profile  roomProfile
	auth     *passSession
	server   string
	image    *ui.Bitmap
	png      []byte
	status   string
	started  time.Time
	choosing bool
	// This optional adapter is intentionally absent until a native platform share API is implemented.
	share func(title, link string) error
}

func (a *desktop) closeProfileCard() { a.profileCard = profileCardState{share: a.profileCard.share} }
func (a *desktop) openProfileCard() {
	if a.pass == nil {
		return
	}
	a.ensureFriends()
	p := a.accountMember().profile
	a.profileOpen = false
	a.profileCard = profileCardState{open: true, auth: a.pass, server: a.serverURL, profile: roomProfile{ID: p.ID, DisplayName: p.Name, Username: p.Username, AvatarURL: p.AvatarURL, Bio: p.Bio, Authenticated: true}, started: time.Now(), share: a.profileCard.share}
	if !a.friends.registered {
		a.friendsDo("register", friendPerson{}, "")
	}
}

// Draw the shareable asset directly with native text shaping. Logical geometry
// follows main's 640×780 canvas; 1.5 scale exports exactly 960×1170 pixels.
func drawProfileCard(p roomProfile, theme *ui.Theme, bg ui.Color, avatar ui.ImageSource) *image.RGBA {
	return ui.Render(func(c *ui.Context) {
		c.SetTheme(theme)
		ui.Box(c).Fill().Background(bg).Children(func() {
			ui.Box(c).Absolute().Left(400).Top(-90).Size(350, 350).Radius(175).Background(alpha(theme.Accent, .12))
			ui.Box(c).Absolute().Left(-118).Top(605).Size(260, 260).Radius(130).Background(alpha(theme.Accent, .12))
			ui.Box(c).Absolute().Left(24).Top(24).Size(592, 732).Border(1, alpha(theme.Accent, .35))
			text := func(value string, x, y, w, size float32, ink ui.Color, lines int) {
				el := ui.Text(c, value).Absolute().Left(x).Top(y).Width(w).FontSize(size).LineHeight(1.3).TextColor(ink).Wrap().MaxLines(lines)
				if value == "NIGHTCORD" {
					el.FontWeight(700)
				} else if value == p.DisplayName || value == "SEKAI ID" {
					el.FontWeight(600)
				}
			}
			text("NIGHTCORD", 56, 49, 528, 20, theme.Accent, 1)
			text("25:00 / FRIEND CARD", 56, 86, 528, 12, theme.TextMuted, 1)
			if avatar != nil {
				ui.Image(c, avatar).Absolute().Left(56).Top(148).Size(96, 96).Fit(ui.Cover).Radius(48)
			} else {
				ui.Box(c).Absolute().Left(56).Top(148).Size(96, 96).Radius(48).Background(theme.Accent).Center().Children(func() { ui.Text(c, memberFor(p.serverUser()).initial).FontSize(38).TextColor(bg) })
			}
			text(p.DisplayName, 56, 265, 528, 34, theme.Text, 2)
			handle := "SEKAI Pass"
			if p.Username != "" {
				handle = "@" + p.Username
			}
			text(handle, 56, 369, 528, 17, theme.TextMuted, 2)
			bio := p.Bio
			if bio == "" {
				bio = "在 Nightcord 结识新的伙伴。"
			}
			text(bio, 56, 440, 528, 20, theme.Text, 3)
			ui.Box(c).Absolute().Left(56).Top(563).Size(528, 1).Background(alpha(theme.TextMuted, .25))
			text("SEKAI ID", 56, 585, 528, 12, theme.TextMuted, 1)
			text(p.ID, 56, 614, 528, 13, theme.Text, 4)
			text("在 Nightcord 中搜索此 ID，即可向我发送好友请求。", 56, 714, 528, 16, theme.Accent, 2)
		})
	}, 640, 780, 1.5)
}
func (a *desktop) profileCardDialog(c *ui.Context) {
	p := &a.profileCard
	if !p.open {
		return
	}
	if p.auth != a.pass || p.server != a.serverURL {
		a.closeProfileCard()
		return
	}
	if p.image == nil && a.friends.registered {
		var avatar ui.ImageSource
		ready := true
		if source := safeAvatarURL(p.profile.AvatarURL); source != "" {
			var err error
			avatar, err = a.localOrNetworkImage(c, source, 256)
			ready = avatar != nil || err != nil || time.Since(p.started) > 3*time.Second
		}
		if ready {
			img := drawProfileCard(p.profile, a.theme, a.settingsPanelColor(), avatar)
			var data bytes.Buffer
			if err := png.Encode(&data, img); err == nil {
				p.png = data.Bytes()
				p.image = ui.NewBitmap(img)
				p.status = "个人资料卡已生成；您可以保存图片或分享链接。"
			} else {
				p.status = "无法生成个人资料卡图片。请重试。"
			}
		} else {
			c.After(50 * time.Millisecond)
		}
	}
	a.dialog(c, "profile-card-dialog", &p.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		width, height := c.Size()
		inset := float32(24)
		if width <= 480 {
			inset = 16
		}
		panel.Label("我的个人资料卡").Width(min(float32(480), width-20)).MaxHeight(height-24).Background(a.settingsPanelColor()).Radius(24).Border(1, a.settingsDividerColor()).Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(height - 26).Children(func() {
				ui.Column(c).FillWidth().Padding(inset).Gap(12).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
						ui.Text(c, "我的个人资料卡").FontSize(22).Bold().Grow(1)
						ui.ButtonBase(c).Label("关闭个人资料卡").Size(44, 44).Radius(12).Center().OnClick(func() { p.open = false }).Children(func() { ui.Text(c, "×").FontSize(28).TextColor(a.theme.TextMuted) })
					})
					if p.image != nil {
						ui.Image(c, p.image).Label("个人资料卡图片").FillWidth().AspectRatio(960.0 / 1170).Fit(ui.Contain).Radius(12)
					}
					ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
						a.socialButton(c, "复制链接", true).Grow(1).Basis(0).Disabled(!a.friends.registered).OnClick(func() {
							link := profileCardLink(p.profile)
							c.WriteClipboardThen(link, func(err error) {
								if !p.open || p.auth != a.pass {
									return
								}
								if err != nil {
									p.status = "请复制下方个人资料卡链接。"
								} else {
									p.status = "链接已复制！快分享给您想建立联系的人吧。"
								}
							})
						})
						a.socialButton(c, "保存图片", false).Grow(1).Basis(0).Disabled(p.image == nil || p.choosing).OnClick(func() { a.saveProfileCard(c) })
						if p.share != nil {
							ui.Button(c, "分享个人资料卡").MinHeight(44).Disabled(!a.friends.registered).OnClick(func() {
								if err := p.share(p.profile.DisplayName+" 的 Nightcord 个人资料卡", profileCardLink(p.profile)); err != nil {
									p.status = "当前无法直接分享，您可以选择复制链接或保存图片。"
								}
							})
						}
					})
					status := p.status
					if !a.friends.registered {
						status = a.friends.status
						if status == "" {
							status = "正在同步个人资料……"
						}
						if a.friends.job == nil {
							ui.Button(c, "重试同步资料").OnClick(func() { a.friendsDo("register", friendPerson{}, "") })
						}
					}
					ui.Text(c, status).Label("资料卡状态").Role(ui.RoleStatus).FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
					link := profileCardLink(p.profile)
					ui.Text(c, "个人资料卡链接").FontSize(14)
					ui.TextInput(c, &link).Label("个人资料卡链接").ReadOnly(true).FillWidth().MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(16).Radius(12).Background(a.settingsInputColor())
					ui.Text(c, "个人资料卡包含您的头像、昵称、用户名、个性签名及 SEKAI ID。他人可通过链接查看您的个人资料并发送好友请求。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
				})
			})
		})
	})
}
func (a *desktop) saveProfileCard(c *ui.Context) {
	p := &a.profileCard
	if !p.open || len(p.png) == 0 || p.choosing {
		return
	}
	picker := a.fileSaves.picker
	if picker == nil {
		parent, ok := a.window.(*mygo.Window)
		if !ok {
			p.status = "保存窗口尚未准备好"
			return
		}
		picker = func(name string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: "保存个人资料卡", DefaultPath: name, ButtonLabel: "保存"})
		}
	}
	p.choosing = true
	auth, server, started := p.auth, p.server, p.started
	go func() {
		target, err := picker("Nightcord-个人资料卡.png")
		a.post(func() {
			current := &a.profileCard
			if !current.open || a.pass != auth || a.serverURL != server || current.started != started {
				return
			}
			current.choosing = false
			if err != nil {
				current.status = "无法选择保存位置，请重试。"
				return
			}
			if target == "" {
				return
			}
			if err := atomicSave(target, current.png); err != nil {
				current.status = "保存失败，请检查目录权限并重试。"
			} else {
				current.status = "个人资料卡图片已保存。"
			}
		})
	}()
}

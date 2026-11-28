package desktop

import (
	"embed"
	"fmt"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Assets copied unchanged from deployed main@336554a, icons/roleplay.
//
//go:embed assets/roleplay/*.png
var roleplayImages embed.FS
var rolePersonIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M19 21v-2a7 7 0 0 0-14 0v2M16 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0"/></svg>`))
var roleCheckIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4 4L19 6"/></svg>`))
var rolePlusIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`))
var rolePortraits = func() map[string]ui.ImageSource {
	images := map[string]ui.ImageSource{}
	for name, file := range map[string]string{"K": "k", "雪": "yuki", "えななん": "enanan", "Amia": "amia"} {
		data, err := roleplayImages.ReadFile("assets/roleplay/" + file + ".png")
		if err != nil {
			panic(err)
		}
		images[name], err = ui.DecodeImage(data)
		if err != nil {
			panic(err)
		}
	}
	images["Yuki"], images["Enanan"] = images["雪"], images["えななん"]
	return images
}()

func (a *desktop) roleAvatar(c *ui.Context, name string, size float32) {
	if portrait := rolePortraits[name]; portrait != nil {
		ui.Image(c, portrait).Size(size, size).Shrink(0).Radius(size / 2).Fit(ui.Cover)
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Radius(size / 2).Background(alpha(a.theme.Text, .06)).Center().Children(func() {
		if name == "" {
			ui.Icon(c, rolePersonIcon).Size(16, 16).TextColor(a.colors.icon)
		} else {
			ui.Text(c, string([]rune(name)[0])).FontSize(13).TextColor(a.colors.icon)
		}
	})
}
func (a *desktop) messageAvatar(c *ui.Context, m message, size, font float32) {
	if m.role != "" && m.sender != nil && a.managedChat.auth == nil && a.roomName == roleplayRoom && rolePortraits[m.role] != nil {
		a.roleAvatar(c, m.role, size)
		return
	}
	a.avatarText(c, m.author, size, font)
}
func (a *desktop) forwardedBadge(c *ui.Context, m message) {
	if m.sender == nil {
		return
	}
	ui.ButtonBase(c).Label(fmt.Sprintf("转发者资料 %d", m.id)).Padding(1, 5).Radius(a.radius(4)).Border(1, ui.Hex("#A99CBA")).MinWidth(0).MaxWidthPercent(80).OnClick(func() { a.profile = memberFor(*m.sender); a.profileOpen = true }).Children(func() {
		ui.Text(c, "由 "+m.sender.Name+" 转发").FontSize(10).LineHeight(1.5).TextColor(ui.Hex("#E2DBEA")).SingleLine()
	})
}
func (a *desktop) roleplayPlaceholder() string {
	if a.roleplayVisible() && a.roleplay.Active != "" {
		return "以 " + a.roleplay.Active + " 的身份发言"
	}
	return "发送消息"
}
func (a *desktop) roleplayBar(c *ui.Context) {
	p := &a.roleplay
	if !a.roleplayVisible() {
		p.open, p.adding = false, false
		return
	}
	label := p.Active
	if label == "" {
		label = "本人"
	}
	bar := ui.Row(c.Key("roleplay-bar")).Label("语C发言身份").Gap(10).Padding(0, 4, a.mobileSize(8, 6), 4).AlignItems(ui.Center)
	bar.Children(func() {
		ui.Text(c, "发言身份").FontSize(12).TextColor(a.theme.TextMuted).Shrink(0)
		trigger := ui.ButtonBase(c).Label("发言身份："+label+"，切换角色").MinWidth(0).MaxWidth(260).MinHeight(a.mobileSize(36, 44)).Padding(4, 10, 4, 6).Radius(a.radius(6)).Border(1, alpha(a.theme.Text, .12)).Background(alpha(a.colors.composer, .65)).Transition(hoverMotion(150)).OnClick(func() { a.openRolePicker(!p.open) })
		if p.Active != "" {
			trigger.BorderColor(alpha(a.theme.Accent, .4))
		}
		for _, key := range []ui.Key{ui.KeyUp, ui.KeyDown} {
			trigger.OnShortcut(0, key, func() { a.openRolePicker(true) })
		}
		if p.focus == "trigger" {
			trigger.Focus(ui.FocusOptions{PreventScroll: true})
			p.focus = ""
		}
		trigger.Children(func() {
			ui.Row(c).MinWidth(0).Gap(8).AlignItems(ui.Center).Children(func() {
				a.roleAvatar(c, p.Active, 24)
				ui.Text(c, label).FontSize(13).FontWeight(600).SingleLine().MinWidth(0)
				angle := float32(0)
				if p.open {
					angle = 180
				}
				ui.Icon(c, icons["chevron-down"]).Size(14, 14).Margin(0, 0, 0, 4).TextColor(a.theme.TextMuted).Rotate(trigger.Animate("chevron", angle, 150*time.Millisecond))
			})
		})
		a.roleplayPicker(c, trigger, bar)
	})
}
func (a *desktop) openRolePicker(open bool) {
	p := &a.roleplay
	p.open, p.adding, p.name, p.error = open, false, "", ""
	if open {
		p.focus = "role:" + p.Active
		a.completion = completionState{}
		a.attachmentOpen = false
		a.formatOpen = false
	}
}
func (a *desktop) roleplayPicker(c *ui.Context, trigger, bar ui.Element) {
	p := &a.roleplay
	open := p.open
	if !open {
		return
	}
	available := max(float32(80), trigger.Bounds().Y-12)
	ui.PopoverBase(c.Key("roleplay-picker"), trigger, &open, func(panel ui.Element) {
		panel.Label("角色选择面板").Role(ui.RoleDialog).AttachTo(bar, ui.AnchorTopLeft, ui.AnchorBottomLeft).Bottom(4).Width(min(float32(344), bar.Bounds().W)).Padding(12).Radius(a.radius(8)).Background(a.roomPanelColor()).Border(1, alpha(a.theme.Text, .14)).Shadow(0, 12, 32, 0, ui.RGBA(0, 0, 0, .3)).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Enter: &ui.Motion{Y: 4, Opacity: 0}}).Children(func() {
			ui.Scroll(c).MaxHeight(min(float32(480), available) - 26).Children(func() {
				ui.Column(c).FillWidth().Gap(12).Children(func() {
					ui.Row(c).Margin(-4, -4, -4, 4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "切换发言身份").FontSize(14).FontWeight(600).Grow(1)
						a.iconButton(c, "role-close", "close", "关闭角色选择", a.mobileSize(36, 44), 16).OnClick(func() { a.openRolePicker(false); p.focus = "trigger" })
					})
					a.roleOption(c, "", false)
					ui.Row(c).FillWidth().Gap(6).Children(func() {
						for _, name := range defaultRoles {
							a.roleOption(c, name, true)
						}
					})
					if len(p.Custom) > 0 {
						ui.Column(c).FillWidth().Gap(2).Margin(2, 0, 0, 0).Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
							ui.Row(c).Padding(0, 4, 6, 4).Children(func() {
								ui.Text(c, "自定义角色").FontSize(12).TextColor(a.theme.TextMuted).Grow(1)
								ui.Text(c, fmt.Sprintf("%d / 16", len(p.Custom))).FontSize(11).TextColor(a.theme.TextMuted)
							})
							for _, name := range slices.Clone(p.Custom) {
								ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
									a.roleOption(c, name, false).Grow(1)
									a.iconButton(c, "role-delete-"+name, "task-trash-tool", "删除角色 "+name, a.mobileSize(36, 44), 16).OnClick(func() { a.removeRole(name) })
								})
							}
						})
					}
					ui.Column(c).FillWidth().Padding(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
						if !p.adding {
							add := ui.ButtonBase(c).Label("添加角色").FillWidth().MinHeight(a.mobileSize(40, 44)).Padding(8).Background(ui.Transparent).Disabled(len(p.Custom) >= 16).OnClick(func() { p.adding = true; p.focus = "input" })
							add.Children(func() {
								ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, rolePlusIcon).Size(16, 16).TextColor(a.theme.TextMuted)
									ui.Text(c, "添加角色").FontSize(13).TextColor(a.theme.TextMuted)
								})
							})
							if p.focus == "add" {
								add.Focus()
								p.focus = ""
							}
						} else {
							a.roleplayAddForm(c)
						}
					})
				})
			})
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			if p.adding {
				p.adding = false
				p.name, p.error = "", ""
				p.focus = "add"
			} else {
				open = false
				p.focus = "trigger"
			}
		}
		if panel.FocusLeft() && !panel.PressedInside() {
			open = false
		}
	})
	if !open {
		a.openRolePicker(false)
		trigger.Focus(ui.FocusOptions{PreventScroll: true})
	}
}
func (a *desktop) roleOption(c *ui.Context, name string, portrait bool) ui.Element {
	p := &a.roleplay
	label := name
	if label == "" {
		label = "本人"
	}
	b := ui.ButtonBase(c.Key("role:"+name)).Label("使用角色 "+label).AccessSelected(p.Active == name).MinHeight(44).MinWidth(0).Padding(8).Border(1, ui.Transparent).Radius(a.radius(6)).Background(ui.Transparent).Transition(hoverMotion(150)).OnClick(func() { a.selectRole(name) })
	if portrait {
		b.Grow(1).Basis(0).Padding(12, 3, 10, 3)
	} else {
		b.FillWidth()
	}
	if name == p.Active {
		b.BorderColor(alpha(a.theme.Accent, .45)).Background(alpha(a.theme.Accent, .12))
	} else if name == "" {
		b.Background(alpha(a.theme.Text, .035))
	} else if b.Hovered() {
		b.Background(a.theme.SurfaceHover)
	}
	if p.focus == "role:"+name {
		b.Focus()
		p.focus = ""
	}
	options := append([]string{""}, p.roles()...)
	i := slices.Index(options, name)
	for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown, ui.KeyHome, ui.KeyEnd} {
		b.OnShortcut(0, key, func() {
			next := i + 1
			switch key {
			case ui.KeyLeft, ui.KeyUp:
				next = i - 1
			case ui.KeyHome:
				next = 0
			case ui.KeyEnd:
				next = len(options) - 1
			}
			p.focus = "role:" + options[(next+len(options))%len(options)]
		})
	}
	b.Children(func() {
		row := ui.Row(c).Gap(10).AlignItems(ui.Center).MinWidth(0).FillWidth()
		size := float32(24)
		if portrait {
			row.Column().Gap(9)
			size = 36
		}
		row.Children(func() {
			a.roleAvatar(c, name, size)
			font := float32(13)
			if portrait {
				font = 12
			}
			text := ui.Text(c, label).FontSize(font).LineHeight(1.4).Wrap()
			if name == p.Active {
				text.FontWeight(600)
			}
			if name == "" {
				ui.Text(c, "使用自己的身份").FontSize(12).TextColor(a.theme.TextMuted).Grow(1)
			} else if !portrait {
				ui.Box(c).Grow(1)
			}
			if !portrait {
				mark := ui.Icon(c, roleCheckIcon).Size(16, 16).TextColor(a.theme.Accent)
				if p.Active != name {
					mark.Opacity(0)
				}
			}
		})
		if name == p.Active && portrait {
			ui.Box(c).Absolute().Top(4).Right(4).Size(15, 15).Radius(8).Border(2, a.roomPanelColor()).Background(a.theme.Accent).Center().Children(func() { ui.Icon(c, roleCheckIcon).Size(11, 11).TextColor(a.roomPanelColor()) })
		}
	})
	return b
}
func (a *desktop) roleplayAddForm(c *ui.Context) {
	p := &a.roleplay
	ui.Column(c).FillWidth().Gap(8).Padding(4).Children(func() {
		ui.Text(c, "角色名称").FontSize(12).TextColor(a.theme.TextMuted)
		input := ui.TextInput(c, &p.name).Label("角色名称").Placeholder("输入角色名").FillWidth().MinWidth(0).Height(a.mobileSize(40, 44)).FontSize(16).OnChange(func() { p.error = "" }).OnTextKey(func(k ui.TextKey) bool {
			if k.Mods == 0 && k.Key == ui.KeyEnter {
				p.name = k.Text()
				a.addRole()
				return true
			}
			return false
		})
		input.Padding(8, 10).Border(1, alpha(a.theme.Text, .18)).Radius(a.radius(6)).Background(a.settingsInputColor())
		if p.error != "" {
			input.BorderColor(ui.Hex("#FFADB7"))
		}
		if p.focus == "input" {
			input.Focus()
			p.focus = ""
		}
		ui.Text(c, "最多 16 个字符，仅保存在此设备").FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted).Wrap()
		if p.error != "" {
			ui.Text(c, p.error).Role(ui.RoleStatus).FontSize(12).LineHeight(1.5).TextColor(ui.Hex("#FFADB7")).Wrap()
		}
		ui.Row(c).Gap(8).Margin(4, 0, 0, 0).Justify(ui.End).Children(func() {
			ui.Button(c, "取消").FontSize(13).Padding(6, 12).Radius(a.radius(6)).Background(ui.Transparent).Border(1, ui.Transparent).MinHeight(a.mobileSize(36, 44)).OnClick(func() { p.adding = false; p.name, p.error = "", ""; p.focus = "add" })
			ui.Button(c, "添加并使用").FontSize(13).Padding(6, 12).Radius(a.radius(6)).Background(alpha(a.theme.Accent, .16)).Border(1, alpha(a.theme.Accent, .25)).MinHeight(a.mobileSize(36, 44)).OnClick(a.addRole)
		})
	})
}

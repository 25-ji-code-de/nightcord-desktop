package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) settingsPanel(c *ui.Context) {
	a.dialog(c, "settings-dialog", &a.settingsOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(12, 12, 24, .65))
		width, height := c.Size()
		panel.Label("设置面板").Width(min(float32(640), width-32)).MaxHeight(height-32).FontSize(15).LineHeight(1.6).Radius(a.radius(12)).Background(a.settingsPanelColor()).Border(1, alpha(a.settingsLineColor(), .18)).Shadow(0, 24, 80, 0, ui.RGBA(0, 0, 0, .4)).Children(func() {
			ui.Scroll(c.Key("settings-scroll")).MaxHeight(height - 34).Children(func() {
				ui.Row(c).Padding(28, 28, 20, 28).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).AlignItems(ui.Start).Children(func() {
					ui.Column(c).Gap(4).Grow(1).Children(func() {
						ui.Text(c, "Nightcord").FontSize(12).LetterSpacing(.72).TextColor(a.theme.TextMuted)
						ui.Text(c, "设置").FontSize(24).FontWeight(600).LineHeight(1.4)
					})
					a.iconButton(c, "settings-close", "close", "关闭设置", 44, 20).Radius(a.radius(6)).Margin(-8, -8, 0, 0).OnClick(func() { a.settingsOpen = false })
				})
				ui.Column(c).Padding(24, 28, 28, 28).Children(func() {
					ui.Text(c, "外观配色").FontSize(16).FontWeight(600)
					ui.Text(c, "选择界面配色。").FontSize(14).TextColor(a.theme.TextMuted).Margin(6, 0, 20, 0)
					ui.Row(c).Gap(16).Children(func() {
						for _, o := range []struct{ value, label, rail, side, canvas string }{{"gray-purple", "灰紫", "#2B2633", "#3F355B", "#50476A"}, {"indigo", "靛蓝", "#151629", "#2E2F5B", "#3D4070"}, {"plum-orchid", "兰紫", "#211A2C", "#2E243D", "#3F3352"}} {
							selected := a.paletteName == o.value
							b := a.settingsChoice(c, o.value, o.label, selected).Grow(1).MinWidth(0).Padding(10).OnClick(func() {
								a.paletteName = o.value
								a.appearanceChanged()
								a.settingsStatus = "已切换为 " + o.label + " 配色，已自动保存。"
							})
							preview := &desktop{paletteName: o.value, rounded: a.rounded}
							preview.applyAppearance()
							selection := preview.colors.canvas
							if o.value == "indigo" {
								selection = ui.Hex("#3C3D6D")
							}
							b.Children(func() {
								ui.Column(c).FillWidth().Children(func() {
									ui.Row(c).Label(o.label+"配色预览").FillWidth().Height(132).Border(1, alpha(preview.settingsLineColor(), .12)).Clip().Radius(a.radius(4)).Background(ui.Hex(o.canvas)).Children(func() {
										ui.Column(c).Width(22).FillHeight().Padding(10, 0, 8, 0).Gap(8).AlignItems(ui.Center).Background(ui.Hex(o.rail)).Children(func() {
											for i := 0; i < 2; i++ {
												ui.Box(c).Size(11, 11).Radius(a.radius(2)).Border(1, alpha(preview.colors.icon, .8))
											}
											ui.Spacer(c)
											ui.Box(c).Size(11, 11).Radius(a.radius(6)).Border(1, alpha(preview.colors.icon, .8)).Background(preview.theme.AccentPressed)
										})
										ui.Column(c).WidthPercent(24).FillHeight().Padding(12, 6).Gap(10).Background(ui.Hex(o.side)).Children(func() {
											for i := 0; i < 3; i++ {
												h := float32(5)
												if i == 0 {
													h = 12
												}
												bar := ui.Box(c).Height(h).Radius(a.radius(1)).Background(alpha(preview.colors.icon, .3))
												if i == 0 {
													bar.Background(selection)
												}
												if i == 2 {
													bar.WidthPercent(70)
												}
											}
										})
										ui.Column(c).Grow(1).FillHeight().Gap(12).Children(func() {
											ui.Box(c).Height(21).Background(preview.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex(o.rail))
											for i := 0; i < 2; i++ {
												ui.Row(c).Margin(0, 10).Gap(6).Children(func() {
													color := ui.Hex("#884499")
													if i == 1 {
														color = ui.Hex("#BB6688")
													}
													ui.Box(c).Size(14, 14).Radius(a.radius(7)).Background(color)
													ui.Column(c).WidthPercent(68).Gap(5).Children(func() {
														ui.Box(c).WidthPercent(40).Height(4).Radius(a.radius(1)).Background(alpha(preview.theme.Text, .65))
														ui.Box(c).Height(4).Radius(a.radius(1)).Background(alpha(preview.theme.TextMuted, .4))
													})
												})
											}
											ui.Spacer(c)
											ui.Box(c).Height(18).Margin(0, 8, 8, 8).Radius(a.radius(4)).Background(preview.colors.composer)
										})
									})
									ui.Row(c).Margin(12, 2, 4, 2).AlignItems(ui.Center).Children(func() { ui.Text(c, o.label).FontSize(15).FontWeight(600).Grow(1); a.selectionDot(c, selected) })
								})
							})
						}
					})
					ui.Text(c, "成员列表").FontSize(16).FontWeight(600).Margin(28, 0, 12, 0)
					ui.Row(c).Gap(16).Children(func() {
						for _, o := range []struct {
							label   string
							classic bool
						}{{"新版", false}, {"旧版", true}} {
							selected := a.classicMembers == o.classic
							b := a.settingsChoice(c, o.label, o.label, selected).Grow(1).Height(48).Padding(10, 14).OnClick(func() {
								a.classicMembers = o.classic
								a.persist()
								a.settingsStatus = "成员列表已切换为" + o.label + "，已自动保存。"
							})
							b.Children(func() {
								ui.Row(c).Fill().AlignItems(ui.Center).Children(func() { ui.Text(c, o.label).FontSize(15).FontWeight(600).Grow(1); a.selectionDot(c, selected) })
							})
						}
					})
					ui.ButtonBase(c.Key("rounded-preference")).Label("开启圆角").Role(ui.RoleSwitch).Checked(a.rounded).OnClick(func() {
						a.rounded = !a.rounded
						a.appearanceChanged()
						a.settingsStatus = "已开启圆角，已自动保存。"
						if !a.rounded {
							a.settingsStatus = "已关闭圆角，界面已切换为直角，已自动保存。"
						}
					}).Margin(28, 0, 0, 0).Children(func() {
						ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).Gap(6).Children(func() {
								ui.Text(c, "圆角").FontSize(16).FontWeight(600)
								ui.Text(c, "默认开启，关闭后界面统一使用直角。").FontSize(14).TextColor(a.theme.TextMuted)
							})
							a.settingsSwitch(c, a.rounded)
						})
					})
					ui.ButtonBase(c.Key("ios-preference")).Label("iPhone / iOS 适配").Role(ui.RoleSwitch).Checked(a.iosLayout).OnClick(func() {
						a.iosLayout = !a.iosLayout
						a.persist()
						a.settingsStatus = "已关闭 iPhone / iOS 适配，已自动保存。"
						if a.iosLayout {
							a.settingsStatus = "已开启 iPhone / iOS 适配，已自动保存。"
						}
					}).Margin(28, 0, 0, 0).Children(func() {
						ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
							ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
								ui.Text(c, "iPhone / iOS 适配").FontSize(16).FontWeight(600)
								ui.Text(c, "iPhone、iPad 默认开启，使用适合 iOS 的圆角与布局。你可以随时关闭；关闭“圆角”时仍使用直角。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted)
							})
							a.settingsSwitch(c, a.iosLayout)
						})
					})
					if a.storageError != "" {
						ui.Text(c, a.storageError).TextColor(ui.Hex("#FFD39A"))
					}
				})
				status := a.settingsStatus
				if status == "" {
					status = "选择后立即生效，自动保存在此设备。"
				}
				if a.storageError != "" {
					status = a.storageError
				}
				ui.Text(c, status).Label("设置保存状态").FontSize(13).TextColor(a.theme.TextMuted).Padding(16, 28).BorderWidth(1, 0, 0, 0).BorderColor(a.settingsDividerColor())
			})
		})
	})
}
func (a *desktop) settingsSwitch(c *ui.Context, on bool) {
	background, border, knob := ui.Hex("#1E1B24"), a.colors.icon, a.theme.Text
	if a.paletteName == "indigo" {
		background = ui.Hex("#1E203C")
	}
	x := float32(3)
	if on {
		background, border, knob = a.theme.Accent, a.theme.Accent, a.settingsPanelColor()
		x = 23
	}
	ui.Box(c).Size(44, 24).Shrink(0).Radius(a.radius(12)).Border(1, border).Background(background).Transition(hoverMotion(150)).Children(func() {
		ui.Box(c).Absolute().Left(3).Top(3).Translate(x-3, 0).Size(16, 16).Radius(a.radius(8)).Background(knob).Transition(hoverMotion(150))
	})
}
func (a *desktop) selectionDot(c *ui.Context, selected bool) {
	b := ui.Box(c).Size(22, 22).Radius(a.radius(11)).Border(1, alpha(a.colors.icon, .65)).Center()
	if selected {
		b.Background(a.theme.Accent).Border(1, a.theme.Accent)
	}
	b.Children(func() {
		if selected {
			ui.Icon(c, icons["selection-check"]).Size(14, 14).TextColor(a.settingsPanelColor())
		}
	})
}

func (a *desktop) settingsPanelColor() ui.Color {
	if a.paletteName == "indigo" {
		return ui.Hex("#242642")
	}
	return a.colors.navigation
}
func (a *desktop) settingsLineColor() ui.Color {
	if a.paletteName == "indigo" {
		return ui.Hex("#D3DCF8")
	}
	return ui.Hex("#FFFFFF")
}
func (a *desktop) settingsDividerColor() ui.Color {
	opacity := float32(.08)
	if a.paletteName == "indigo" {
		opacity = .12
	}
	return alpha(a.settingsLineColor(), opacity)
}
func (a *desktop) settingsChoice(c *ui.Context, key, label string, selected bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Role(ui.RoleRadio).Checked(selected).Radius(a.radius(8)).
		Border(1, alpha(a.settingsLineColor(), .25)).Background(alpha(a.settingsLineColor(), .02)).Transition(hoverMotion(150)).
		FocusRingColor(a.theme.Text).FocusRingOffset(4)
	if b.Hovered() {
		b.Background(alpha(a.settingsLineColor(), .05)).BorderColor(alpha(a.colors.icon, .6))
	}
	if selected {
		b.BorderColor(a.theme.Accent).Shadow(0, 0, 0, 1, a.theme.Accent).Background(alpha(a.theme.Accent, .07))
	}
	return b
}

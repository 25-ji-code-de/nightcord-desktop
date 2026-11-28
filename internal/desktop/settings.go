package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) openSettings() { a.settingsMobilePage = false; a.settingsOpen = true }

func (a *desktop) closeSettings() { a.settingsOpen = false; a.settingsMobilePage = false }

var settingsPages = []struct{ key, title string }{
	{"appearance", "外观与布局"}, {"sound", "声音与免打扰"}, {"messages", "消息提醒"}, {"pwa", "应用与推送通知"}, {"presence", "成员动态与关注"},
}

func (a *desktop) selectSettingsPage(index int) {
	a.settingsPage = settingsPages[index].key
	a.settingsScroll.X, a.settingsScroll.Y = 0, 0
	a.settingsFocusTab = true
	a.settingsMobilePage = true
}

func (a *desktop) settingsPanel(c *ui.Context) {
	open := a.settingsOpen
	opening := open && !a.settingsWasOpen
	width, height := c.Size()
	wide := width >= 769 && (width > 1024 || c.Preferences().Pointer != ui.PointerCoarse)
	headerX, headerY, headerBottom, headerGap := float32(28), float32(28), float32(20), float32(16)
	contentX, contentY, footerX := float32(28), float32(24), float32(28)
	if !wide {
		headerGap = 8
	}
	if width <= 480 {
		headerX, headerY, headerBottom = 20, 20, 16
		contentX, contentY, footerX = 20, 20, 20
	}
	if a.settingsPage == "" {
		a.settingsPage = "appearance"
	}
	if open && wide != a.settingsWide {
		a.settingsFocus = true
		if !wide && !opening {
			a.settingsMobilePage = true
		}
	}
	a.dialog(c, "settings-dialog", &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(12, 12, 24, .65)).Transition(hoverMotion(150))
		if !wide && a.settingsMobilePage {
			panel.OnShortcut(0, ui.KeyEscape, func() { a.settingsMobilePage = false; a.settingsFocusTab = true })
		}
		w, h := min(float32(900), width-48), min(float32(720), height-48)
		if !wide {
			w, h = min(float32(640), width-32), min(float32(720), height-32)
		}
		panel.Label("设置面板").Width(w).Height(h).Radius(a.radius(12)).Background(a.settingsPanelColor()).Border(1, ui.RGBA(255, 255, 255, .18)).Shadow(0, 24, 80, 0, ui.RGBA(0, 0, 0, .4)).Transition(profileMotion()).Children(func() {
			ui.Column(c).Fill().Children(func() {
				ui.Row(c).Shrink(0).Padding(headerY, headerX, headerBottom, headerX).Gap(headerGap).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .08)).Children(func() {
					if !wide && a.settingsMobilePage {
						a.iconButton(c, "settings-back", "chevron-down", "返回设置分类", 44, 20).Rotate(90).Margin(0, 0, 0, -8).OnClick(func() { a.settingsMobilePage = false; a.settingsFocusTab = true })
					}
					title, eyebrow := "设置", "Nightcord"
					if !wide && a.settingsMobilePage {
						eyebrow = "设置"
						for _, p := range settingsPages {
							if p.key == a.settingsPage {
								title = p.title
							}
						}
					}
					ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
						ui.Text(c, eyebrow).FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted)
						ui.Text(c, title).Label("设置标题").Bind(&a.settingsTitle).TabStop(false).FontSize(map[bool]float32{true: 24, false: 20}[wide]).FontWeight(600).LineHeight(1.4)
					})
					a.iconButton(c, "settings-close", "close", "关闭设置", 44, 20).Bind(&a.settingsClose).Radius(a.radius(6)).Margin(-8, -8, 0, 0).OnClick(a.closeSettings)
				})
				ui.Row(c).Grow(1).MinHeight(0).Children(func() {
					if wide {
						ui.Column(c).Label("设置分类").Role(ui.RoleTabList).Width(208).Shrink(0).FillHeight().Padding(20, 12).Gap(6).Background(ui.RGBA(255, 255, 255, .025)).BorderWidth(0, 1, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .08)).Children(func() {
							for i, page := range settingsPages {
								selected := a.settingsPage == page.key
								b := ui.ButtonBase(c.Key(page.key)).Bind(&a.settingsTabs[i]).Label("设置分类 "+page.title).Role(ui.RoleTab).AccessSelected(selected).TabStop(selected).MinHeight(44).FillWidth().Padding(10, 14).Radius(a.radius(6)).TextColor(a.theme.TextMuted).Transition(hoverMotion(150)).OnClick(func() { a.selectSettingsPage(i) })
								if selected {
									b.Background(ui.RGBA(a.theme.Accent.R, a.theme.Accent.G, a.theme.Accent.B, .12)).TextColor(a.theme.Accent).FontWeight(600)
								} else if b.Hovered() {
									b.Background(ui.RGBA(255, 255, 255, .06)).TextColor(a.theme.Text)
								}
								b.OnShortcut(0, ui.KeyDown, func() { a.selectSettingsPage((i + 1) % len(settingsPages)) }).OnShortcut(0, ui.KeyUp, func() { a.selectSettingsPage((i + len(settingsPages) - 1) % len(settingsPages)) }).OnShortcut(0, ui.KeyHome, func() { a.selectSettingsPage(0) }).OnShortcut(0, ui.KeyEnd, func() { a.selectSettingsPage(len(settingsPages) - 1) })
								b.Children(func() {
									if selected {
										ui.Box(c).Absolute().Left(0).Top(12).Size(3, 20).Radius(2).Background(a.theme.Accent)
									}
									ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
										ui.Icon(c, icons["settings-"+page.key]).Size(20, 20).Shrink(0)
										ui.Text(c, page.title).FontSize(14).MinWidth(0)
									})
								})
							}
						})
					}
					if !wide && !a.settingsMobilePage {
						ui.Scroll(c.Key("settings-categories")).Label("设置分类").Fill().Padding(20).Children(func() {
							ui.Column(c).FillWidth().Gap(10).Children(func() {
								for i, p := range settingsPages {
									b := ui.ButtonBase(c.Key(p.key)).Bind(&a.settingsTabs[i]).Label("设置分类 "+p.title).FillWidth().MinHeight(64).Padding(14, 16).Radius(a.radius(6)).Background(alpha(a.settingsLineColor(), .04)).FocusRingColor(a.theme.Accent).Transition(hoverMotion(150)).OnClick(func() { a.selectSettingsPage(i) })
									if b.Hovered() {
										b.Background(alpha(a.settingsLineColor(), .08))
									}
									b.Children(func() {
										ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
											ui.Icon(c, icons["settings-"+p.key]).Size(20, 20).Shrink(0)
											ui.Text(c, p.title).Grow(1).MinWidth(0).FontSize(15).Wrap()
											ui.Icon(c, icons["chevron-down"]).Size(16, 16).Rotate(-90).Shrink(0)
										})
									})
								}
							})
						})
					}
					if wide || a.settingsMobilePage {
						ui.Scroll(c.Key("settings-content")).Label("设置内容").TrackScroll(&a.settingsScroll).Grow(1).MinWidth(0).FillHeight().Children(func() {
							ui.Column(c).FillWidth().Padding(contentY, contentX+15, 28, contentX).MinWidth(0).Children(func() {
								for _, page := range settingsPages {
									if page.key != a.settingsPage {
										continue
									}
									ui.Column(c.Key(page.key)).Label("设置页 " + page.title).MinWidth(0).Children(func() {
										if wide {
											heading := ui.Text(c, page.title).FontSize(20).FontWeight(600).LineHeight(1.5)
											if page.key == "appearance" || page.key == "pwa" {
												heading.Margin(0, 0, 24, 0)
											}
										}
										if page.key == "appearance" {
											a.appearanceSettings(c)
										} else if page.key == "pwa" {
											a.systemNotificationSettings(c)
										} else {
											a.alertSettings(c, page.key)
										}
									})
								}
							})
						})
					}
				})
				ui.Column(c).Label("设置保存状态").Shrink(0).Padding(16, footerX).BorderWidth(1, 0, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .08)).Children(func() {
					status := "选择后立即生效，自动保存在此设备。"
					if a.settingsStatus != "" {
						status = a.settingsStatus
					}
					if a.storageError != "" {
						status = a.storageError
					}
					text := ui.Text(c, status).FontSize(13).TextColor(a.theme.TextMuted).LineHeight(1.6)
					if a.storageError != "" {
						text.TextColor(ui.Hex("#FFD39A"))
					}
				})
			})
		})
	})
	if a.settingsOpen && !open {
		func() { a.settingsOpen = false }()
	}
	if a.settingsOpen {
		if opening {
			a.settingsFocus = true
			c.Invalidate()
		} else if a.settingsFocus || a.settingsFocusTab {
			if wide || !a.settingsMobilePage {
				for i, page := range settingsPages {
					if a.settingsPage == page.key {
						a.settingsTabs[i].Focus(c)
					}
				}
			} else {
				a.settingsTitle.Focus(c)
			}
			a.settingsFocus, a.settingsFocusTab = false, false
		}
	}
	a.settingsWasOpen, a.settingsWide = a.settingsOpen, wide
}

func (a *desktop) appearanceSettings(c *ui.Context) {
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
	if a.paletteName == "plum-orchid" {
		return ui.Hex("#261D33")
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

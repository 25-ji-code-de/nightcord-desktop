package desktop

import "github.com/egoist/mygo/ui"

type settingsState struct {
	settingsOpen                                                   bool
	settingsPage                                                   string
	settingsMobilePage                                             bool
	settingsTitle                                                  ui.Handle
	settingsScroll                                                 ui.ScrollState
	settingsTabs                                                   []ui.Handle
	settingsClose                                                  ui.Handle
	settingsContent                                                ui.Handle
	settingsWasOpen, settingsWide, settingsFocus, settingsFocusTab bool
	settingsStatus                                                 string
	appearanceFocus                                                string
	alertChoiceFocus                                               string
	alertActivityOpen                                              bool
}

func (a *settingsState) openSettings() { a.settingsMobilePage = false; a.settingsOpen = true }

func (a *settingsState) closeSettings() { a.settingsOpen = false; a.settingsMobilePage = false }

var settingsPages = []struct{ key, title string }{
	{"appearance", "外观与布局"}, {"sound", "声音与免打扰"}, {"messages", "消息提醒"}, {"pwa", "应用与推送通知"}, {"presence", "成员动态与关注"}, {"local-media", "本地表情与贴纸"},
}

func (a *settingsState) selectSettingsPage(index int) {
	a.settingsPage = settingsPages[index].key
	a.settingsScroll.X, a.settingsScroll.Y = 0, 0
	a.settingsFocusTab = true
	a.settingsMobilePage = true
}

func (a *desktop) settingsPanel(c *ui.Context) {
	if len(a.settingsTabs) != len(settingsPages) {
		a.settingsTabs = make([]ui.Handle, len(settingsPages))
	}
	open := a.settingsOpen
	opening := open && !a.settingsWasOpen
	width, height := c.Size()
	wide := width >= 769 && (width > 1024 || c.Preferences().Pointer != ui.PointerCoarse)
	headerX, headerY, headerBottom, headerGap := float32(28), float32(28), float32(20), float32(16)
	contentX, contentY, contentBottom, footerX := float32(28), float32(24), float32(28), float32(28)
	if !wide {
		headerGap = 8
	}
	if width <= 480 {
		headerX, headerY, headerBottom = 20, 20, 16
		contentX, contentY, contentBottom, footerX = 20, 20, 20, 20
	}
	if a.settingsPage == "" {
		a.settingsPage = "appearance"
	}
	if open && wide != a.settingsWide {
		// Main moves focus on resize only if the old target becomes hidden.
		// The selected page, heading and close button remain available.
		a.settingsFocus = !a.settingsContent.FocusWithin(c) && !a.settingsClose.Focused(c) && !a.settingsTitle.Focused(c)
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
			// Main's 15px dialog inherits the browser's max-width: viewport
			// minus 2em and 6px. It caps the declared viewport-minus-32 width.
			w, h = min(float32(640), width-36), min(float32(720), height-32)
		}
		panel.Label("设置面板").Width(w).Height(h).Radius(a.radius(12)).Background(a.settingsPanelColor()).Border(1, alpha(a.settingsLineColor(), .18)).Shadow(0, 24, 80, 0, ui.RGBA(0, 0, 0, .4)).Transition(profileMotion()).Children(func() {
			ui.Column(c).Fill().Children(func() {
				a.settingsHeader(c, wide, headerX, headerY, headerBottom, headerGap)
				ui.Row(c).Grow(1).MinHeight(0).Children(func() {
					if wide {
						a.settingsSidebar(c)
					}
					if !wide && !a.settingsMobilePage {
						a.settingsCategories(c)
					}
					if wide || a.settingsMobilePage {
						a.settingsPageView(c, wide, contentX, contentY, contentBottom)
					}
				})
				a.settingsFooter(c, footerX)
			})
		})
	})
	if a.settingsOpen && !open {
		a.settingsOpen = false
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

func (a *desktop) settingsSwitch(c *ui.Context, on bool) {
	background, border, knob := ui.Hex("#1E1B24"), a.colors.icon, a.theme.Text
	if a.paletteName == "indigo" {
		background = ui.Hex("#1E203C")
	} else if a.paletteName == "plum-orchid" {
		background = ui.Hex("#332844")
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
	if a.paletteName == "plum-orchid" {
		return ui.Hex("#EFEBF5")
	}
	return ui.Hex("#FFFFFF")
}
func (a *desktop) settingsDividerColor() ui.Color {
	opacity := float32(.08)
	if a.paletteName == "indigo" {
		opacity = .12
	} else if a.paletteName == "plum-orchid" {
		opacity = .1
	}
	return alpha(a.settingsLineColor(), opacity)
}
func (a *desktop) settingsChoice(c *ui.Context, key, label string, selected bool) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Role(ui.RoleRadio).Checked(selected).TabStop(selected).Radius(a.radius(8)).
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

func (a *desktop) settingsHeader(c *ui.Context, wide bool, headerX, headerY, headerBottom, headerGap float32) {

	alignment := ui.Start
	if !wide {
		alignment = ui.Center
	}
	ui.Row(c).Shrink(0).Padding(headerY, headerX, headerBottom, headerX).Gap(headerGap).AlignItems(alignment).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).Children(func() {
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
			ui.Text(c, eyebrow).FontSize(12).LineHeight(1.6).LetterSpacing(.72).TextColor(a.theme.TextMuted)
			ui.Text(c, title).Label("设置标题").Bind(&a.settingsTitle).TabStop(false).FontSize(map[bool]float32{true: 24, false: 20}[wide]).FontWeight(600).LineHeight(1.4)
		})
		close := a.iconButton(c, "settings-close", "close", "关闭设置", 44, 20).Bind(&a.settingsClose).Radius(a.radius(6)).Margin(-8, -8, 0, 0).OnClick(a.closeSettings)
		if !wide {
			close.Margin(0, -8, 0, 0)
		}
	})
}

func (a *desktop) settingsSidebar(c *ui.Context) {

	ui.Column(c).Label("设置分类").Role(ui.RoleTabList).Width(208).Shrink(0).FillHeight().Padding(20, 12).Gap(6).Background(alpha(a.settingsLineColor(), .025)).BorderWidth(0, 1, 0, 0).BorderColor(a.settingsDividerColor()).Children(func() {
		for i, page := range settingsPages {
			selected := a.settingsPage == page.key
			b := ui.ButtonBase(c.Key(page.key)).Bind(&a.settingsTabs[i]).Label("设置分类 "+page.title).Role(ui.RoleTab).AccessSelected(selected).TabStop(selected).MinHeight(44).FillWidth().Padding(10, 14).Radius(a.radius(6)).TextColor(a.theme.TextMuted).Transition(hoverMotion(150)).OnClick(func() { a.selectSettingsPage(i) })
			if selected {
				b.Background(ui.RGBA(a.theme.Accent.R, a.theme.Accent.G, a.theme.Accent.B, .12)).TextColor(a.theme.Accent).FontWeight(600)
			} else if b.Hovered() {
				b.Background(alpha(a.settingsLineColor(), .06)).TextColor(a.theme.Text)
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

func (a *desktop) settingsCategories(c *ui.Context) {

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

func (a *desktop) settingsPageView(c *ui.Context, wide bool, contentX, contentY, contentBottom float32) {

	ui.Scroll(c.Key("settings-content")).Label("设置内容").Bind(&a.settingsContent).TrackScroll(&a.settingsScroll).Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Column(c).FillWidth().Padding(contentY, contentX+15, contentBottom, contentX).MinWidth(0).Children(func() {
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
					} else if page.key == "local-media" {
						a.localMediaSettings(c)
					} else {
						a.alertSettings(c, page.key)
					}
				})
			}
		})
	})
}

func (a *desktop) settingsFooter(c *ui.Context, footerX float32) {

	ui.Column(c).Label("设置保存状态").Shrink(0).Padding(16, footerX).BorderWidth(1, 0, 0, 0).BorderColor(a.settingsDividerColor()).Children(func() {
		status := "设置自动保存；房间显示状态以服务器确认为准。"
		if a.settingsStatus != "" {
			status = a.settingsStatus
		}
		if a.storageError != "" {
			status = a.storageError
		}
		text := ui.Text(c, status).FontSize(13).TextColor(a.theme.TextMuted).LineHeight(1.6).Wrap()
		if a.storageError != "" {
			text.TextColor(ui.Hex("#FFD39A"))
		}
	})
}

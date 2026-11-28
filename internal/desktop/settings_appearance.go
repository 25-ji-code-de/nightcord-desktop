package desktop

import "github.com/egoist/mygo/ui"

var appearancePalettes = []struct{ value, label, description string }{
	{"gray-purple", "灰紫", "柔和 · 经典"},
	{"indigo", "靛蓝", "冷调 · 清晰"},
	{"plum-orchid", "兰紫", "深色 · 温润"},
}

func (a *desktop) chooseAppearancePalette(index int) {
	o := appearancePalettes[index]
	a.appearanceFocus = o.value
	if a.paletteName == o.value {
		return
	}
	a.paletteName = o.value
	a.appearanceChanged()
	a.settingsStatus = "已切换为 " + o.label + " 配色，已自动保存。"
}

func (a *desktop) chooseAppearanceMembers(classic bool) {
	if a.classicMembers == classic {
		return
	}
	a.classicMembers = classic
	label := "新版"
	if classic {
		label = "旧版"
	}
	a.appearanceFocus = label
	a.persist()
	a.settingsStatus = "成员列表已切换为" + label + "，已自动保存。"
}

// Match native HTML radio groups: one Tab stop, arrows select and focus the
// next option, including wraparound. A pointer click keeps the same semantics.
func appearanceRadioKeys(b ui.Element, index, count int, choose func(int)) {
	for _, key := range []ui.Key{ui.KeyRight, ui.KeyDown, ui.KeyLeft, ui.KeyUp} {
		next := (index + 1) % count
		if key == ui.KeyLeft || key == ui.KeyUp {
			next = (index + count - 1) % count
		}
		b.OnShortcut(0, key, func() { choose(next) })
	}
}

func (a *desktop) appearanceSettings(c *ui.Context) {
	width, _ := c.Size()
	compact := width <= 480
	ui.Text(c, "外观配色").FontSize(16).FontWeight(600).LineHeight(1.6)
	ui.Text(c, "选择界面配色。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(6, 0, 20, 0)
	options := ui.Row(c.Key("appearance-palettes")).Label("外观配色选项").Role(ui.RoleRadioGroup).FillWidth().Gap(16).AlignItems(ui.Stretch)
	if compact {
		options.Column().Gap(10)
	}
	options.Children(func() {
		for index, o := range appearancePalettes {
			selected := a.paletteName == o.value
			b := a.settingsChoice(c, o.value, o.label, selected).MinWidth(0).Padding(10).OnClick(func() { a.chooseAppearancePalette(index) })
			if compact {
				b.FillWidth().Padding(8).Shrink(0)
			} else {
				b.Grow(1).Basis(0)
			}
			appearanceRadioKeys(b, index, len(appearancePalettes), a.chooseAppearancePalette)
			if a.appearanceFocus == o.value {
				b.Focus()
				a.appearanceFocus = ""
			}
			b.Children(func() {
				body := ui.Column(c).FillWidth()
				if compact {
					body.Row().Gap(12).AlignItems(ui.Center)
				}
				body.Children(func() {
					a.palettePreview(c, o.value, o.label, compact)
					heading := ui.Row(c).Gap(8).AlignItems(ui.Center).Margin(12, 2, 4, 2)
					if compact {
						heading.Grow(1).MinWidth(0).Margin(0).Gap(6)
					}
					heading.Children(func() {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, o.label).FontSize(15).FontWeight(600).LineHeight(1.6).Wrap()
							ui.Text(c, o.description).FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
						})
						a.selectionDot(c, selected)
					})
				})
			})
		}
	})
	ui.Text(c, "成员列表").FontSize(16).FontWeight(600).LineHeight(1.6).Margin(28, 0, 12, 0)
	ui.Row(c.Key("appearance-members")).Label("成员列表选项").Role(ui.RoleRadioGroup).FillWidth().Gap(16).Children(func() {
		for index, label := range []string{"新版", "旧版"} {
			classic := index == 1
			selected := a.classicMembers == classic
			b := a.settingsChoice(c, label, label, selected).Grow(1).Basis(0).MinWidth(0).MinHeight(48).Padding(10, 14).OnClick(func() { a.chooseAppearanceMembers(classic) })
			appearanceRadioKeys(b, index, 2, func(next int) { a.chooseAppearanceMembers(next == 1) })
			if a.appearanceFocus == label {
				b.Focus()
				a.appearanceFocus = ""
			}
			b.Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, label).FontSize(15).FontWeight(600).LineHeight(1.6).Grow(1)
					a.selectionDot(c, selected)
				})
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
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, "圆角").FontSize(16).FontWeight(600).LineHeight(1.6).Wrap()
				ui.Text(c, "默认开启，关闭后界面统一使用直角。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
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
				ui.Text(c, "iPhone / iOS 适配").FontSize(16).FontWeight(600).LineHeight(1.6).Wrap()
				ui.Text(c, "iPhone、iPad 默认开启，使用适合 iOS 的圆角与布局。你可以随时关闭；关闭“圆角”时仍使用直角。").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
			})
			a.settingsSwitch(c, a.iosLayout)
		})
	})
}

func (a *desktop) palettePreview(c *ui.Context, value, label string, compact bool) {
	preview := &desktop{paletteName: value, rounded: a.rounded}
	preview.applyAppearance()
	selection, divider := preview.colors.canvas, preview.colors.navigation
	if value == "indigo" {
		selection, divider = ui.Hex("#3C3D6D"), ui.Hex("#212343")
	}
	if value == "plum-orchid" {
		selection, divider = ui.Hex("#473A5C"), ui.Hex("#241C30")
	}
	height, railWidth, railPadding, railGap, railIcon := float32(132), float32(22), float32(10), float32(8), float32(11)
	sidePadding, sideX, sideGap, sideFirst := float32(12), float32(6), float32(10), float32(12)
	chatGap, header, avatar, messageGap, messageMargin, textGap, textHeight, composer, composerMargin := float32(12), float32(21), float32(14), float32(6), float32(10), float32(5), float32(4), float32(18), float32(8)
	if compact {
		height, railWidth, railPadding, railGap, railIcon = 70, 14, 6, 5, 7
		sidePadding, sideX, sideGap, sideFirst = 6, 3, 6, 8
		chatGap, header, avatar, messageGap, messageMargin, textGap, textHeight, composer, composerMargin = 5, 11, 7, 3, 4, 3, 2, 9, 4
	}
	box := ui.Row(c).Label(label+"配色预览").Height(height).Border(1, alpha(preview.settingsLineColor(), .12)).Clip().Radius(a.radius(4)).Background(preview.colors.canvas)
	if compact {
		box.Width(96).Shrink(0)
	} else {
		box.FillWidth()
	}
	box.Children(func() {
		ui.Column(c).Width(railWidth).Shrink(0).FillHeight().Padding(railPadding, 0, 8, 0).Gap(railGap).AlignItems(ui.Center).Background(preview.colors.navigation).Children(func() {
			for range 2 {
				ui.Box(c).Size(railIcon, railIcon).Shrink(0).Radius(a.radius(2)).Border(1, alpha(preview.colors.icon, .8))
			}
			ui.Spacer(c)
			ui.Box(c).Size(railIcon, railIcon).Shrink(0).Radius(a.radius(6)).Border(1, alpha(preview.colors.icon, .8)).Background(preview.theme.AccentPressed)
		})
		ui.Column(c).WidthPercent(24).Shrink(0).FillHeight().Padding(sidePadding, sideX).Gap(sideGap).Background(preview.colors.sidebar).Children(func() {
			for i := 0; i < 3; i++ {
				h := float32(5)
				if i == 0 {
					h = sideFirst
				}
				bar := ui.Box(c).Height(h).Shrink(0).Radius(a.radius(1)).Background(alpha(preview.colors.icon, .3))
				if i == 0 {
					bar.Background(selection)
				}
				if i == 2 {
					bar.WidthPercent(70)
				}
			}
		})
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
			ui.Box(c).Height(header).Shrink(0).Margin(0, 0, chatGap, 0).Background(preview.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(divider)
			for i := 0; i < 2; i++ {
				ui.Row(c).Margin(0, messageMargin, chatGap, messageMargin).Gap(messageGap).AlignItems(ui.Start).Children(func() {
					color := ui.Hex("#884499")
					if i == 1 {
						color = ui.Hex("#BB6688")
					}
					ui.Box(c).Size(avatar, avatar).Shrink(0).Radius(a.radius(7)).Background(color)
					ui.Column(c).WidthPercent(68).MinWidth(0).Gap(textGap).Children(func() {
						ui.Box(c).WidthPercent(40).Height(textHeight).Radius(a.radius(1)).Background(alpha(preview.theme.Text, .65))
						ui.Box(c).Height(textHeight).Radius(a.radius(1)).Background(alpha(preview.theme.TextMuted, .4))
					})
				})
			}
			ui.Spacer(c)
			ui.Box(c).Height(composer).Shrink(0).Margin(0, composerMargin, composerMargin, composerMargin).Radius(a.radius(4)).Background(preview.colors.composer)
		})
	})
}

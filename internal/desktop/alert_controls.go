package desktop

import (
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) alertDivider(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(a.settingsDividerColor())
}
func (a *desktop) alertHint(c *ui.Context, text string) {
	ui.Text(c, text).Wrap().FontSize(13).LineHeight(1.7).TextColor(a.theme.TextMuted).Margin(12, 0, 0, 0)
}
func (a *desktop) alertSwitch(c *ui.Context, label, title, description string, value *bool, compact bool) {
	b := ui.ButtonBase(c.Key(label)).Label(label).Role(ui.RoleSwitch).Checked(*value).MinHeight(44).Padding(12, 0).FocusRingColor(a.theme.Accent).FocusRingOffset(3).OnClick(func() { *value = !*value; a.saveAlertSettings() })
	if compact {
		b.Padding(4, 0)
	} else {
		b.FillWidth()
	}
	b.Children(func() {
		row := ui.Row(c).Gap(12).AlignItems(ui.Center)
		if !compact {
			row.FillWidth()
		}
		row.Children(func() {
			copy := ui.Column(c).MinWidth(0).Gap(3)
			if !compact {
				copy.Grow(1)
			}
			copy.Children(func() {
				ui.Text(c, title).FontSize(15).FontWeight(500).Wrap()
				if description != "" {
					ui.Text(c, description).FontSize(13).LineHeight(1.6).Wrap().TextColor(a.theme.TextMuted)
				}
			})
			a.settingsSwitch(c, *value)
		})
	})
}
func (a *desktop) alertChoices(c *ui.Context, key, label string, value *string, options [][2]string) {
	a.settingChoices(c, key, label, value, options, nil, func(string) { a.saveAlertSettings() })
}
func (a *desktop) settingChoices(c *ui.Context, key, label string, value *string, options [][2]string, disabled func(string) bool, changed func(string)) {
	ui.Column(c.Key(key)).Label(key).FillWidth().Margin(16, 0, 0, 0).Children(func() {
		ui.Text(c, label).FontSize(13).TextColor(a.theme.TextMuted).Margin(0, 0, 8, 0)
		ui.Row(c).Role(ui.RoleRadioGroup).Label(key+"选项").FillWidth().Padding(4).Gap(4).Border(1, alpha(a.settingsLineColor(), .12)).Radius(a.radius(8)).Background(a.settingsInputColor()).Children(func() {
			for i, option := range options {
				selected := *value == option[0]
				b := ui.ButtonBase(c.Key(option[0])).Label(key+"："+option[1]).Role(ui.RoleRadio).Checked(selected).TabStop(selected).Grow(1).MinWidth(0).MinHeight(44).Padding(6, 4).Border(1, ui.Color{}).Radius(a.radius(4)).TextColor(a.theme.TextMuted).FocusRingColor(a.theme.Text).FocusRingOffset(-2).Transition(hoverMotion(150)).OnClick(func() { *value = option[0]; changed(option[0]) })
				if disabled != nil {
					b.Disabled(disabled(option[0]))
				}
				if a.alertChoiceFocus == key+":"+option[0] {
					b.Focus()
					a.alertChoiceFocus = ""
				}
				for _, arrow := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
					b.OnShortcut(0, arrow, func() {
						step := 1
						if arrow == ui.KeyLeft || arrow == ui.KeyUp {
							step = -1
						}
						target := (i + step + len(options)) % len(options)
						for n := 0; disabled != nil && disabled(options[target][0]) && n < len(options); n++ {
							target = (target + step + len(options)) % len(options)
						}
						if disabled != nil && disabled(options[target][0]) {
							return
						}
						*value = options[target][0]
						a.alertChoiceFocus = key + ":" + options[target][0]
						changed(options[target][0])
					})
				}
				if b.Hovered() {
					b.Background(alpha(a.settingsLineColor(), .05)).TextColor(a.theme.Text)
				}
				if selected {
					b.BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .13)).TextColor(a.theme.Text).FontWeight(600)
				}
				b.Children(func() { ui.Text(c, option[1]).FillWidth().FontSize(13).LineHeight(1.5).TextAlign(ui.Center).Wrap() })
			}
		})
	})
}
func (a *desktop) alertAction(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).MinHeight(44).Padding(8, 12).Radius(a.radius(6)).Shrink(0).Border(1, alpha(a.settingsLineColor(), .2)).Background(alpha(a.settingsLineColor(), .025)).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Transition(hoverMotion(150))
	if b.Hovered() {
		b.Background(alpha(a.settingsLineColor(), .07)).BorderColor(alpha(a.colors.icon, .6))
	}
	if b.Pressed() {
		b.Background(alpha(a.theme.Accent, .15))
	}
	return b
}
func (a *desktop) alertHeading(c *ui.Context, label, description, kind string, size float32) {
	ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, label).FontSize(size).FontWeight(600).LineHeight(1.5).Wrap()
			if description != "" {
				ui.Text(c, description).FontSize(13).LineHeight(1.6).Wrap().TextColor(a.theme.TextMuted)
			}
		})
		a.alertAction(c, "试听"+label+"音效").OnClick(func() {
			p := a.alertsFor(a.currentAlertScope())
			if p.Volume == 0 {
				a.settingsStatus = "当前音量为 0，请在“声音与免打扰”中调高提醒音量。"
				return
			}
			sound := kind
			if sound == "everyone" {
				sound = "message"
			}
			a.playAlert(sound, p.Volume)
			a.settingsStatus = "正在试听：" + label + "。"
		}).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["speaker"]).Size(16, 16).TextColor(a.theme.Accent)
				ui.Text(c, "试听").FontSize(13)
			})
		})
	})
}
func (a *desktop) alertKind(c *ui.Context, key, label, description string, notice, sound *bool, size float32) {
	ui.Column(c.Key(key)).FillWidth().Padding(16, 0).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).Children(func() {
		a.alertHeading(c, label, description, key, size)
		ui.Row(c).Gap(32).Wrap().Margin(12, 0, 0, 0).Children(func() {
			a.alertSwitch(c, label+"：站内提醒", "提醒", "", notice, true)
			a.alertSwitch(c, label+"：声音", "声音", "", sound, true)
			if key == "reply" || key == "mention" || key == "everyone" {
				a.systemRoomNoticeSwitch(c, key, label, true)
			}
		})
	})
}
func (a *desktop) alertPauseSelect(c *ui.Context, p *alertPreferences) {
	now := time.Now()
	selected := "正常提醒"
	options := []string{"正常提醒", "1 小时", "到明天", "直到手动恢复"}
	if p.PausedUntil == 9007199254740991 {
		selected = "直到手动恢复"
	} else if p.PausedUntil > now.UnixMilli() {
		selected = "至 " + time.UnixMilli(p.PausedUntil).Format("1/2 15:04")
		options = append(options, selected)
	}
	ui.Row(c).FillWidth().Padding(12, 0).Gap(16).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c, "暂停提醒").Grow(1).MinWidth(72).FontSize(15)
		width, _ := c.Size()
		control := float32(180)
		if width <= 480 {
			control = 160
		}
		selectBox := ui.Select(c.Key("alert-pause"), &selected, options).Label("暂停提醒时长").Width(control).MaxWidthPercent(100).MinHeight(44).Padding(8, 12).Radius(a.radius(6)).Background(a.settingsInputColor()).Border(1, alpha(a.colors.icon, .4)).FontSize(14).FocusRingColor(a.theme.Accent)
		if width <= 360 {
			selectBox.FillWidth()
		}
		selectBox.OnChange(func() {
			switch selected {
			case "正常提醒":
				p.PausedUntil = 0
			case "1 小时":
				p.PausedUntil = time.Now().Add(time.Hour).UnixMilli()
			case "到明天":
				n := time.Now()
				p.PausedUntil = time.Date(n.Year(), n.Month(), n.Day()+1, 0, 0, 0, 0, n.Location()).UnixMilli()
			case "直到手动恢复":
				p.PausedUntil = 9007199254740991
			default:
				return
			}
			a.saveAlertSettings()
		})
	})
}
func (a *desktop) alertRecent(c *ui.Context) {
	ui.Column(c).FillWidth().Margin(12, 0, 0, 0).BorderWidth(0, 0, 1, 0).BorderColor(a.settingsDividerColor()).Children(func() {
		b := ui.ButtonBase(c.Key("recent-presence")).Label("近期动态").Expanded(a.alertActivityOpen).FillWidth().MinHeight(60).Padding(8, 0).FocusRingColor(a.theme.Accent).OnClick(func() { a.alertActivityOpen = !a.alertActivityOpen })
		b.Children(func() {
			ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "近期动态").FontSize(14).FontWeight(500).Grow(1)
				angle := float32(0)
				if a.alertActivityOpen {
					angle = 180
				}
				ui.Icon(c, icons["chevron-down"]).Size(16, 16).Rotate(angle).TextColor(a.theme.TextMuted).Transition(hoverMotion(150))
			})
		})
		if a.alertActivityOpen {
			ui.Column(c).FillWidth().Margin(24, 0, 16, 0).Gap(8).Children(func() {
				recent := a.alerts.recent
				if a.currentAlertScope() != a.alerts.presenceScope {
					recent = nil
				}
				if len(recent) == 0 {
					ui.Text(c, "暂无成员动态。").FontSize(13).TextColor(a.theme.TextMuted)
				}
				for _, text := range recent {
					ui.Text(c, text).Wrap().FontSize(13).LineHeight(1.6)
				}
			})
		}
	})
}

func (a *desktop) settingsInputColor() ui.Color {
	if a.paletteName == "indigo" {
		return ui.Hex("#1E203C")
	}
	if a.paletteName == "plum-orchid" {
		return ui.Hex("#1A1523")
	}
	return ui.Hex("#1E1B24")
}

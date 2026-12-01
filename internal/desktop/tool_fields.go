package desktop

import (
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) toolInput(c *ui.Context, key, label, placeholder string, value *string) ui.Element {
	return ui.TextInput(c.Key(key), value).Label(label).Placeholder(placeholder).FillWidth().MinWidth(0).
		Height(a.mobileSize(37, 40)).FontSize(a.mobileSize(14, 16)).Padding(8, 10).Radius(a.radius(3)).
		Border(1, ui.Transparent).Background(a.colors.composer).PlaceholderColor(alpha(a.theme.TextMuted, .85)).FocusRingColor(a.theme.Accent).FocusRingOffset(-2)
}

func (a *desktop) toolButton(c *ui.Context, text string) ui.Element {
	b := a.toolFocus(ui.Button(c, text)).Height(a.mobileSize(32, 40)).Padding(6, 10).FontSize(12).Radius(a.radius(3)).
		Border(0, ui.Transparent).Background(ui.Transparent).TextColor(a.theme.TextMuted).Transition(hoverMotion(120))
	if b.Hovered() {
		b.Background(alpha(a.settingsLineColor(), .06)).TextColor(a.theme.Text)
	}
	return b
}

// sidebar-tools.css keeps keyboard outlines inside the control, so scroll
// clipping and adjacent result cards cannot hide the focus indicator.
func (a *desktop) toolFocus(e ui.Element) ui.Element {
	return e.FocusRingColor(a.theme.Accent).FocusRingOffset(-2)
}

func (a *desktop) toolEmpty(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(14).LineHeight(1.8).TextColor(a.theme.TextMuted).TextAlign(ui.Center).Margin(48, 12).Padding(24, 0)
}

func (a *desktop) searchFilterFields(c *ui.Context) {
	width, _ := c.Size()
	field := func(key, label, placeholder string, value *string, grow float32) {
		ui.Column(c.Key(key)).Grow(grow).Basis(0).MinWidth(0).Gap(7).Children(func() {
			ui.Text(c, label).Label(label + "标签").FontSize(12).TextColor(a.theme.TextMuted)
			if key == "sender" {
				a.toolInput(c, key+"-input", label, placeholder, value)
			} else {
				a.searchDateField(c, key, label, value)
			}
		})
	}
	clear := func() {
		a.toolButton(c, "清除筛选").AlignSelf(ui.End).OnClick(func() {
			a.searchQuery, a.searchSender, a.searchFrom, a.searchTo = "", "", "", ""
			a.searchInput.Focus(c)
		})
	}
	ui.Column(c.Key("filters")).Padding(16, 0).Gap(12).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.settingsLineColor(), .1)).Children(func() {
		if width > 1100 {
			ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
				field("sender", "发送者", "昵称或用户 ID", &a.searchSender, 1)
				field("from", "开始日期", "YYYY-MM-DD", &a.searchFrom, .8)
				field("to", "结束日期", "YYYY-MM-DD", &a.searchTo, .8)
				clear()
			})
		} else {
			ui.Row(c).Gap(12).Children(func() {
				field("sender", "发送者", "昵称或用户 ID", &a.searchSender, 1)
				field("from", "开始日期", "YYYY-MM-DD", &a.searchFrom, 1)
			})
			ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
				field("to", "结束日期", "YYYY-MM-DD", &a.searchTo, 1)
				ui.Column(c).Grow(1).Basis(0).AlignItems(ui.Stretch).Children(func() {
					a.toolButton(c, "清除筛选").FillWidth().OnClick(func() {
						a.searchQuery, a.searchSender, a.searchFrom, a.searchTo = "", "", "", ""
						a.searchInput.Focus(c)
					})
				})
			})
		}
	})
}

func (a *desktop) searchDateField(c *ui.Context, key, label string, value *string) {
	var input ui.Element
	ui.Box(c.Key(key + "-date")).Children(func() {
		input = a.toolInput(c, key+"-input", label, "年 /月/日", value).Height(a.mobileSize(39, 41)).PlaceholderColor(a.theme.Text).Padding(8, 32, 8, 14)
		button := a.toolFocus(ui.ButtonBase(c.Key(key + "-calendar"))).Label("选择" + label).Tooltip("选择" + label).
			Absolute().Right(6).Top(0).Bottom(0).Width(24).Center().OnClick(func() {
			if a.searchCalendar == key {
				a.searchCalendar = ""
				return
			}
			a.searchCalendar = key
			a.searchCalendarDay, _ = time.ParseInLocation("2006-01-02", *value, time.Local)
			if a.searchCalendarDay.IsZero() {
				a.searchCalendarDay = time.Now()
			}
		})
		button.Children(func() { ui.Icon(c, icons["date-calendar"]).Size(14, 14).TextColor(a.theme.Text) })
	})
	open := a.searchCalendar == key
	ui.PopoverBase(c.Key(key+"-calendar-panel"), input, &open, func(panel ui.Element) {
		panel.Label(label+"日历").Padding(8).Radius(a.radius(6)).Background(a.settingsPanelColor()).Border(1, a.colors.icon).Shadow(0, 5, 16, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
			calendar := ui.Calendar(c, &a.searchCalendarDay).Browse().AutoFocus()
			if calendar.Changed() {
				*value = a.searchCalendarDay.Format("2006-01-02")
				a.searchCalendar = ""
				input.Focus()
			}
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				a.toolButton(c, "清除日期").OnClick(func() { *value = ""; a.searchCalendar = ""; input.Focus() })
				a.toolButton(c, "今天").OnClick(func() { *value = time.Now().Format("2006-01-02"); a.searchCalendar = ""; input.Focus() })
			})
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			a.searchCalendar = ""
			input.Focus()
		}
	})
	if !open && a.searchCalendar == key {
		a.searchCalendar = ""
	}
}

// sidebar-tools.css uses the palette's solid --nc-divider for the header,
// unlike the translucent --nc-line separator used inside settings/content.
func (a *desktop) toolHeaderDivider() ui.Color {
	switch a.paletteName {
	case "indigo":
		return ui.Hex("#212343")
	case "plum-orchid":
		return ui.Hex("#241C30")
	default:
		return a.colors.navigation
	}
}

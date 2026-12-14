package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) taskEditorFields(c *ui.Context, narrow bool, muted ui.Color) {
	title := "新任务"
	if a.redPaper {
		title = "红单"
	}
	if a.editingTask != 0 {
		title = "修改任务"
	}
	ui.Text(c, title).FontSize(14).FontWeight(500)
	ui.Column(c).Gap(12).Margin(16, 0).Children(func() {
		label, placeholder := "任务标题", "接下来要做什么？"
		if a.redPaper {
			label, placeholder = "红单内容", "写下要贴的补充、修改或提醒…"
		}
		a.taskOrderField(c, label, func() {
			a.taskOrderInput(c, "title", "任务内容", placeholder, &a.taskTitle, narrow).MaxLength(200).AutoFocus().OnSubmit(a.saveTask)
		})
		if !a.redPaper {
			a.taskOrderField(c, "截止日期（可选）", func() { a.taskDateField(c, narrow) })
		}
	})
	if !a.redPaper {
		a.toolFocus(ui.ButtonBase(c.Key("options"))).Label("操作人和清单").Expanded(a.taskOptions).MinHeight(32).FillWidth().TextColor(muted).OnClick(func() { a.taskOptions = !a.taskOptions }).Children(func() {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Justify(ui.Start).Children(func() {
				arrow := "▸"
				if a.taskOptions {
					arrow = "▾"
				}
				ui.Text(c, arrow).FontSize(11)
				ui.Text(c, "操作人和清单").FontSize(12)
			})
		})
		if a.taskOptions {
			ui.Column(c).Gap(12).Margin(16, 0).Children(func() {
				a.taskOrderField(c, "操作人", func() {
					a.taskOrderInput(c, "operator", "操作人", "", &a.taskOperator, narrow).MaxLength(60).OnSubmit(a.saveTask)
				})
				a.taskOrderField(c, "清单（每行一项）", func() {
					input := a.taskOrderInputStyle(ui.TextArea(c.Key("items"), &a.taskItems).Label("任务子项").MaxLength(3630).Lines(2, 2), narrow).OnChange(func() { a.taskError = "" })
					a.focusTaskControl(input, "field-items")
				})
			})
		}
	}
	if a.taskError != "" {
		ui.Text(c, a.taskError).Label("任务校验错误").Role(ui.RoleAlert).FontSize(12).LineHeight(1.6).TextColor(ui.Hex("#E2AAA3")).Margin(12, 0, 0, 0).Wrap()
	}
}

func (a *desktop) taskOrderField(c *ui.Context, label string, draw func()) {
	ui.Column(c.Key(label)).Gap(7).FillWidth().Children(func() {
		ui.Text(c, label).Label(label + "标签").FontSize(12).TextColor(alpha(ui.Hex("#D0D0D0"), .72))
		draw()
	})
}

func (a *desktop) taskOrderInputStyle(input ui.Element, narrow bool) ui.Element {
	size := float32(14)
	if narrow {
		size = 16
	}
	return a.toolFocus(input).FillWidth().MinWidth(0).MinHeight(44).Padding(10).FontSize(size).Radius(3).Border(1, ui.Hex("#393840")).Background(ui.Hex("#1B1B22")).TextColor(ui.Hex("#D0D0D0")).PlaceholderColor(alpha(ui.Hex("#D0D0D0"), .72))
}

func (a *desktop) taskOrderInput(c *ui.Context, key, label, placeholder string, value *string, narrow bool) ui.Element {
	input := a.taskOrderInputStyle(ui.TextInput(c.Key(key), value).Label(label).Placeholder(placeholder), narrow).Height(44).OnChange(func() { a.taskError = "" })
	return a.focusTaskControl(input, "field-"+key)
}

func (a *desktop) taskDateField(c *ui.Context, narrow bool) {
	var input ui.Element
	ui.Box(c.Key("task-date")).Children(func() {
		input = a.taskOrderInput(c, "due", "截止日期", "年 /月/日", &a.taskDue, narrow).MaxLength(10).Padding(10, 36, 10, 10).OnSubmit(a.saveTask)
		a.toolFocus(ui.ButtonBase(c)).Label("选择截止日期").Absolute().Right(4).Top(0).Bottom(0).Width(30).Center().OnClick(func() {
			a.taskCalendar = !a.taskCalendar
			a.taskCalendarDay, _ = time.ParseInLocation("2006-01-02", a.taskDue, time.Local)
			if a.taskCalendarDay.IsZero() {
				a.taskCalendarDay = time.Now()
			}
		}).Children(func() { ui.Icon(c, icons["date-calendar"]).Size(16, 16) })
	})
	ui.PopoverBase(c.Key("task-calendar"), input, &a.taskCalendar, func(panel ui.Element) {
		panel.Label("截止日期日历").Padding(8).Radius(a.radius(6)).Background(a.settingsPanelColor()).Border(1, a.colors.icon).Shadow(0, 5, 16, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
			calendar := ui.Calendar(c, &a.taskCalendarDay).Browse().AutoFocus()
			if calendar.Changed() {
				a.taskDue = a.taskCalendarDay.Format("2006-01-02")
				a.taskCalendar = false
				a.taskError = ""
				input.Focus()
			}
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				a.toolButton(c, "清除日期").OnClick(func() { a.taskDue = ""; a.taskCalendar = false; input.Focus() })
				a.toolButton(c, "今天").OnClick(func() { a.taskDue = time.Now().Format("2006-01-02"); a.taskCalendar = false; input.Focus() })
			})
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			a.taskCalendar = false
			input.Focus()
		}
	})
}

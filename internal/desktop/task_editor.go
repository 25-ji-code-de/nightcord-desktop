package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) taskEditor(c *ui.Context) {
	narrow := a.taskContentWidth(c) <= 440
	_, height := c.Size()
	padding, screenHeight := float32(16), min(float32(460), max(float32(340), height*.6))
	if narrow {
		padding = 12
		screenHeight = min(560, max(440, height*.7))
	}
	fg := ui.Hex("#D0D0D0")
	muted := alpha(fg, .72)
	ui.Column(c.Key("task-editor")).Label("任务录入终端").MaxWidth(760).FillWidth().Padding(padding).Margin(0, 0, 28, 0).Radius(12).
		Gradient(ui.Hex("#26262C"), ui.Hex("#1C1C21"), 145).Border(1, ui.Hex("#17171D")).TextColor(fg).Shadow(1, 4, 8, 0, ui.RGBA(21, 18, 29, .25)).Children(func() {
		ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Margin(0, 2, 12, 2).Font(referenceMono()).FontSize(11).LineHeight(1.5).TextColor(muted).Children(func() {
			ui.Text(c, "任务录入")
			ui.Spacer(c)
			state, color := "出单机 · 就绪", ui.Hex("#A5BBAD")
			if a.editingTask != 0 {
				state = "修改已存任务"
			} else if a.stationOccupied("printer") {
				state = "出单机 · 待取单"
				color = ui.Hex("#C4A777")
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(7, 7).Radius(4).Border(1, ui.Hex("#09090C")).Background(color)
				ui.Text(c, state)
			})
		})
		ui.Column(c.Key("screen")).Label("任务录入屏幕").FillWidth().Height(screenHeight).Clip().Radius(5).Border(1, ui.Hex("#08080B")).Background(ui.Hex("#0A0A0C")).Children(func() {
			var body ui.Element
			if narrow {
				body = ui.Column(c.Key("body"))
			} else {
				body = ui.Row(c.Key("body"))
			}
			body.Grow(1).MinHeight(0).AlignItems(ui.Stretch)
			body.Children(func() {
				preview := ui.Scroll(c.Key("preview")).Label("待印内容").TrackScroll(&a.taskPreviewScroll).MinWidth(0).MinHeight(0).Padding(padding, padding+10, padding, padding).Background(ui.Hex("#15151B")).BorderColor(ui.Hex("#3C3B42"))
				if narrow {
					preview.Height(140).Shrink(0).BorderWidth(0, 0, 1, 0)
				} else {
					preview.Width((min(a.taskContentWidth(c), 760)-2*padding-4)*.425).Shrink(0).BorderWidth(0, 1, 0, 0)
				}
				preview.Children(func() { a.taskOrderPreview(c, narrow, muted) })
				entry := ui.Scroll(c.Key("entry")).Label("任务字段").TrackScroll(&a.taskEditorScroll).MinWidth(0).MinHeight(0).Padding(padding, padding+10, padding, padding)
				if narrow {
					entry.Grow(1)
				} else {
					entry.Grow(1).Basis(0)
				}
				entry.Children(func() {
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
				})
			})
			var keyboard ui.Element
			if narrow {
				keyboard = ui.Column(c.Key("keyboard")).Gap(12).Padding(12)
			} else {
				keyboard = ui.Row(c.Key("keyboard")).Gap(16).Padding(12, 16).AlignItems(ui.Center)
			}
			keyboard.Background(ui.Hex("#19191F")).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#3C3B42")).Shrink(0)
			keyboard.Label("任务终端操作区").Children(func() {
				if a.editingTask == 0 {
					a.taskPaperSelector(c, narrow)
				}
				if !narrow {
					ui.Spacer(c)
				}
				ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
					a.toolButton(c, "收起").Height(44).TextColor(muted).OnClick(func() { a.cancelTaskEdit(); a.taskOpenHandle.Focus(c) })
					label := "交印"
					if a.editingTask != 0 {
						label = "保存修改"
					}
					b := a.toolFocus(ui.ButtonBase(c)).Label(label).Height(44).Padding(8, 20).Radius(a.radius(4)).Border(1, ui.Hex("#696171")).Background(ui.Hex("#49414F")).FontSize(13).OnClick(a.saveTask)
					if b.Pressed() {
						b.Background(ui.Hex("#38313F"))
					} else if b.Hovered() {
						b.Background(ui.Hex("#5B5064"))
					}
					b.Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() { ui.Icon(c, icons["task-printer-tool"]).Size(17, 17); ui.Text(c, label).LineHeight(1.4) })
					})
				})
			})
		})
	})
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
func (a *desktop) taskOrderPreview(c *ui.Context, narrow bool, muted ui.Color) {
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).Gap(8).Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#3C3B42")).Font(referenceMono()).FontSize(11).LineHeight(1.5).TextColor(muted).Children(func() {
			label, number := "待印内容", max(1, a.nextTaskID)
			if a.editingTask != 0 {
				label, number = "修改中", a.editingTask
			}
			ui.Text(c, label)
			ui.Spacer(c)
			if a.redPaper {
				ui.Text(c, "红单").TextColor(ui.Hex("#E2AAA3"))
			} else {
				ui.Textf(c, "#%03d", number)
			}
		})
		title := strings.TrimSpace(a.taskTitle)
		if title == "" {
			title = "等待输入任务…"
			if a.redPaper {
				title = "等待输入补充…"
			}
		}
		size, top, bottom := float32(16), float32(16), float32(12)
		if narrow {
			size, top, bottom = 14, 10, 8
		}
		ui.Text(c, title).Label("待印标题").FontSize(size).FontWeight(500).LineHeight(1.6).Margin(top, 0, bottom, 0).Wrap()
		if !a.redPaper {
			var meta ui.Element
			if narrow {
				meta = ui.Row(c).Wrap().Gap(6)
			} else {
				meta = ui.Column(c).Gap(6)
			}
			meta.FontSize(11).TextColor(muted).Children(func() {
				operator := strings.TrimSpace(a.taskOperator)
				if operator == "" {
					operator = "未署名"
				}
				ui.Text(c, operator)
				if a.taskDue != "" {
					ui.Text(c, "截止 "+a.taskDue)
				}
			})
			items := taskPreviewItems(a.taskItems)
			if len(items) > 0 {
				top := float32(16)
				if narrow {
					top = 8
				}
				ui.Column(c).Margin(top, 0, 0, 0).Children(func() {
					for i, text := range items {
						ui.Row(c).Gap(6).AlignItems(ui.Start).Children(func() {
							ui.Textf(c, "%d.", i+1).Width(16).TextAlign(ui.End).Font(referenceMono()).FontSize(10).TextColor(muted).Margin(6, 0, 0, 0)
							ui.Text(c, text).Grow(1).MinWidth(0).Padding(4, 0).FontSize(12).LineHeight(1.7).Wrap().BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .043))
						})
					}
				})
			}
		}
	})
}
func taskPreviewItems(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

func (a *desktop) taskPaperSelector(c *ui.Context, narrow bool) {
	row := ui.Row(c.Key("paper-selector")).Label("添加任务纸张").Role(ui.RoleRadioGroup).Gap(8)
	if narrow {
		row.FillWidth()
	}
	row.Children(func() {
		for _, red := range []bool{false, true} {
			label, key, color := "黑单 · 任务", "black", ui.Hex("#D0D0D0")
			if red {
				label, key, color = "红单 · 贴条", "red", ui.Hex("#E2AAA3")
			}
			choose := func() { a.taskPaperFocus = key; a.redPaper = red; a.taskCalendar = false; a.taskError = "" }
			selected := a.redPaper == red
			b := a.toolFocus(ui.ButtonBase(c.Key(key))).Label(label).Role(ui.RoleRadio).Checked(selected).TabStop(selected).Height(44).Padding(10, 12).Radius(3).Border(1, ui.Hex("#42414A")).Background(ui.Hex("#27262E")).TextColor(color).OnClick(choose)
			if narrow {
				b.Grow(1).Basis(0)
			}
			if b.Hovered() {
				b.Background(ui.Hex("#34323D"))
			}
			if selected {
				b.Background(ui.Hex("#3B3646")).BorderColor(ui.Hex("#8B819F"))
			}
			if a.taskPaperFocus == key {
				b.Focus()
				a.taskPaperFocus = ""
			}
			for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
				b.OnShortcut(0, key, func() {
					a.redPaper = !red
					a.taskCalendar = false
					a.taskError = ""
					a.taskPaperFocus = "black"
					if a.redPaper {
						a.taskPaperFocus = "red"
					}
				})
			}
			b.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					dot := ui.Box(c).Size(7, 7).Radius(4).Border(1, color)
					if selected {
						dot.Background(color)
					}
					ui.Text(c, label).FontSize(12)
				})
			})
		}
	})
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

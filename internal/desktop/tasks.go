package desktop

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) taskContentWidth(c *ui.Context) float32 {
	w, _ := c.Size()
	if !a.mobile {
		w -= navigationWidth
		if a.showMembers {
			w -= membersWidth
		}
	}
	return min(w, 1040) - a.mobileSize(56, 40)
}

func (a *desktop) tasksPanel(c *ui.Context) {
	a.panelFrame(c, "tasks:"+a.currentTaskScope(), "任务", "check", func() {
		narrow := a.taskContentWidth(c) <= 620
		var head ui.Element
		if narrow {
			head = ui.Column(c).Gap(16).Margin(0, 0, 24, 0)
		} else {
			head = ui.Row(c).Gap(24).AlignItems(ui.Center).Margin(0, 0, 28, 0)
		}
		head.Children(func() {
			copy := ui.Column(c).Grow(1).MinWidth(0)
			if narrow {
				copy.Grow(0)
			}
			copy.Children(func() {
				var line ui.Element
				if narrow {
					line = ui.Row(c).AlignItems(ui.Center).Gap(12)
				} else {
					line = ui.Column(c)
				}
				line.Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Children(func() {
						titleSize, bodySize, gap := float32(20), float32(13), float32(8)
						if narrow {
							titleSize, bodySize, gap = 18, 12, 4
						}
						ui.Text(c, "任务台").FontSize(titleSize).FontWeight(600).LineHeight(1.4)
						ui.Text(c, "记下接下来要做的事。").FontSize(bodySize).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(gap, 0, 0, 0)
					})
					row := ui.Row(c).Gap(12).AlignItems(ui.Center)
					if !narrow {
						row.Margin(20, 0, 0, 0)
					}
					row.Children(func() {
						a.taskButton(c, "添加任务", "添加任务", "edit", func() { a.taskEditorOpen = true }).Height(a.taskControlHeight(c)).Bind(&a.taskOpenHandle)
						if !narrow {
							ui.Text(c, "仅保存在此设备").FontSize(11).TextColor(a.theme.TextMuted)
						}
					})
				})
				if narrow {
					ui.Text(c, "仅保存在此设备").FontSize(11).TextColor(a.theme.TextMuted).Margin(8, 0, 0, 0)
				}
			})
			size := float32(144)
			if narrow && !a.stationOccupied("printer") {
				size = 120
			}
			gap := float32(24)
			if a.taskContentWidth(c) <= 440 {
				gap = 16
			}
			size = min(size, max(0, (a.taskContentWidth(c)-gap)/2))
			ui.Row(c).Label("任务设备台").Gap(gap).AlignItems(ui.End).AlignSelf(ui.Center).Padding(0, 0, 4, 0).Children(func() {
				ui.Column(c).Width(size).AlignItems(ui.Center).Children(func() {
					a.taskPocket(c, "printer", size)
					ui.ButtonBase(c).Label("出单机").Size(size, size).OnClick(func() { a.taskEditorOpen = true }).Children(func() { ui.Image(c, icons["task-printer"]).Size(size, size) })
					status := "就绪"
					if a.stationOccupied("printer") {
						status = "待取单"
					}
					ui.Row(c).Gap(6).Margin(6, 0, 0, 0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "添加任务").FontSize(11).TextColor(a.theme.TextMuted)
						ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Size(4, 4).Radius(2).Background(ui.Hex("#B0C4B5"))
							ui.Text(c, status).FontSize(11).TextColor(a.theme.TextMuted)
						})
					})
				})
				ui.Column(c).Width(size).AlignItems(ui.Center).Children(func() {
					a.taskPocket(c, "clock", size)
					a.taskClock(c, size)
					ui.Text(c, "打卡钟").FontSize(11).TextColor(a.theme.TextMuted).Margin(6, 0, 0, 0)
				})
			})
		})
		if a.taskEditorOpen {
			a.taskEditor(c)
		}
		if a.taskError != "" && !a.taskEditorOpen {
			ui.Text(c, a.taskError).FontSize(13).TextColor(ui.Hex("#FFADB7")).Margin(0, 0, 16, 0)
		}
		ui.Row(c).Wrap().Gap(14).Children(func() {
			for _, s := range a.slips {
				if s.Station == "printer" {
					continue
				}
				ui.Column(c.Key(fmt.Sprintf("loose-%d", s.ID))).Width(220).Margin(0, 0, 20, 0).Children(func() {
					a.redSlip(c, s, true, 0)
					label := "选择贴条"
					if a.selectedSlip == s.ID {
						label = "取消选择"
					}
					a.focusTaskControl(ui.Button(c, label), fmt.Sprintf("slip:%d", s.ID)).FontSize(11).OnClick(func() {
						if a.selectedSlip == s.ID {
							a.selectedSlip = 0
						} else {
							a.selectedSlip = s.ID
						}
					})
				})
			}
		})
		remaining, archived := 0, 0
		for _, t := range a.tasks {
			if t.Archived {
				archived++
			} else if t.Station == "" {
				remaining++
			}
		}
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "任务轨道").FontSize(14).FontWeight(600)
			ui.Textf(c, "轨上 %d 张", remaining).FontSize(11).TextColor(a.theme.TextMuted)
		})
		ui.Row(c).Gap(20).Margin(6, 0, 0, 0).Children(func() {
			for i, label := range []string{"全部任务", "未完成", "已完成"} {
				a.filterTab(c, label, a.taskFilter == i, func() { a.taskFilter = i; a.taskScroll.X = 0 }).FontSize(12)
			}
		})
		a.taskRail(c)
		rail := ui.ScrollHorizontal(c.Key("task-rail")).Label("任务横向轨道").Focusable().TrackScroll(&a.taskScroll).Padding(42, 10, 12, 10).Margin(-28, 0, 0, 0)
		a.taskRailKeys(rail)
		rail.Children(func() {
			ui.Row(c).Gap(18).AlignItems(ui.Start).Children(func() {
				shown := 0
				for _, t := range a.tasks {
					if t.Archived || t.Station != "" || a.taskFilter == 1 && t.Done || a.taskFilter == 2 && !t.Done {
						continue
					}
					shown++
					a.taskTicket(c, t)
				}
				if shown == 0 {
					label := "轨道空着。"
					if a.taskFilter == 1 {
						label = "没有未完成的任务。"
					} else if a.taskFilter == 2 {
						label = "没有已完成的任务。"
					}
					ui.Text(c, label).FontSize(14).LineHeight(1.8).TextColor(a.theme.TextMuted).Padding(20, 0).MinHeight(62)
				}
			})
		})
		archive := ui.ButtonBase(c.Key("archive")).Label("归档抽屉").Height(50).Padding(0, 16).Margin(16, 0, 0, 0).Gradient(ui.Hex("#393939"), ui.Hex("#313131"), 145).Border(1, ui.Hex("#232229")).Radius(a.radius(4)).OnClick(func() { a.archiveOpen = !a.archiveOpen })
		if drag, ok := ui.Drop[taskDrag](archive); ok && drag.Scope == a.currentTaskScope() && !drag.Slip {
			a.archiveTask(drag.ID)
		}
		a.focusTaskControl(archive, "archive")
		archive.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
				ui.Box(c).Size(32, 10).Background(ui.Hex("#24232A")).Border(2, ui.Hex("#19191F"))
				ui.Text(c, "归档抽屉").FontSize(11).Padding(3, 8).Border(1, ui.Hex("#1E1E24")).Background(ui.Hex("#DEDDD2")).TextColor(ui.Hex("#57594F"))
				ui.Spacer(c)
				ui.Textf(c, "%d 张", archived).Font("Consolas").FontSize(11).TextColor(a.theme.TextMuted)
			})
		})
		if a.archiveOpen {
			ui.Row(c).Wrap().Gap(16).Padding(16).Children(func() {
				if archived == 0 {
					ui.Text(c, "抽屉是空的。").FontSize(13)
				}
				for _, t := range a.tasks {
					if t.Archived {
						a.taskTicket(c, t)
					}
				}
			})
		}
		if a.deletedTask != nil {
			ui.Row(c).Margin(12, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "已删除："+a.deletedTask.Title).Tooltip(a.deletedTask.Title).SingleLine().MinWidth(0).FontSize(12).Grow(1)
				a.focusTaskControl(ui.Button(c, "撤销删除"), "undo").Disabled(len(a.tasks) >= 200).OnClick(a.undoDelete)
			})
		}
	})
}

func (a *desktop) taskEditor(c *ui.Context) {
	ui.Column(c.Key("task-editor")).MaxWidth(540).FillWidth().Padding(20).Gap(16).Margin(0, 0, 24, 0).Background(ui.Hex("#FAF8F0")).TextColor(ui.Hex("#292A29")).Border(1, ui.Hex("#D8D6CD")).Children(func() {
		title := "开单"
		if a.editingTask != 0 {
			title = "修改任务"
		}
		ui.Text(c, title).FontSize(16).FontWeight(600)
		if a.editingTask == 0 {
			ui.Row(c).Gap(8).Children(func() {
				a.taskButton(c, "黑单 · 任务", "黑单 · 任务", "", func() { a.redPaper = false })
				a.taskButton(c, "红单 · 贴条", "红单 · 贴条", "", func() { a.redPaper = true })
			})
		}
		var fields ui.Element
		if a.redPaper || a.taskContentWidth(c) <= 440 {
			fields = ui.Column(c).Gap(16)
		} else {
			fields = ui.Row(c).Gap(16)
		}
		fields.Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				label := "任务标题"
				if a.redPaper {
					label = "红单内容"
				}
				ui.Text(c, label).FontSize(12).TextColor(ui.Hex("#686962"))
				ui.TextInput(c, &a.taskTitle).Label("任务内容").AutoFocus().Placeholder("想要完成什么？").FontSize(14).Height(40).Background(ui.Hex("#F2F0E8")).TextColor(ui.Hex("#292A29")).OnSubmit(a.saveTask)
			})
			if !a.redPaper {
				ui.Column(c).Grow(.65).MinWidth(140).Gap(6).Children(func() {
					ui.Text(c, "截止日期（可选）").FontSize(12).TextColor(ui.Hex("#686962"))
					ui.TextInput(c, &a.taskDue).Label("截止日期").Placeholder("YYYY-MM-DD").Height(40).Background(ui.Hex("#F2F0E8")).TextColor(ui.Hex("#292A29"))
				})
			}
		})
		if !a.redPaper {
			ui.Button(c, "更多选项").FontSize(12).Height(32).Background(ui.Transparent).TextColor(ui.Hex("#686962")).OnClick(func() { a.taskOptions = !a.taskOptions })
			if a.taskOptions {
				ui.TextInput(c, &a.taskOperator).Label("经手人").Placeholder(a.nickname)
				ui.TextArea(c, &a.taskItems).Label("任务子项").Placeholder("每行一个子项").Lines(2, 5)
			}
		}
		if a.taskError != "" {
			ui.Text(c, a.taskError).TextColor(ui.Hex("#963E36"))
		}
		ui.Row(c).Gap(12).Justify(ui.End).Children(func() {
			ui.Button(c, "取消").OnClick(func() { a.cancelTaskEdit(); a.taskOpenHandle.Focus(c) })
			label := "交印"
			if a.editingTask != 0 {
				label = "保存修改"
			}
			a.taskButton(c, label, label, "printer", a.saveTask).Disabled(strings.TrimSpace(a.taskTitle) == "")
		})
	})
}

func (a *desktop) taskTicket(c *ui.Context, t task) {
	ticket := ui.Column(c.Key(fmt.Sprintf("ticket-%d", t.ID))).Width(276)
	if drag, ok := ui.Drop[taskDrag](ticket); ok && drag.Scope == a.currentTaskScope() {
		if drag.Slip {
			a.attachSlip(drag.ID, t.ID)
		} else if !t.Archived {
			a.moveTask(drag.ID, t.ID)
		}
	}
	ticket.Children(func() {
		if !t.Archived {
			ui.Image(c, icons["task-hanger"]).Label(fmt.Sprintf("拖动任务 %d", t.ID)).Absolute().Top(-40).Left(102).Size(72, 56).ZIndex(2).Drag(taskDrag{ID: t.ID, Scope: a.currentTaskScope()})
		}
		a.taskSheet(c, t, true)
		ui.Row(c).Gap(4).Margin(10, 0, 0, 0).Children(func() {
			label, icon := "送入打卡钟", "stamp"
			if t.Done {
				label, icon = "再次开工", "undo"
			}
			if t.Archived {
				label = "取出并重新计时"
			}
			a.taskButton(c, label, fmt.Sprintf("完成任务 %d", t.ID), icon, func() {
				if t.Done {
					a.hangTask(t.ID)
				} else {
					a.stampTask(t.ID)
				}
			}).Grow(1).Height(36).Padding(8).FontSize(12)
			a.taskAction(c, "编辑", fmt.Sprintf("编辑任务 %d", t.ID), "edit", func() { a.editTask(t.ID) })
			a.taskAction(c, "删除", fmt.Sprintf("删除任务 %d", t.ID), "trash", func() { a.deleteTask(t.ID) })
		})
		if t.Done && !t.Archived {
			ui.Button(c, "收入抽屉").Height(32).FontSize(11).Background(ui.Transparent).Border(0, ui.Transparent).OnClick(func() { a.archiveTask(t.ID) })
		}
	})
}

func (a *desktop) toggleTask(t *task) {
	now := time.Now().Unix()
	if t.Done {
		t.Done = false
		t.Archived = false
		t.Sessions = append(t.Sessions, taskSession{Start: now})
	} else {
		t.Done = true
		if len(t.Sessions) == 0 {
			t.Sessions = append(t.Sessions, taskSession{})
		}
		t.Sessions[len(t.Sessions)-1].End = now
	}
}

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) taskControlHeight(c *ui.Context) float32 {
	if a.taskContentWidth(c) <= 440 {
		return 44
	}
	return 40
}

func (a *desktop) taskButton(c *ui.Context, text, label, icon string, action func()) ui.Element {
	b := ui.ButtonBase(c).Label(label).Height(40).Padding(8, 14).Radius(a.radius(4)).Border(1, ui.Hex("#1E1E24")).Gradient(ui.Hex("#3C3C3C"), ui.Hex("#313131"), 145).TextColor(ui.Hex("#D0D0D0")).FontSize(13).Shadow(0, 2, 0, 0, ui.RGBA(23, 21, 29, .5)).Transition(hoverMotion(100)).OnClick(action)
	a.taskButtonFocus(b, label)
	if b.Hovered() {
		b.Background(ui.Hex("#444444"))
	}
	if b.Pressed() {
		b.Translate(0, 1)
	}
	return b.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.Center).Gap(8).Children(func() {
			if icon != "" {
				ui.Icon(c, icons["task-"+icon+"-tool"]).Size(17, 17)
			}
			ui.Text(c, text).LineHeight(1.4)
		})
	})
}
func (a *desktop) taskAction(c *ui.Context, text, label, icon string, action func()) {
	b := ui.ButtonBase(c).Label(label).Tooltip(text).Size(36, 36).Center().Radius(a.radius(4)).TextColor(a.theme.TextMuted).OnClick(action)
	if b.Hovered() {
		b.Background(ui.RGBA(255, 255, 255, .06))
	}
	b.Children(func() { ui.Icon(c, icons["task-"+icon+"-tool"]).Size(17, 17) })
}
func (a *desktop) taskRail(c *ui.Context) {
	ui.Row(c).Height(44).Margin(8, 0, 0, 0).AlignItems(ui.Center).ZIndex(2).Children(func() {
		ui.Box(c).Absolute().Left(20).Right(20).Top(15).Height(15).Radius(3).Border(1, ui.Hex("#222128")).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.Hex("#929096"), At: 0}, {Color: ui.Hex("#5C5A64"), At: .18}, {Color: ui.Hex("#494750"), At: .45}, {Color: ui.Hex("#33313A"), At: .78}, {Color: ui.Hex("#222128"), At: .80}, {Color: ui.Hex("#44414B"), At: 1}}}).Shadow(1, 3, 3, 0, ui.RGBA(28, 23, 45, .33))
		wheel := func(direction int) {
			label, glyph := "向左滚动任务", "‹"
			if direction > 0 {
				label, glyph = "向右滚动任务", "›"
			}
			ui.ButtonBase(c).Label(label).ZIndex(1).Size(44, 44).Center().OnClick(func() { a.taskScroll.ScrollTo(a.taskScroll.X+float32(direction)*220, 0, ui.Smooth) }).Children(func() {
				ui.Image(c, icons["task-wheel"]).Absolute().Left(9).Top(6).Size(26, 32).Shadow(1, 2, 2, 0, ui.RGBA(24, 19, 31, .38))
				ui.Box(c).Absolute().Left(10).Top(7).Size(24, 30).ZIndex(1).Draw(func(p *ui.Painter, r ui.Rect) {
					for y := float32(0); y < 30; y += 4 {
						p.Fill(ui.Rect{X: r.X, Y: r.Y + y, W: r.W, H: 1}, ui.RGBA(19, 17, 24, .33), 0)
						p.Fill(ui.Rect{X: r.X, Y: r.Y + y + 1, W: r.W, H: 1}, ui.RGBA(255, 255, 255, .06), 0)
					}
				})
				ui.Text(c, glyph).ZIndex(1).FontSize(20).TextColor(ui.Hex("#D0CFD3"))
			})
		}
		wheel(-1)
		grip := ui.ButtonBase(c).Label("拖动任务横杆").Grow(1).Height(44)
		if dx, _, ok := grip.Dragged(); ok {
			a.taskScroll.X -= dx
		}
		wheel(1)
	})
}
func (a *desktop) taskSheet(c *ui.Context, t task, interactive bool) ui.Element {
	return ui.Column(c).Label(fmt.Sprintf("任务纸 %d", t.ID)).Width(276).Gradient(ui.Hex("#FFFDF6"), ui.Hex("#FAF8F0"), 145).Border(1, ui.Hex("#DEDCD3")).TextColor(ui.Hex("#292A29")).Shadow(2, 4, 6, 0, ui.RGBA(32, 29, 41, .13)).Children(func() {
		ui.Column(c).Padding(18, 18, 16, 18).LineHeight(1.5).Children(func() {
			if interactive && a.selectedSlip != 0 {
				ui.Button(c, "贴在这里").Height(40).Margin(0, 0, 12, 0).TextColor(ui.Hex("#963E36")).Background(ui.Hex("#F3E5DC")).OnClick(func() { a.attachSlip(a.selectedSlip, t.ID) })
			}
			head := ui.Row(c).Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#D8D7CD")).AlignItems(ui.Center)
			if interactive {
				head.Label(fmt.Sprintf("拖动任务纸 %d", t.ID)).Drag(taskDrag{ID: t.ID, Scope: a.currentTaskScope()})
			}
			head.Children(func() {
				ui.Text(c, a.currentRoomLabel()).FontSize(11).TextColor(ui.Hex("#686962")).SingleLine().MinWidth(0).Grow(1)
				ui.Textf(c, "#%03d", t.ID).Font(referenceMono()).FontSize(18).LineHeight(1)
			})
			ui.Text(c, t.Title).FontSize(18).FontWeight(600).LineHeight(1.5).Margin(12, 0)
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				operator := t.Operator
				if operator == "" {
					operator = a.nickname
				}
				ui.Text(c, operator).FontSize(12).TextColor(ui.Hex("#686962")).Grow(1)
				status := "待处理"
				color := ui.Hex("#686962")
				active := len(t.Sessions) > 0 && t.Sessions[len(t.Sessions)-1].End == 0
				if active {
					status = "进行中"
					color = ui.Hex("#292A29")
				}
				if t.Done {
					status = "已完成"
					color = ui.Hex("#546D61")
				}
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					dot := ui.Box(c).Size(6, 6).Radius(3).Border(1, color)
					if active {
						dot.Background(color)
					}
					ui.Text(c, status).FontSize(11).TextColor(color)
				})
			})
			if t.Created > 0 {
				ui.Text(c, time.Unix(t.Created, 0).Format("2006-01-02 15:04")).Font(referenceMono()).FontSize(10).TextColor(ui.Hex("#686962")).Margin(4, 0, 0, 0)
			}
			for i, item := range t.Items {
				height := float32(32)
				if !interactive || a.taskContentWidth(c) <= 440 {
					height = 44
				}
				entry := ui.Row(c).MinHeight(height).AlignItems(ui.Center)
				if i == 0 {
					entry.Margin(10, 0, 0, 0)
				}
				entry.Children(func() {
					if interactive {
						a.taskCheckbox(c, t.ID, i, item)
					} else {
						ui.Text(c, item.Text).FontSize(13)
					}
				})
			}
			if t.Due != "" {
				label, color := "截止 "+t.Due, ui.Hex("#686962")
				if !t.Done && t.Due < time.Now().Format("2006-01-02") {
					label += " · 已逾期"
					color = ui.Hex("#963E36")
				}
				ui.Text(c, label).FontSize(11).TextColor(color).Margin(10, 0, 0, 0)
			}
			for _, text := range t.Notes {
				ui.Text(c, text).Padding(10).FontSize(13).Margin(14, 0, 0, 3).Background(ui.Hex("#F3E5DC")).TextColor(ui.Hex("#963E36"))
			}
			for _, slip := range t.Slips {
				ui.Column(c.Key(slip.ID)).Margin(14, -8, 0, 3).Children(func() {
					target := 0
					if interactive {
						target = t.ID
					}
					a.redSlip(c, slip, false, target)
				})
			}
		})
		taskTimecard(c, t)
	})
}
func taskDuration(seconds int64) string {
	seconds = max(0, seconds)
	if seconds < 60 {
		return fmt.Sprintf("%d 秒", seconds)
	}
	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%d 分", minutes)
	}
	return fmt.Sprintf("%d 时 %d 分", minutes/60, minutes%60)
}
func taskTimecard(c *ui.Context, t task) {
	rule, ink := ui.Hex("#B4BFBE"), ui.Hex("#292A29")
	ui.Column(c).Padding(14, 18, 18, 18).BorderWidth(1, 0, 0, 0).BorderColor(rule).TextColor(ui.Hex("#5B7078")).Children(func() {
		ui.Text(c, "工时记录").FontSize(11).FontWeight(500).LineHeight(1.4).Margin(0, 0, 8, 0)
		row := func(cells [4]string, header bool) {
			ui.Row(c).Children(func() {
				for i, value := range cells {
					width := float32(59.5)
					if i == 0 {
						width = 47.6
					}
					if i == 3 {
						width = 71.4
					}
					cell := ui.Box(c).Width(width).Height(23).BorderWidth(0, 1, 1, 0).BorderColor(rule).Center()
					if i == 0 {
						cell.BorderWidth(0, 1, 1, 1)
					}
					if header {
						cell.BorderWidth(1, 1, 1, 0)
						if i == 0 {
							cell.BorderWidth(1, 1, 1, 1)
						}
						cell.Background(ui.RGBA(91, 112, 120, .03))
					}
					cell.Children(func() {
						label := ui.Text(c, value).FontSize(12).Font(referenceMono()).FontWeight(500).TextColor(ink)
						if header {
							label.Font("Segoe UI").FontSize(11).FontWeight(400).TextColor(ui.Hex("#5B7078"))
						}
					})
				}
			})
		}
		row([4]string{"日期", "开工", "收工", "小计"}, true)
		total := int64(0)
		closed := false
		for _, session := range t.Sessions {
			var cells [4]string
			day := session.Start
			if day == 0 {
				day = session.End
			}
			if day > 0 {
				cells[0] = time.Unix(day, 0).Format("01-02")
			}
			if session.Start > 0 {
				cells[1] = time.Unix(session.Start, 0).Format("15:04")
			}
			if session.End > 0 {
				cells[2] = time.Unix(session.End, 0).Format("15:04")
				if time.Unix(session.End, 0).Format("01-02") != cells[0] {
					cells[2] = time.Unix(session.End, 0).Format("01-02 15:04")
				}
			}
			if session.Start > 0 && session.End > 0 {
				duration := max(0, session.End-session.Start)
				total += duration
				closed = true
				cells[3] = taskDuration(duration)
			}
			row(cells, false)
		}
		for i := len(t.Sessions); i < 4; i++ {
			row([4]string{}, false)
		}
		if closed {
			ui.Text(c, "累计　"+taskDuration(total)).Font(referenceMono()).FontSize(11).AlignSelf(ui.End).Margin(8, 0, 0, 0)
		}
	})
}
func (a *desktop) redSlip(c *ui.Context, s taskSlip, draggable bool, attached int) ui.Element {
	paper := ui.Column(c).Padding(10, 12, 6, 12).Background(ui.Hex("#F3E5DC")).Border(1, ui.RGBA(184, 140, 125, .4)).TextColor(ui.Hex("#963E36")).FontSize(13).LineHeight(1.6).Shadow(1, 2, 2, 0, ui.RGBA(68, 38, 31, .13))
	if draggable {
		paper.Label(fmt.Sprintf("拖动红单 %d", s.ID)).Drag(taskDrag{ID: s.ID, Scope: a.currentTaskScope(), Slip: true})
	}
	return paper.Children(func() {
		ui.Text(c, "红单").FontSize(11).FontWeight(500).Padding(0, 0, 5, 0).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(184, 140, 125, .63))
		ui.Text(c, s.Text).Margin(8, 0, 4, 0)
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			if s.Created > 0 {
				ui.Text(c, time.Unix(s.Created, 0).Format("2006-01-02 15:04")).Font(referenceMono()).FontSize(10)
			}
			ui.Spacer(c)
			if attached != 0 {
				ui.Button(c, "取下").Label(fmt.Sprintf("取下红单 %d", s.ID)).Height(32).FontSize(11).Background(ui.Transparent).TextColor(ui.Hex("#963E36")).Border(0, ui.Transparent).OnClick(func() { a.detachSlip(attached, s.ID) })
			}
		})
	})
}

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"strings"
	"time"
)

func (a *desktop) stationOccupied(station string) bool {
	for _, t := range a.tasks {
		if t.Station == station {
			return true
		}
	}
	if station == "printer" {
		for _, s := range a.slips {
			if s.Station == station {
				return true
			}
		}
	}
	return false
}
func (a *desktop) openTaskEditor() {
	if !a.taskEditorOpen && a.editingTask == 0 {
		a.taskOperator = a.taskLastOperator
		if a.taskOperator == "" {
			a.taskOperator = a.nickname
		}
	}
	a.taskEditorOpen = true
	a.taskFocus = "field-title"
}

func (a *desktop) cancelTaskEdit() {
	a.taskOptions, a.redPaper, a.taskCalendar = false, false, false
	a.taskPaperFocus = ""
	a.taskEditorScroll, a.taskPreviewScroll = ui.ScrollState{}, ui.ScrollState{}
	a.taskEditorOpen = false
	a.editingTask = 0
	a.taskTitle = ""
	a.taskDue = ""
	a.taskItems = ""
	a.taskError = ""
	a.taskOperator = ""
}
func (a *desktop) editTask(id int) {
	for _, t := range a.tasks {
		if t.ID == id {
			a.taskEditorOpen = true
			a.editingTask = id
			a.taskTitle = t.Title
			a.taskDue = t.Due
			a.taskOperator = t.Operator
			var items []string
			for _, item := range t.Items {
				items = append(items, item.Text)
			}
			a.taskItems = strings.Join(items, "\n")
			a.redPaper = false
			a.taskOptions = true
			a.taskCalendar = false
			a.taskFocus = "field-title"
			return
		}
	}
}
func (a *desktop) setTaskItem(id, index int, text string, done bool) {
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.ID == id && index >= 0 && index < len(t.Items) && t.Items[index].Text == text {
			t.Items[index].Done = done
			a.persist()
			return
		}
	}
}
func (a *desktop) detachSlip(taskID, slipID int) {
	if len(a.slips) >= 200 {
		a.taskError = "红单已达到 200 张上限"
		return
	}
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.ID != taskID {
			continue
		}
		for j, s := range t.Slips {
			if s.ID == slipID {
				s.Station = ""
				a.slips = append(a.slips, s)
				t.Slips = append(t.Slips[:j], t.Slips[j+1:]...)
				a.persist()
				return
			}
		}
	}
}

func (a *desktop) hangTask(id int) {
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.ID != id {
			continue
		}
		if t.Station == "" && !t.Archived && !t.Done && len(t.Sessions) > 0 && t.Sessions[len(t.Sessions)-1].End == 0 {
			return
		}
		if t.Station != "clock" {
			t.Done = false
			t.Sessions = append(t.Sessions, taskSession{Start: time.Now().Unix()})
		}
		t.Station = ""
		t.Archived = false
		a.taskFilter = 0
		a.taskFocus = fmt.Sprintf("ticket:%d", id)
		a.taskError = ""
		a.persist()
		return
	}
}
func (a *desktop) stampTask(id int) {
	for _, t := range a.tasks {
		if t.Station == "clock" {
			a.taskError = "钟口还有已盖印的单，请先取回。"
			return
		}
	}
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.ID == id && !t.Archived && t.Station == "" && !t.Done {
			a.toggleTask(t)
			t.Station = "clock"
			a.taskFocus = "clock"
			a.taskError = ""
			a.persist()
			return
		}
	}
}
func (a *desktop) archiveTask(id int) {
	for i := range a.tasks {
		t := &a.tasks[i]
		if t.ID == id {
			if !t.Done {
				a.taskError = "请先给进行中的任务打卡。"
				return
			}
			t.Station = ""
			t.Archived = true
			a.taskFocus = "archive"
			a.taskError = ""
			a.persist()
			return
		}
	}
}
func (a *desktop) attachSlip(id, taskID int) {
	for i, s := range a.slips {
		if s.ID != id || s.Station == "printer" {
			continue
		}
		for j := range a.tasks {
			if a.tasks[j].ID == taskID {
				a.tasks[j].Slips = append(a.tasks[j].Slips, s)
				a.slips = append(a.slips[:i], a.slips[i+1:]...)
				a.selectedSlip = 0
				a.persist()
				return
			}
		}
	}
}
func (a *desktop) moveTask(id, before int) {
	if id == before {
		return
	}
	from, to := -1, -1
	for i, t := range a.tasks {
		if t.ID == id {
			from = i
		}
		if t.ID == before {
			to = i
		}
	}
	if from < 0 || to < 0 {
		return
	}
	item := a.tasks[from]
	a.tasks = append(a.tasks[:from], a.tasks[from+1:]...)
	if from < to {
		to--
	}
	a.tasks = append(a.tasks, task{})
	copy(a.tasks[to+1:], a.tasks[to:])
	a.tasks[to] = item
	a.persist()
}
func (a *desktop) taskPocket(c *ui.Context, station string, size float32) {
	for _, t := range a.tasks {
		if t.Station != station {
			continue
		}
		ui.Column(c.Key(fmt.Sprintf("%s-pocket-%d", station, t.ID))).Width(size).AlignItems(ui.Center).ZIndex(1).Children(func() {
			label := "取单上轨"
			if station == "clock" {
				label = "取回挂单"
			}
			ui.Row(c).Wrap().Gap(8).Justify(ui.Center).Margin(4, 0, 8, 0).Children(func() {
				a.taskButton(c, label, label, "", func() { a.hangTask(t.ID) }).Height(44).Padding(6, 8).FontSize(12)
				if station == "clock" {
					a.taskButton(c, "收入抽屉", "收入抽屉", "", func() { a.archiveTask(t.ID) }).Height(44).Padding(6, 8).FontSize(12)
				}
			})
			a.miniaturePaper(c, station, size, func() ui.Element { return a.taskSheet(c, t, false) })
		})
	}
	if station == "printer" {
		for _, s := range a.slips {
			if s.Station == "printer" {
				ui.Column(c.Key(fmt.Sprintf("red-pocket-%d", s.ID))).Width(size).AlignItems(ui.Center).ZIndex(1).Children(func() {
					a.taskButton(c, "取下红单", "取下红单", "", func() { a.collectSlip(s.ID) }).Height(44).Padding(6, 8).FontSize(12).Margin(4, 0, 8, 0)
					a.miniaturePaper(c, station, size, func() ui.Element { return a.redSlip(c, s, false, 0).Width(276) })
				})
			}
		}
	}
}

func (a *desktop) miniaturePaper(c *ui.Context, station string, size float32, draw func() ui.Element) {
	scale, overlap := float32(1.0/3), size*.33
	clock := station == "clock"
	if clock {
		scale, overlap = .2, size*.11
	}
	container := ui.Box(c).Width(276*scale).Margin(0, 0, -overlap, 0).ZIndex(1)
	container.Children(func() {
		paper := draw().Absolute().Left(0).Top(0).TransformOrigin(0, 0).Scale(scale, scale)
		if clock {
			paper.MaxHeight(420).Clip()
		}
		height := paper.LayoutBounds().H
		if height == 0 {
			height = 320
			c.After(0)
			if !clock {
				paper.Jump("issue", 88)
			}
		}
		if !clock {
			paper.ClipInsetPercent(paper.AnimateTo("issue", 0, ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .58, 1)}), 0, 0, 0, 0)
		}
		container.Height(height * scale)
	})
}
func (a *desktop) collectSlip(id int) {
	for i := range a.slips {
		if a.slips[i].ID == id && a.slips[i].Station == "printer" {
			a.slips[i].Station = ""
			a.selectedSlip = id
			a.taskFocus = fmt.Sprintf("slip:%d", id)
			a.persist()
			return
		}
	}
}
func (a *desktop) taskClock(c *ui.Context, size float32) {
	now := time.Now()
	c.After(time.Minute - time.Duration(now.Second())*time.Second - time.Duration(now.Nanosecond()))
	minute := now.Format("2006-01-02 15:04")
	if minute != a.clockMinute || a.clockSVG == nil {
		var svg strings.Builder
		svg.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 220 220">`)
		for i := 0; i < 60; i++ {
			angle := float64(i) * math.Pi / 30
			r2, width := 37.0, .6
			if i%5 == 0 {
				r2, width = 34, 1.4
			}
			fmt.Fprintf(&svg, `<line x1="%f" y1="%f" x2="%f" y2="%f" stroke="#c2ced9" stroke-width="%f"/>`, 110+math.Sin(angle)*38, 144-math.Cos(angle)*38*.86, 110+math.Sin(angle)*r2, 144-math.Cos(angle)*r2*.86, width)
		}
		fmt.Fprintf(&svg, `<line x1="110" y1="147" x2="110" y2="124" stroke="#f3f5f2" stroke-width="3.2" stroke-linecap="round" transform="rotate(%f 110 144)"/><line x1="110" y1="147" x2="110" y2="114" stroke="#f3f5f2" stroke-width="2" stroke-linecap="round" transform="rotate(%d 110 144)"/><circle cx="110" cy="144" r="2.9" fill="#cbd8de"/></svg>`, (float64(now.Hour()%12)+float64(now.Minute())/60)*30, now.Minute()*6)
		a.clockSVG = ui.MustParseSVG([]byte(svg.String()))
		a.clockMinute = minute
	}
	clock := ui.Box(c).Label("打卡钟").Size(size, size)
	if drag, ok := ui.Drop[taskDrag](clock); ok && drag.Scope == a.currentTaskScope() && !drag.Slip {
		a.stampTask(drag.ID)
	}
	clock.Children(func() {
		ui.Image(c, icons["task-recorder"]).Fill()
		ui.Image(c, a.clockSVG).Absolute().Left(0).Top(0).Size(size, size)
		for i := 0; i < 12; i++ {
			angle := float64(i) * math.Pi / 6
			n := i
			if n == 0 {
				n = 12
			}
			x, y := float32(110+math.Sin(angle)*47)*size/220, float32(144-math.Cos(angle)*47*.86)*size/220
			ui.Textf(c, "%d", n).Font("Arial").FontSize(11 * size / 220).FontWeight(700).TextColor(ui.Hex("#EDF1F3")).Absolute().Left(x - 5).Top(y - 4).Width(10).TextAlign(ui.Center)
		}
	})
}

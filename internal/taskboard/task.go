package taskboard

import (
	"slices"
	"strings"
)

type Task struct {
	ID                int
	Title, Due        string
	Done              bool
	Archived          bool
	Sessions          []Session
	Notes             []string
	Slips             []Slip
	Items             []Item
	Operator, Station string
	Created           int64
}

type Slip struct {
	ID      int
	Text    string
	Created int64
	Station string
}

type Item struct {
	Text string
	Done bool
}

type Session struct{ Start, End int64 }

func NextIDs(tasks []Task, slips []Slip, nextTask, nextSlip int) (int, int) {
	nextTask, nextSlip = max(1, nextTask), max(1, nextSlip)
	for _, task := range tasks {
		nextTask = max(nextTask, task.ID+1)
		for _, slip := range task.Slips {
			nextSlip = max(nextSlip, slip.ID+1)
		}
	}
	for _, slip := range slips {
		nextSlip = max(nextSlip, slip.ID+1)
	}
	return nextTask, nextSlip
}

func StationOccupied(tasks []Task, slips []Slip, station string) bool {
	for _, task := range tasks {
		if task.Station == station {
			return true
		}
	}
	return station == "printer" && slices.ContainsFunc(slips, func(slip Slip) bool { return slip.Station == station })
}

func ItemLines(text string) []string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func (task *Task) Edit(title, due, operator string, lines []string) {
	previous := slices.Clone(task.Items)
	var items []Item
	for _, line := range lines {
		item := Item{Text: line}
		for index, old := range previous {
			if old.Text == line {
				item.Done = old.Done
				previous = slices.Delete(previous, index, index+1)
				break
			}
		}
		items = append(items, item)
	}
	task.Title, task.Due, task.Operator, task.Items = title, due, operator, items
}

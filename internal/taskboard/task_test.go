package taskboard

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestEditMatchesEachDuplicateOnce(t *testing.T) {
	original := []Item{{Text: "mix", Done: true}, {Text: "record", Done: true}, {Text: "mix"}}
	task := Task{ID: 3, Archived: true, Items: original, Sessions: []Session{{Start: 24}}}
	task.Edit("song", "", "K", ItemLines(" record\n\nmix\nmix\r\nmix\n"))
	want := []Item{{Text: "record", Done: true}, {Text: "mix", Done: true}, {Text: "mix"}, {Text: "mix"}}
	if !slices.Equal(task.Items, want) || original[0].Text != "mix" || !task.Archived || task.Sessions[0].Start != 24 {
		t.Fatalf("edit changed item matching or existing state: %+v, original: %+v", task, original)
	}
	task.Edit("song", "", "K", nil)
	if task.Items != nil {
		t.Fatalf("empty items must remain nil for storage: %+v", task.Items)
	}
}

func TestSavedTaskCompatibility(t *testing.T) {
	const saved = `{"ID":7,"Title":"song","Due":"","Done":false,"Archived":true,"Sessions":[{"Start":15,"End":29}],"Notes":null,"Slips":[{"ID":19,"Text":"note","Created":9,"Station":""}],"Items":[{"Text":"mix","Done":true}],"Operator":"K","Station":"","Created":8}`
	var task Task
	if err := json.Unmarshal([]byte(saved), &task); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(task)
	if err != nil || string(data) != saved {
		t.Fatalf("changed stored representation: %s, %v", data, err)
	}
	tasks, slips := []Task{task}, []Slip{{ID: 11, Station: "printer"}}
	if nextTask, nextSlip := NextIDs(tasks, slips, 1, 1); nextTask != 8 || nextSlip != 20 {
		t.Fatalf("IDs after restoring attached slips: %d, %d", nextTask, nextSlip)
	}
	if nextTask, nextSlip := NextIDs(tasks, slips, 21, 22); nextTask != 21 || nextSlip != 22 {
		t.Fatalf("reused IDs after deletion: %d, %d", nextTask, nextSlip)
	}
	if !StationOccupied(tasks, slips, "printer") || StationOccupied(tasks, slips, "clock") {
		t.Fatal("restored slip must occupy only the printer")
	}
}

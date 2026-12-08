package desktop

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"
)

func TestMainFoldGroupOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/fold-groups.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name     string
		Messages []struct {
			Timestamp  int64
			Text, User string
			Profile    struct{ ID string }
			Sender     *struct{ ID string }
		}
		Expected []*struct {
			Key, Group      string
			Active          bool
			Members, Actors int
		}
	}
	if err = json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, scope := range []string{"public:oracle", "managed:oracle"} {
		for _, tc := range cases {
			t.Run(scope+"/"+tc.Name, func(t *testing.T) {
				a := newDesktop()
				defer a.shutdown()
				rows := make([]message, len(tc.Messages))
				for i, m := range tc.Messages {
					rows[i] = message{id: int(m.Timestamp), body: m.Text, author: member{id: m.Profile.ID, name: m.User}, system: m.User == "系统"}
					if scope == "managed:oracle" {
						rows[i].id += 17
						a.managedChat.messages = append(a.managedChat.messages, managedMessage{dmMessage: dmMessage{Seq: int64(rows[i].id), Timestamp: m.Timestamp}})
					}
					if m.Sender != nil {
						rows[i].sender = &serverUser{ID: m.Sender.ID}
					}
				}
				a.prepareFolds(scope, rows)
				for i, m := range rows {
					want, g := tc.Expected[i], a.folds.groups[m.id]
					if want == nil {
						if g != nil {
							t.Fatal("excluded row grouped", i)
						}
						continue
					}
					group := want.Group
					if scope == "managed:oracle" {
						id, err := strconv.ParseInt(group, 10, 64)
						if err != nil {
							t.Fatal(err)
						}
						group = strconv.FormatInt(id+17, 10)
					}
					if g == nil || g.key != "group:"+group || g.active != want.Active || len(g.ids) != want.Members || len(g.actors) != want.Actors {
						t.Fatalf("row %d group=%+v want=%+v", i, g, want)
					}
				}
			})
		}
	}
}

func TestManagedFoldTimestampRevision(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	rows := make([]message, 8)
	for i := range rows {
		rows[i] = message{id: i + 1, body: "同一段消息", author: member{id: fmt.Sprint(i % 4)}}
		a.managedChat.messages = append(a.managedChat.messages, managedMessage{dmMessage: dmMessage{Seq: int64(i + 1), Timestamp: int64(1000 + i*1000)}})
	}
	a.prepareFolds("managed:fixture", rows)
	if !a.folds.groups[1].active {
		t.Fatal("initial group")
	}
	a.managedChat.messages[7].Timestamp = 70000
	a.prepareFolds("managed:fixture", rows)
	if a.folds.groups[1].active {
		t.Fatal("timestamp correction retained stale window")
	}
	rows[0].system = true
	a.prepareFolds("managed:fixture", rows)
	if a.folds.groups[1] != nil {
		t.Fatal("classification correction retained stale row")
	}
}

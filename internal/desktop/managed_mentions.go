package desktop

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type managedMentionState struct {
	job      *roomsJob
	members  []managedMember
	loaded   bool
	problem  string
	loadedAt time.Time
}

func (a *desktop) clearManagedMentions() {
	if j := a.managedChat.mentions.job; j != nil {
		j.cancel()
	}
	a.managedChat.mentions = managedMentionState{}
}

func (a *desktop) loadManagedMentions() {
	d := &a.managedChat
	m := &d.mentions
	if !d.ready || d.auth == nil || d.auth != a.pass || m.job != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	j := &roomsJob{cancel: cancel, id: d.room.ID, result: make(chan roomsResult, 1)}
	m.job, m.problem = j, ""
	s, origin := d.auth, d.origin
	go func() {
		var out roomsResult
		cursor := ""
		seen := map[string]bool{}
		for page := 0; page < 100; page++ {
			r, err := roomsRequest(ctx, s, origin, "GET", managedPath(j.id, "/members?view=roster&cursor="+url.QueryEscape(cursor)), nil)
			if err != nil {
				out.err = err
				break
			}
			out.members = append(out.members, r.Members...)
			if r.Cursor == "" {
				break
			}
			if seen[r.Cursor] || page == 99 {
				out.err = errors.New("成员分页无法继续，请重试")
				break
			}
			seen[r.Cursor], cursor = true, r.Cursor
		}
		j.result <- out
	}()
}

func (a *desktop) pollManagedMentions(c *ui.Context) {
	m := &a.managedChat.mentions
	if m.job == nil {
		return
	}
	if m.job.id != a.managedChat.room.ID {
		a.clearManagedMentions()
		return
	}
	select {
	case result := <-m.job.result:
		m.job.cancel()
		m.job = nil
		if result.err != nil {
			if managedTerminal(result.err) {
				a.failManaged(result.err)
				return
			}
			m.problem = result.err.Error()
			return
		}
		m.members, m.loaded, m.loadedAt = result.members, true, time.Now()
		if !a.devFeatures {
			a.managedChat.members = result.members
		}
	default:
		c.After(50 * time.Millisecond)
	}
}

func (a *desktop) privateCompletionOptions(draft *dmDraft) []completionOption {
	p := draft.complete.state
	if p.kind != "mention" {
		return a.pickerOptions(p.kind, p.query, "")
	}
	d := &a.managedChat
	if a.panel != "room-chat" || d.auth == nil || d.auth != a.pass || !d.ready || d.mentions.job != nil || d.mentions.problem != "" || a.activePrivateDraft() != draft {
		return nil
	}
	var out []completionOption
	seen := map[string]bool{}
	online := map[string]bool{}
	for _, id := range d.online {
		online[id] = true
	}
	q := strings.ToLower(p.query)
	for _, m := range d.mentions.members {
		if m.Status != "active" || m.ID == d.auth.profile.ID || seen[m.ID] || !strings.HasPrefix(m.ID, "sekai:") || strings.ContainsAny(m.ID, "<>\r\n") {
			continue
		}
		seen[m.ID] = true
		if !strings.Contains(strings.ToLower(m.DisplayName), q) && !strings.Contains(strings.ToLower(m.ID), q) {
			continue
		}
		person := memberFor(serverUser{ID: m.ID, Name: m.DisplayName, Authenticated: true})
		status := "离线"
		if online[m.ID] {
			status = "在线"
		}
		out = append(out, completionOption{label: m.DisplayName, detail: status + " · " + m.ID, insertion: mentionToken(person) + " ", person: &person})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if online[out[i].person.id] != online[out[j].person.id] {
			return online[out[i].person.id]
		}
		if out[i].label != out[j].label {
			return out[i].label < out[j].label
		}
		return out[i].person.id < out[j].person.id
	})
	return out
}

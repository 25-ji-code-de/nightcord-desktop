package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) observePresence(silent bool) {
	scope := a.alertScopeFor("chat", a.roomName)
	if a.alerts.presenceScope != scope {
		silent = true
		a.alerts.presenceScope = scope
		a.alerts.transitions = map[string]presenceChange{}
		a.alerts.presence = nil
		a.alerts.recent = nil
	}
	if a.alerts.transitions == nil {
		a.alerts.transitions = map[string]presenceChange{}
	}
	next := map[string]member{}
	for i, m := range a.members {
		if i > 0 {
			next[m.id] = m
		}
	}
	if silent {
		a.alerts.presence = next
		a.alerts.transitions = map[string]presenceChange{}
		return
	}
	for id, m := range next {
		if _, ok := a.alerts.presence[id]; !ok {
			a.queuePresence(id, m.name, true)
		}
	}
	for id, m := range a.alerts.presence {
		if _, ok := next[id]; !ok {
			a.queuePresence(id, m.name, false)
		}
	}
	a.alerts.presence = next
}

func (a *desktop) queuePresence(id, name string, online bool) {
	if prior, ok := a.alerts.transitions[id]; ok && prior.Online != online {
		delete(a.alerts.transitions, id)
		return
	}
	delay := 15 * time.Second
	if online {
		delay = 2 * time.Second
	}
	a.alerts.transitions[id] = presenceChange{Name: name, Online: online, Due: time.Now().Add(delay)}
}

func (a *desktop) pollAlerts(c *ui.Context) {
	a.pollManagedPresence(c)
	for id, change := range a.alerts.transitions {
		if time.Now().Before(change.Due) {
			c.After(100 * time.Millisecond)
			continue
		}
		delete(a.alerts.transitions, id)
		kind := "offline"
		if change.Online {
			kind = "online"
		}
		if a.devFeatures && a.alerts.presenceScope == a.alertScopeFor("chat", a.roomName) {
			a.addActivity(change.Name+map[bool]string{true: " 进入了这个聊天室", false: " 离开了这个聊天室"}[change.Online], kind, "")
		}
		p := a.alertsFor(a.alerts.presenceScope)
		follow := p.Followed[id]
		enabled := p.Presence == "all" || p.Presence == "followed" && (change.Online && follow.Online || !change.Online && follow.Offline)
		if !a.devFeatures && (!enabled || p.PausedUntil > time.Now().UnixMilli()) {
			continue
		}
		a.alerts.recent = append([]string{fmt.Sprintf("%s · %s · %s", time.Now().Format("15:04"), change.Name, map[bool]string{true: "上线", false: "下线"}[change.Online])}, a.alerts.recent...)
		if len(a.alerts.recent) > 40 {
			a.alerts.recent = a.alerts.recent[:40]
		}
		if enabled {
			a.deliverAlert(a.alerts.presenceScope, "chat", 0, change.Name, "", []string{kind})
		}
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type alertFollow struct {
	Name            string
	Online, Offline bool
}

type alertPreferences struct {
	Sound, Effects, AwayOnly                                                            bool
	Volume                                                                              int
	PausedUntil                                                                         int64
	Message, MessageNotice, Presence                                                    string
	MentionSound, MentionNotice, ReplySound, ReplyNotice, EveryoneSound, EveryoneNotice bool
	OnlineSound, OnlineNotice, OfflineSound, OfflineNotice                              bool
	Followed                                                                            map[string]alertFollow
}

func defaultAlerts() alertPreferences {
	return alertPreferences{Sound: true, Effects: true, Volume: 50, Message: "away", MessageNotice: "away", Presence: "followed", MentionSound: true, MentionNotice: true, ReplySound: true, ReplyNotice: true, EveryoneNotice: true, OnlineSound: true, OnlineNotice: true, OfflineNotice: true, Followed: map[string]alertFollow{}}
}

func (p *alertPreferences) UnmarshalJSON(data []byte) error {
	type plain alertPreferences
	v := plain(defaultAlerts())
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = alertPreferences(v)
	p.Volume = max(0, min(100, p.Volume))
	for _, value := range []*string{&p.Message, &p.MessageNotice} {
		if *value != "off" && *value != "always" && *value != "away" {
			*value = "away"
		}
	}
	if p.Presence != "off" && p.Presence != "all" && p.Presence != "followed" {
		p.Presence = "followed"
	}
	if p.Followed == nil {
		p.Followed = map[string]alertFollow{}
	}
	return nil
}

type alertNotice struct {
	Name, Context                    string
	Profile                          serverUser
	At                               time.Time
	Count                            int
	tick                             time.Time
	focused, mounted                 bool
	returnTo                         ui.Handle
	Scope, Source, Title, Body, Kind string
	ID                               int
	Remaining                        time.Duration
	swipeID                          uint64
}

type presenceChange struct {
	Name   string
	Online bool
	Due    time.Time
}

type alertState struct {
	reply                *alertNotice
	composer, completion ui.Handle
	notice               *alertNotice
	lastTick, lastSound  time.Time
	lastPriority         int
	presenceScope        string
	presence             map[string]member
	transitions          map[string]presenceChange
	recent               []string
	soundCancel          context.CancelFunc
	soundGeneration      uint64
	soundError           string
	play                 func(context.Context, string, int) error
}

func (a *desktop) alertScopeFor(source, room string) string {
	id := "demo"
	if a.pass != nil && source != "chat" {
		id = a.pass.profile.ID
	} else if len(a.members) > 0 {
		id = a.members[0].id
	}
	return scopeKey(a.serverURL, source+":"+room, id)
}

func (a *desktop) currentAlertScope() string {
	if a.panel == "dm" {
		return a.alertScopeFor("dm", a.dm.selected)
	}
	if a.panel == "room-chat" || !a.devFeatures && a.managedChat.auth != nil {
		return a.alertScopeFor("room-chat", a.managedChat.room.ID)
	}
	if a.panel == "rooms" && a.rooms.current != nil {
		return a.alertScopeFor("room-chat", a.rooms.current.ID)
	}
	return a.alertScopeFor("chat", a.roomName)
}

func (a *desktop) alertsFor(scope string) *alertPreferences {
	if a.alertPreferences == nil {
		a.alertPreferences = map[string]*alertPreferences{}
	}
	if a.alertPreferences[scope] == nil {
		p := defaultAlerts()
		a.alertPreferences[scope] = &p
	}
	return a.alertPreferences[scope]
}

func (a *desktop) viewingMessages(source string) bool {
	if a.privatePicker.open || a.voiceOpen || a.imageOpen || a.windowAway || a.settingsOpen || a.profileOpen || a.loginOpen || a.drawerOpen || a.panel != source {
		return false
	}
	switch source {
	case "dm":
		return (!a.dm.listOnly || !a.dm.compact) && !a.dm.manageOpen && !a.dm.settingsMenuOpen && !a.dm.jump.active && a.dm.list.AtEnd()
	case "room-chat":
		return !a.managedChat.jump.active && readingNearBottom(&a.managedChat.list, &a.managedChat.reading.chatReadingState)
	default:
		return readingNearBottom(&a.list, &a.reading)
	}
}

var alertLiterals = regexp.MustCompile("(?s)```.*?(?:```|$)|`[^`\\n]*`|(?m)^\\s*>[^\\n]*")

func (a *desktop) messageAlertReasons(m message) []string {
	frame := a.frameMessages()
	if frame != nil {
		if entry, ok := frame.reasons[m.id]; ok && sameAlertMessage(entry.message, m) {
			return entry.reasons
		}
	}
	reasons := a.computeMessageAlertReasons(m)
	if frame != nil {
		if frame.reasons == nil {
			frame.reasons = make(map[int]frameReason)
		}
		frame.reasons[m.id] = frameReason{message: m, reasons: reasons}
	}
	return reasons
}

func (a *desktop) computeMessageAlertReasons(m message) []string {
	if !a.devFeatures {
		scope := "public:" + a.activeScope
		if a.managedChat.auth != nil {
			scope = "managed:" + a.managedChat.room.ID
		}
		if !a.foldsPreparedForView {
			a.prepareFolds(scope, a.toolMessages())
		}
		if g := a.folds.groups[m.id]; g != nil && g.active {
			return nil
		}
	}
	self := ""
	if !a.devFeatures && a.managedChat.auth != nil {
		self = a.managedChat.auth.profile.ID
	} else if len(a.members) > 0 {
		self = a.members[0].id
	}
	if m.system || self == "" || m.author.id == self || m.sender != nil || strings.HasPrefix(m.author.id, "ai:") {
		return nil
	}
	body := alertLiterals.ReplaceAllString(m.body, "")
	ids, all := a.messageMentions(body)
	if !a.devFeatures && a.managedChat.auth != nil {
		local := &desktop{members: []member{a.accountMember()}}
		ids, all = local.messageMentions(body)
	}
	// Stored bindings preserve identity across display-name changes. Literal
	// examples are excluded before considering legacy name matches.
	ids = append(ids, m.mentions...)
	all = all || m.everyone
	reasons := []string{}
	for _, id := range ids {
		if id == self {
			reasons = append(reasons, "mention")
			break
		}
	}
	for _, p := range sekaiParts(body) {
		if p.kind != "reply" {
			continue
		}
		id, err := strconv.Atoi(p.text)
		if err != nil {
			continue
		}
		if a.replyAuthor(id) == self {
			reasons = append(reasons, "reply")
		}
		if len(reasons) > 0 && reasons[len(reasons)-1] == "reply" {
			break
		}
	}
	if all {
		reasons = append(reasons, "everyone")
	}
	return append(reasons, "message")
}

func (p *alertPreferences) notice(kind string) bool {
	switch kind {
	case "mention":
		return p.MentionNotice
	case "reply":
		return p.ReplyNotice
	case "everyone":
		return p.EveryoneNotice
	case "online":
		return p.OnlineNotice
	case "offline":
		return p.OfflineNotice
	}
	return false
}

func (p *alertPreferences) sound(kind string) bool {
	switch kind {
	case "mention":
		return p.MentionSound
	case "reply":
		return p.ReplySound
	case "everyone":
		return p.EveryoneSound
	case "online":
		return p.OnlineSound
	case "offline":
		return p.OfflineSound
	}
	return false
}

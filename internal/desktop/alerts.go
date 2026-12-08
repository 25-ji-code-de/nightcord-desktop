package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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
func (a *desktop) deliverAlert(scope, source string, id int, name, body string, reasons []string, details ...noticeDetails) {
	// A background public connection must not create feedback in a private room.
	if len(reasons) == 0 {
		return
	}
	a.queueRoomSystemNotice(source, reasons)
	if scope != a.currentAlertScope() {
		return
	}
	p := a.alertsFor(scope)
	now := time.Now()
	if p.PausedUntil > now.UnixMilli() {
		return
	}
	viewing := a.viewingMessages(source)
	specific := reasons
	if reasons[len(reasons)-1] == "message" && len(reasons) > 1 {
		specific = reasons[:len(reasons)-1]
	}
	notice, sound := "", ""
	for _, kind := range specific {
		if kind == "message" {
			readingChat := source == "chat" && a.readingVisible() || source == "room-chat" && a.panel == "room-chat" && !a.windowAway && a.windowDialog() == ""
			if p.MessageNotice == "always" || p.MessageNotice == "away" && !viewing && !readingChat {
				notice = kind
			}
			if p.Message == "always" || p.Message == "away" && !viewing {
				sound = kind
			}
		} else {
			if notice == "" && p.notice(kind) {
				notice = kind
			}
			if sound == "" && p.sound(kind) {
				sound = kind
			}
		}
	}
	priorityOf := func(kind string) int {
		if kind == "reply" || kind == "mention" {
			return 2
		}
		if kind == "message" || kind == "everyone" {
			return 1
		}
		return 0
	}
	if !a.devFeatures {
		a.showMainNotice(scope, source, id, name, body, notice, now, details...)
	} else {
		if notice != "" && (a.alerts.notice == nil || a.alerts.notice.Scope != scope || priorityOf(notice) >= priorityOf(a.alerts.notice.Kind)) {
			verbs := map[string]string{"message": "发来新消息", "mention": "提到了你", "reply": "回复了你", "everyone": "提及了所有人", "online": "进入了聊天室", "offline": "离开了聊天室"}
			ttl := 8 * time.Second
			if notice == "mention" || notice == "everyone" {
				ttl = 0
			}
			a.alerts.notice = &alertNotice{Scope: scope, Source: source, ID: id, Title: name + " " + verbs[notice], Body: readableMessage(body), Kind: notice, Remaining: ttl}
			a.alerts.lastTick = now
		}
	}
	if sound == "" || !p.Sound || p.Volume == 0 || p.AwayOnly && viewing {
		return
	}
	priority := 1
	delay := 2 * time.Second
	if sound == "mention" || sound == "reply" {
		priority = 2
		delay = time.Second
	}
	if now.Sub(a.alerts.lastSound) < delay && priority <= a.alerts.lastPriority {
		return
	}
	a.alerts.lastSound, a.alerts.lastPriority = now, priority
	if sound == "everyone" {
		sound = "message"
	}
	a.playAlert(sound, p.Volume)
}
func (a *desktop) stopAlertSound() {
	if a.alerts.soundCancel != nil {
		a.alerts.soundCancel()
		a.alerts.soundCancel = nil
	}
	a.alerts.soundGeneration++
}
func (a *desktop) playAlert(kind string, volume int) {
	a.stopAlertSound()
	play := a.alerts.play
	if play == nil {
		if a.window == nil {
			return
		}
		play = playAlertSound
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.alerts.soundCancel = cancel
	gen := a.alerts.soundGeneration
	go func() {
		defer cancel()
		err := play(ctx, kind, volume)
		if ctx.Err() != nil {
			return
		}
		a.post(func() {
			if gen == a.alerts.soundGeneration {
				a.alerts.soundError = ""
				if err != nil {
					a.alerts.soundError = "提示音播放失败：" + err.Error()
				}
			}
		})
	}()
}
func (a *desktop) entryEffect(kind string) {
	p := a.alertsFor(a.alertScopeFor("chat", a.roomName))
	if p.Effects && p.PausedUntil <= time.Now().UnixMilli() && a.currentAlertScope() == a.alertScopeFor("chat", a.roomName) {
		a.playAlert(kind, p.Volume)
	}
}
func (a *desktop) resetAlertFeedback() {
	a.stopAlertSound()
	a.alerts.notice = nil
	a.alerts.reply = nil
	a.alerts.presenceScope = ""
	a.alerts.transitions = nil
	a.alerts.recent = nil
}

func (a *desktop) clearAlertScope(scope string) {
	if a.alerts.reply != nil && a.alerts.reply.Scope == scope {
		a.alerts.reply = nil
	}
	if a.alerts.notice != nil && a.alerts.notice.Scope == scope {
		a.alerts.notice = nil
	}
	if a.currentAlertScope() == scope {
		a.stopAlertSound()
	}
}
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
func (a *desktop) notificationOverlay(c *ui.Context) {
	if !a.devFeatures {
		a.mainNotificationOverlay(c)
		return
	}
	n := a.alerts.notice
	if n == nil {
		return
	}
	if n.Scope != a.currentAlertScope() {
		a.alerts.notice = nil
		return
	}
	if a.settingsOpen || a.profileOpen || a.loginOpen || a.drawerOpen {
		a.alerts.lastTick = time.Now()
		return
	}
	width, _ := c.Size()
	card := ui.Column(c.Key("alert-card")).Label("消息提醒卡片").Role(ui.RoleStatus).Absolute().Right(16).Bottom(150).Width(min(float32(390), width-32)).Padding(16).Gap(8).Radius(a.radius(12)).Background(a.colors.navigation).Border(1, alpha(a.theme.Accent, .5)).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Transition(profileMotion())
	card.Children(func() {
		ui.Text(c, n.Title).Bold().Wrap()
		if n.Body != "" {
			ui.Text(c, n.Body).FontSize(13).MaxLines(3)
		}
		ui.Row(c).Gap(8).Children(func() {
			if n.ID > 0 {
				ui.Button(c, "查看消息").OnClick(func() {
					if n.Source == "chat" {
						a.readMessages[n.ID] = true
						a.jumpTo(n.ID)
						a.persist()
					} else if n.Source == "room-chat" {
						a.panel = "room-chat"
						for i, m := range a.managedChat.messages {
							if int(m.Seq) == n.ID {
								a.managedChat.list.ScrollTo(i, ui.Center)
								break
							}
						}
					} else {
						a.panel = "dm"
						for i, m := range a.dm.messages {
							if int(m.Seq) == n.ID {
								a.dm.list.ScrollTo(i, ui.Center)
								break
							}
						}
					}
					a.alerts.notice = nil
				})
			}
			ui.Button(c, "关闭提醒").OnClick(func() { a.alerts.notice = nil })
		})
	})
	now := time.Now()
	if n.Remaining > 0 {
		if !card.Hovered() && !card.FocusWithin() {
			n.Remaining -= now.Sub(a.alerts.lastTick)
			if n.Remaining <= 0 {
				a.alerts.notice = nil
			}
		}
		c.After(100 * time.Millisecond)
	}
	a.alerts.lastTick = now
}

func (a *desktop) managedMessageAlert(m managedMessage) {
	a.managedMessageAlertWithHistory(m, a.managedChat.messages)
}

func (a *desktop) managedMessageAlertWithHistory(m managedMessage, history []managedMessage) {
	d := &a.managedChat
	if m.Repeated || d.auth == nil || m.Seq <= 0 || m.SenderID == "" || m.SenderID == d.auth.profile.ID {
		return
	}
	// The deployed view classifies only arrivals newer than its rendered tail.
	// Gap repair and older pages must never replay an attention backlog.
	if len(d.messages) > 0 && m.Seq <= d.messages[len(d.messages)-1].Seq {
		return
	}
	local := &desktop{members: []member{a.accountMember()}}
	local.managedChat.messages = history
	local.managedChat.auth = d.auth
	local.managedChat.room = d.room
	found := false
	for _, old := range history {
		if old.Seq == m.Seq {
			found = true
		}
	}
	if !found {
		local.managedChat.messages = append(slices.Clone(history), m)
	}
	for _, old := range history {
		local.messages = append(local.messages, message{id: int(old.Seq), author: member{id: old.SenderID}, body: old.Text})
	}
	body := m.Text
	if m.ReplyTo > 0 {
		body = fmt.Sprintf("[re:%d] %s", m.ReplyTo, body)
	}
	reasons := local.messageAlertReasons(message{id: int(m.Seq), author: member{id: m.SenderID}, body: body})
	a.noteManagedReadingArrival(m, reasons)
	a.deliverAlert(a.alertScopeFor("room-chat", d.room.ID), "room-chat", int(m.Seq), m.Sender.DisplayName, m.Text, reasons, noticeDetails{m.Sender.serverUser(), m.Timestamp})
}

func (a *desktop) managedBatchAlerts(messages []managedMessage) {
	messages = slices.Clone(messages)
	slices.SortFunc(messages, func(a, b managedMessage) int {
		if a.Seq < b.Seq {
			return -1
		}
		if a.Seq > b.Seq {
			return 1
		}
		return 0
	})
	seen := make(map[int64]bool, len(messages))
	history := append(slices.Clone(a.managedChat.messages), messages...)
	for _, m := range messages {
		if !seen[m.Seq] {
			a.managedMessageAlertWithHistory(m, history)
			seen[m.Seq] = true
		}
	}
}

func (a *desktop) directMessageAlerts(messages []dmMessage) {
	d := &a.dm
	cv := a.dmSelected()
	if d.auth == nil || cv == nil {
		return
	}
	last := int64(0)
	if len(d.messages) > 0 {
		last = d.messages[len(d.messages)-1].Seq
	}
	for _, m := range messages {
		if m.Seq <= last || m.SenderID == d.auth.profile.ID {
			continue
		}
		reasons := []string{"message"}
		for _, old := range d.messages {
			if m.ReplyTo == old.Seq && old.SenderID == d.auth.profile.ID {
				reasons = []string{"reply", "message"}
				break
			}
		}
		a.deliverAlert(a.alertScopeFor("dm", d.selected), "dm", int(m.Seq), cv.Peer.DisplayName, m.Text, reasons, noticeDetails{cv.Peer.serverUser(), m.Timestamp})
	}
}

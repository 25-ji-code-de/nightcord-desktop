package desktop

import (
	"context"
	"time"
)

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

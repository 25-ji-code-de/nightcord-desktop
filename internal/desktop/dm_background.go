package desktop

import (
	"github.com/egoist/mygo/ui"
	"time"
)

type dmToast struct {
	ID, Name  string
	Remaining time.Duration
}

func dmRetryDelay(attempt int) time.Duration {
	return min(30*time.Second, time.Second<<min(max(attempt, 0), 5))
}

// Account revisions order inbox preferences, while room versions order shared
// metadata. HTTP history has no account revision and must not undo a hide/read.
func (a *desktop) dmChanged(cv dmConversation, revision int64, silent bool) {
	d := &a.dm
	if d.auth == nil || cv.OwnerID != d.auth.profile.ID {
		return
	}
	previousIncoming := int64(0)
	index := -1
	for i, old := range d.conversations {
		if old.ID != cv.ID {
			continue
		}
		index, previousIncoming = i, old.Incoming
		if revision > 0 && revision < old.Revision {
			return
		}
		personal := cv
		if old.Version > cv.Version {
			cv = old
		}
		if revision == 0 {
			personal = old
			revision = old.Revision
		}
		cv.Hidden = personal.Hidden
		cv.ReadSeq = max(old.ReadSeq, personal.ReadSeq)
		cv.ReadIncoming = max(old.ReadIncoming, personal.ReadIncoming)
		cv.Unread = max(0, int(cv.Incoming-cv.ReadIncoming))
		break
	}
	cv.Revision = revision
	if cv.Hidden {
		cv.Unread = 0
	}
	if index < 0 {
		d.conversations = append(d.conversations, cv)
	} else {
		d.conversations[index] = cv
	}
	if cv.Hidden {
		if d.toast != nil && d.toast.ID == cv.ID {
			d.toast = nil
		}
		a.clearAlertScope(a.alertScopeFor("dm", cv.ID))
		if d.selected == cv.ID {
			if a.privatePicker.source == "dm" {
				a.closePrivatePicker()
			}
			if draft := d.drafts[cv.ID]; draft != nil {
				draft.ReplyLabel = ""
			}
			d.messages = nil
			d.historyLoaded = false
			d.syncInitialized = false
			d.syncedSeq = 0
		}
		return
	}
	if silent || cv.Incoming <= previousIncoming || a.panel == "dm" && d.selected == cv.ID && a.viewingMessages("dm") {
		return
	}
	a.queueDMSystemNotice(cv)
	p := a.alertsFor(a.alertScopeFor("dm", cv.ID))
	if p.PausedUntil > time.Now().UnixMilli() || p.MessageNotice == "off" {
		return
	}
	// Match the web's background notification: identify the sender without
	// fetching or exposing message bodies from other conversations.
	d.toast = &dmToast{ID: cv.ID, Name: cv.Peer.DisplayName, Remaining: 6500 * time.Millisecond}
	d.toastTick = time.Now()
}

func (a *desktop) dmNotification(c *ui.Context) {
	n := a.dm.toast
	if n == nil {
		return
	}
	if a.pass == nil || a.dm.auth != a.pass {
		a.dm.toast = nil
		return
	}
	now := time.Now()
	defer func() { a.dm.toastTick = now }()
	if a.settingsOpen || a.profileOpen || a.loginOpen || a.drawerOpen || a.voiceOpen || a.imageOpen {
		return
	}
	width, _ := c.Size()
	var card ui.Element
	if a.devFeatures {
		card = ui.Column(c.Key("dm-incoming")).Label("后台私信提醒").Role(ui.RoleStatus).Absolute().Right(16).Bottom(24).Width(min(float32(390), width-32)).Padding(16).Gap(10).Radius(a.radius(12)).Background(a.colors.navigation).Border(1, alpha(a.theme.Accent, .5)).Transition(profileMotion())
		card.Children(func() {
			ui.Text(c, n.Name+" 发来私信").Bold().Wrap()
			ui.Row(c).Gap(8).Children(func() {
				ui.Button(c, "查看私信").Disabled(a.dm.job != nil).OnClick(func() { a.openDM(); a.selectDM(n.ID); a.dm.toast = nil })
				ui.Button(c, "关闭私信提醒").OnClick(func() { a.dm.toast = nil })
			})
		})

	} else {
		ui.Row(c).Absolute().Top(16).Left(0).Right(0).ZIndex(10).Justify(ui.Center).Children(func() {
			card = ui.Row(c.Key("dm-incoming")).Label("后台私信提醒").Role(ui.RoleStatus).MaxWidth(width-32).Padding(6).Gap(8).AlignItems(ui.Center).Radius(a.radius(8)).Background(a.colors.sidebar).Border(1, alpha(a.theme.Text, .12)).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Transition(profileMotion())
			card.Children(func() {
				ui.ButtonBase(c).Label("查看私信").MinWidth(0).MinHeight(44).Padding(8, 12).OnClick(func() { a.openDM(); a.selectDM(n.ID); a.dm.toast = nil }).Children(func() { ui.Text(c, n.Name+" 发来私信 · 查看").FontSize(14).Wrap() })
				a.dmIcon(c, "关闭私信提醒", "close").Size(44, 44).OnClick(func() { a.dm.toast = nil })
			})
		})
	}
	if !card.Hovered() && !card.FocusWithin() {
		n.Remaining -= now.Sub(a.dm.toastTick)
	}
	if n.Remaining <= 0 {
		a.dm.toast = nil
	}
	c.After(100 * time.Millisecond)
}

func (a *desktop) dmUnread() int {
	count := 0
	for _, cv := range a.dm.conversations {
		if !cv.Hidden {
			count += cv.Unread
		}
	}
	return count
}

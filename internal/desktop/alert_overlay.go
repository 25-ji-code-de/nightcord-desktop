package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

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

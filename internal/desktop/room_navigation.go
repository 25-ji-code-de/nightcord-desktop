package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) publicRoomName() string {
	switch a.roomName {
	case "", "nightcord-default":
		return "作业"
	case "nightcord-test":
		return "测试"
	default:
		return a.roomName
	}
}

func (a *desktop) roomNavigation(c *ui.Context) {
	// The web collapses adjacent vertical margins before the modern heading.
	bottom := float32(0)
	if a.classicMembers {
		bottom = 8
	}
	b := ui.ButtonBase(c.Key("room-lobby")).Label("用户房").Tooltip("房间大厅").AlignSelf(ui.Start).Height(41).Padding(8).Margin(0, 0, bottom, 0).Radius(a.radius(6)).Border(2, a.theme.Text).Background(a.colors.canvas).OnClick(func() { a.drawerOpen = false; a.openRoomLobby() })
	b.Children(func() { ui.Text(c, "房间大厅").FontSize(15) })
}

func (a *desktop) messageTabs(c *ui.Context) {
	ui.Row(c.Key("message-tabs")).Padding(0, 12, 8, 12).Gap(4).Children(func() {
		for _, tab := range []struct{ label, panel string }{{"消息", "chat"}, {"动态", "activity"}} {
			b := ui.ButtonBase(c.Key(tab.panel)).Label("频道" + tab.label).Height(44).Grow(1).MinWidth(0).Radius(a.radius(4)).TextColor(a.theme.TextMuted).Transition(hoverMotion(150)).OnClick(func() {
				a.drawerOpen = false
				a.mentionPicker = false
				if tab.panel == "chat" {
					a.goChat(false)
					a.composer.Focus(c)
				} else {
					a.returnToOfficialRoom()
					a.panel = "activity"
				}
			})
			if a.panel == tab.panel || b.Hovered() {
				b.Background(a.colors.canvas).TextColor(a.theme.Text)
			}
			b.AccessSelected(a.panel == tab.panel).Children(func() { ui.Text(c, tab.label).FontSize(13) })
		}
	})
}

type roomActivityItem struct {
	text, kind, key string
	at              time.Time
}
type roomActivity struct {
	scope string
	items []roomActivityItem
}

func (a *desktop) syncActivity() {
	scope := a.alertScopeFor("chat", a.roomName)
	if scope != a.activity.scope {
		a.activity = roomActivity{scope: scope}
	}
}
func (a *desktop) addActivity(text, kind, key string) {
	a.syncActivity()
	if key != "" {
		for _, item := range a.activity.items {
			if item.key == key {
				return
			}
		}
	}
	a.activity.items = append([]roomActivityItem{{text: text, kind: kind, key: key, at: time.Now()}}, a.activity.items...)
	if len(a.activity.items) > 200 {
		a.activity.items = a.activity.items[:200]
	}
}
func (a *desktop) activityPanel(c *ui.Context) {
	a.panelFrame(c, "activity", "动态", "activity", func() {
		ui.Text(c, "系统提示与成员进出记录。仅保留本次应用会话中当前房间、当前身份的最近 200 条；切换房间、身份或重启后清空。静音和免打扰不影响记录。").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0)
		if len(a.activity.items) == 0 {
			ui.Text(c, "暂无动态。新的系统提示和成员进出会显示在这里。").FontSize(13).TextColor(a.theme.TextMuted)
		}
		for i, item := range a.activity.items {
			ui.Column(c.Key(i)).Padding(16, 0).Gap(8).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
				ui.Row(c).Gap(16).Wrap().TextColor(a.theme.TextMuted).Children(func() {
					label := map[string]string{"online": "上线", "offline": "下线"}[item.kind]
					if label == "" {
						label = "系统"
					}
					ui.Text(c, label).FontSize(12)
					ui.Text(c, roomTimeLabel(item.at, c.Now())).Tooltip(item.at.Format("2006-01-02 15:04:05 MST")).FontSize(12)
				})
				ui.Text(c, item.text).FontSize(14).LineHeight(1.7)
			})
		}
	})
}

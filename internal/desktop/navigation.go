package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

type navigationItem struct{ icon, label, panel string }

func (a *desktop) navigation(c *ui.Context) {
	ui.Column(c.Key("navigation")).Label("主导航").Width(navigationWidth).FillHeight().Shrink(0).
		Background(a.colors.navigation).Children(func() {
		_, height := c.Size()
		gap := float32(6)
		if height <= 600 {
			gap = 2
		}
		ui.Scroll(c.Key("navigation-scroll")).Fill().Padding(2, 6, 8, 6).Children(func() {
			ui.Column(c).Gap(gap).Children(func() {
				for _, item := range []navigationItem{
					{"house", "聊天", "chat"}, {"rooms", "房间大厅", "rooms"}, {"search", "搜索", "search"}, {"friends", "好友", "friends"}, {"plane", "私信", "dm"},
					{"at", "提及成员", "mentions"}, {"envelope", "收件箱", "inbox"},
					{"chevrons", "收起成员列表", "members"}, {"check", "任务", "tasks"}, {"help", "帮助", "help"}, {"gear", "设置", "settings"},
				} {
					a.renderNavigationItem(c, item)
				}
			})
		})
	})
}

func (a *desktop) renderNavigationItem(c *ui.Context, item navigationItem) {
	if a.devFeatures && item.panel == "rooms" && (a.mobile || a.showMembers && a.panel != "dm" && a.panel != "rooms" && a.panel != "room-chat") {
		return
	}
	label := item.label
	if a.devFeatures && item.panel == "rooms" {
		label = "用户房"
	}
	if item.panel == "members" && !a.showMembers {
		label = "展开成员列表"
	}
	disabled := item.panel == "dm" && !a.dmAvailable()
	if disabled {
		label = "私信（暂未开放）"
	}
	b := a.navigationButton(c, item.icon, label, disabled)
	if item.panel == "friends" {
		handle := ui.Local(b, "friends-navigation-focus", func() ui.Handle { return ui.Handle{} })
		b.Bind(handle)
		a.friends.nav = *handle
	}
	if item.panel == "dm" {
		handle := ui.Local(b, "dm-navigation-focus", func() ui.Handle { return ui.Handle{} })
		b.Bind(handle)
		a.dm.nav = *handle
	}
	if item.panel == "dm" && a.dmUnread() > 0 {
		b.Tooltip(fmt.Sprintf("私信 · %d 条未读", a.dmUnread()))
	}
	b.OnClick(func() {
		if disabled {
			return
		}
		a.navigate(c, item.panel)
	})
}

func (a *desktop) navigate(c *ui.Context, panel string) {
	if a.mobile && panel != "mentions" && panel != "members" {
		a.drawerOpen = false
	}
	switch panel {
	case "chat":
		a.goCurrentChat(true)
		a.composer.Focus(c)
	case "friends":
		a.openFriends()
	case "dm":
		a.openDM()
	case "rooms":
		a.openRoomLobby()
	case "members":
		if a.panel == "dm" {
			a.goCurrentChat(false)
		}
		a.mentionPicker = false
		if a.mobile {
			a.drawerOpen = false
		} else {
			a.showMembers = !a.showMembers
		}
	case "mentions":
		if !a.devFeatures && a.managedChat.auth != nil {
			action := func() { a.panel = "room-chat"; a.drawerOpen = false; a.insertManagedMention() }
			if !a.guardRoomNavigation(action) {
				action()
			}
			break
		}
		if a.panel == "dm" {
			a.goChat(false)
		}
		a.mentionPicker = !a.mentionPicker
		a.showMembers = true
		if a.mentionPicker {
			a.mentionQuery = ""
			a.completion = completionState{}
			a.mentionInput.Focus(c)
		}
	case "settings":
		a.openSettings()
	default:
		action := func() { a.panel = panel; a.mentionPicker = false }
		if !a.guardRoomNavigation(action) {
			action()
		}
	}
}

func (a *desktop) navigationButton(c *ui.Context, icon, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key(icon)).Label(label).Tooltip(label).Disabled(disabled).
		Size(44, 44).Shrink(0).Center().Radius(a.radius(2)).TextColor(a.colors.icon)
	active := map[string]string{"friends": "friends", "house": "chat", "plane": "dm", "rooms": "rooms", "search": "search", "envelope": "inbox", "check": "tasks", "help": "help"}[icon] == a.panel && !a.mentionPicker
	active = active || !a.devFeatures && icon == "house" && a.panel == "room-chat"
	active = active || icon == "at" && a.mentionPicker
	if a.settingsOpen {
		active = icon == "gear"
	}
	if active {
		b.Background(ui.RGBA(255, 255, 255, .07)).TextColor(a.theme.Text)
	}
	if b.Hovered() && !disabled {
		b.Background(ui.RGBA(255, 255, 255, .08)).TextColor(a.theme.Text)
	}
	b.Transition(hoverMotion(150))
	return b.Children(func() {
		if active {
			ui.Box(c.Key("marker")).Absolute().Left(-6).Top(12).Size(3, 20).Radius(a.radius(2)).Background(a.theme.Accent)
		}
		ui.Icon(c, icons[icon]).Size(28, 28)
		count, badge := a.unreadCount(), "未读角标"
		if icon == "plane" {
			count, badge = 0, "私信未读角标"
			if a.dmAvailable() {
				count = a.dmUnread()
			}
		}
		if (icon == "envelope" || icon == "plane") && count > 0 {
			b.Tooltip(fmt.Sprintf("%s · %d 条未读", label, count))
			ui.Box(c).Absolute().Top(0).Right(-2).MinWidth(22).Height(16).Padding(0, 3).Radius(a.radius(8)).Background(a.theme.Accent).Center().Label(badge).Children(func() {
				ui.Text(c, navigationUnreadLabel(count)).FontSize(11).FontWeight(600).TextColor(a.theme.AccentText)
			})
		}
	})
}

func navigationUnreadLabel(count int) string {
	if count > 99 {
		return "99+"
	}
	return fmt.Sprint(count)
}

package desktop

import (
	"maps"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) systemNoticeButton(c *ui.Context, label string) ui.Element {
	b := ui.Button(c, label).MinHeight(44).Padding(9, 16).FontSize(15).LineHeight(1.6).Radius(a.radius(8)).Border(1, alpha(a.theme.Text, .25)).Background(alpha(a.theme.Text, .04)).TextColor(a.theme.Text).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Transition(hoverMotion(120))
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .08))
	}
	return b
}
func (a *desktop) systemNotificationSettings(c *ui.Context) {
	s := &a.systemNotices
	section := func(key, title string, first, last bool, body func()) {
		padding := float32(20)
		if first {
			padding = 0
		}
		e := ui.Column(c.Key(key)).FillWidth().Padding(padding, 0, 20, 0)
		if !last {
			e.BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1))
		}
		e.Children(func() { ui.Text(c, title).FontSize(16).LineHeight(1.6).FontWeight(700).Margin(0, 0, 8, 0); body() })
	}
	description := func(text string) {
		ui.Text(c, text).FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(0, 0, 12, 0).Wrap()
	}
	section("application", "Nightcord 桌面应用", true, false, func() {
		description("当前正以原生桌面应用运行，可直接从桌面打开。")
		a.backgroundSettings(c)
	})
	section("notifications", "后台桌面通知", false, false, func() {
		description("启用后可收到私信通知；聊天室的新消息、回复和提及可在“消息提醒”中分别开启。通知不会显示发送者姓名或消息内容。关闭或暂停此处的通知，对当前账号在这台设备上的全部桌面通知生效。")
		description("应用运行并保持连接时可接收通知；退出应用或断网后无法接收。系统的勿扰设置也会影响通知显示。")
		enabled := s.preferences.Enabled && s.preferences.Owner == a.systemNoticeOwner()
		status := "点击启用后将发送一条测试通知；系统可能请求通知权限。"
		if s.backend == nil {
			status = "当前环境不支持原生系统通知。"
		} else if a.systemNoticeOwner() == "" {
			status = "请使用 SEKAI Pass 登录，以启用桌面通知。"
		} else if enabled {
			status = "已启用私信桌面通知。聊天室通知可在“消息提醒”中分别开启。"
			if s.preferences.PausedUntil > time.Now().UnixMilli() {
				status = "桌面通知已暂停，暂停结束后将自动恢复。"
			}
		}
		description(status)
		ui.Row(c).Wrap().Gap(10).Children(func() {
			label := "启用桌面通知"
			if enabled {
				label = "禁用桌面通知"
			}
			a.systemNoticeButton(c, label).Disabled(s.enabling != nil || !enabled && (s.backend == nil || a.systemNoticeOwner() == "")).OnClick(func() {
				if enabled {
					a.disableSystemNotices()
				} else {
					a.enableSystemNotices(systemNotificationPreferences{})
				}
			})
			if enabled {
				pause := "暂停一小时"
				if s.preferences.PausedUntil > time.Now().UnixMilli() {
					pause = "恢复桌面通知"
				}
				a.systemNoticeButton(c, pause).Disabled(s.enabling != nil).OnClick(func() { a.pauseSystemNotices(time.Now()) })
			}
		})
	})
	section("storage", "离线模式与存储", false, true, func() {
		description("离线时仍可使用本地界面、历史记录与任务；实时聊天和私信需要连接互联网。私信和用户房正文不会存入本地历史，用户房仅保存阅读位置与已读序号。")
		description("本地设置随更改自动保存。保存失败会在界面显示提示。")
	})
	if s.status != "" {
		ui.Text(c, s.status).Label("桌面通知状态").Role(ui.RoleStatus).FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
	}
}
func (a *desktop) systemNoticeCurrentRoom() string {
	if a.panel == "dm" {
		return ""
	}
	if a.managedChat.auth != nil {
		if a.managedChat.auth == a.pass {
			return a.managedChat.room.ID
		}
		return ""
	}
	return a.roomName
}
func (a *desktop) systemRoomNoticeSwitch(c *ui.Context, kind, label string, compact bool) {
	s := &a.systemNotices
	room := a.systemNoticeCurrentRoom()
	p := s.preferences.Rooms[room]
	if s.preferences.Owner != a.systemNoticeOwner() {
		p = systemRoomNotices{}
	}
	value := map[string]bool{"message": p.Message, "reply": p.Reply, "mention": p.Mention, "everyone": p.Everyone}[kind]
	b := ui.ButtonBase(c.Key("system-"+kind)).Label(label+"：桌面通知").Role(ui.RoleSwitch).Checked(value).MinHeight(44).Padding(4, 0).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Disabled(s.enabling != nil || s.backend == nil || a.systemNoticeOwner() == "" || !notificationRoomID.MatchString(room)).OnClick(func() {
		preferences := s.preferences
		if preferences.Owner != a.systemNoticeOwner() {
			preferences = systemNotificationPreferences{}
		}
		preferences.Rooms = maps.Clone(preferences.Rooms)
		if preferences.Rooms == nil {
			preferences.Rooms = map[string]systemRoomNotices{}
		}
		p := preferences.Rooms[room]
		switch kind {
		case "message":
			p.Message = !value
		case "reply":
			p.Reply = !value
		case "mention":
			p.Mention = !value
		case "everyone":
			p.Everyone = !value
		}
		preferences.Rooms[room] = p
		if !preferences.Enabled {
			a.enableSystemNotices(preferences)
		} else {
			previous := s.preferences
			s.preferences = preferences
			a.persist()
			if a.storageError != "" {
				s.preferences = previous
				s.status = "通知设置无法保存，更改未生效。"
			} else {
				s.status = "已保存当前账号、设备和聊天室的桌面通知设置。"
			}
		}
	})
	if !compact {
		b.Margin(12, 0, 0, 0)
	}
	b.Children(func() {
		ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() { ui.Text(c, "桌面通知").FontSize(15).FontWeight(500); a.settingsSwitch(c, value) })
	})
}
func (a *desktop) systemRoomNoticeHint(c *ui.Context) {
	text := "桌面通知默认关闭，按账号、设备和聊天室保存。连续消息会合并，同一聊天室每分钟最多通知一次；首次开启也会启用私信通知。"
	if a.systemNoticeOwner() == "" {
		text = "登录 SEKAI Pass 后可开启桌面通知。"
	} else if a.systemNotices.backend == nil {
		text = "当前环境不支持原生系统通知。"
	} else if a.systemNotices.enabling != nil {
		text = "正在检查系统通知权限…"
	} else if a.systemNotices.preferences.PausedUntil > time.Now().UnixMilli() {
		text = "设备通知已暂停，可在“应用与推送通知”中恢复。"
	}
	a.alertHint(c, text)
	if a.systemNotices.status != "" {
		a.alertHint(c, a.systemNotices.status)
	}
}

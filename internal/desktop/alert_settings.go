package desktop

import (
	"fmt"
	"sort"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) saveAlertSettings() {
	a.stopAlertSound()
	if !a.devFeatures {
		a.alerts.notice = nil
		a.alerts.reply = nil
		a.alerts.transitions = map[string]presenceChange{}
		a.observePresence(true)
	}
	if a.alertsFor(a.currentAlertScope()).PausedUntil > time.Now().UnixMilli() {
		a.alerts.notice = nil
		a.alerts.reply = nil
	}
	a.persist()
	a.settingsStatus = "已保存，仅对当前身份和会话生效。"
}
func (a *desktop) alertToggle(c *ui.Context, label, description string, value *bool) {
	a.alertSwitch(c, label, label, description, value, false)
}
func (a *desktop) alertSettings(c *ui.Context, page string) {
	p := a.alertsFor(a.currentAlertScope())
	name := a.publicRoomName()
	if a.managedChat.auth != nil {
		name = a.managedChat.room.Name
	}
	ui.Text(c, "仅对当前身份在「"+name+"」中的提醒生效，自动保存。").Wrap().FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(6, 0, 16, 0)
	state := ""
	if p.PausedUntil > time.Now().UnixMilli() {
		state = "提醒已暂停，可在“声音与免打扰”中恢复。"
	} else if !p.Sound {
		state = "提醒声音已关闭，可在“声音与免打扰”中开启。"
	} else if p.Volume == 0 {
		state = "提醒音量为 0，可在“声音与免打扰”中调整。"
	}
	if page != "sound" && state != "" {
		ui.Text(c, state).Label("提醒设置状态").FillWidth().Wrap().FontSize(13).Padding(10, 12).Margin(0, 0, 16, 0).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .07))
	}
	switch page {
	case "sound":
		ui.Text(c, "统一调整消息提醒与成员动态的音量和暂停；各类提醒的声音开关与试听在对应分类中。").Wrap().FontSize(13).TextColor(a.theme.TextMuted).Margin(0, 0, 12, 0)
		a.alertToggle(c, "提醒声音", "消息与成员动态的声音总开关", &p.Sound)
		a.alertDivider(c)
		ui.Row(c).FillWidth().MinHeight(64).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "音量").Grow(1).MinWidth(0).FontSize(15)
			volume := float64(p.Volume)
			slider := ui.SliderBase(c.Key("alert-volume"), &volume, 0, 100).Label("提醒音量").Step(5).Grow(1.4).MinWidth(80).Height(44).Padding(0, 8).FocusRingColor(a.theme.Accent).OnChange(func() { p.Volume = int(volume); a.saveAlertSettings() })
			slider.Draw(func(painter *ui.Painter, r ui.Rect) {
				y := r.Y + (r.H-4)/2
				x := r.X + 8 + (r.W-16)*float32(p.Volume)/100
				painter.Fill(ui.Rect{X: r.X + 8, Y: y, W: r.W - 16, H: 4}, alpha(a.colors.icon, .3), 2)
				painter.Fill(ui.Rect{X: r.X + 8, Y: y, W: x - r.X - 8, H: 4}, a.theme.Accent, 2)
				painter.Fill(ui.Rect{X: x - 9, Y: y - 7, W: 18, H: 18}, a.theme.Accent, 9)
				painter.Fill(ui.Rect{X: x - 8, Y: y - 6, W: 16, H: 16}, a.settingsPanelColor(), 8)
				painter.Fill(ui.Rect{X: x - 6, Y: y - 4, W: 12, H: 12}, a.theme.Accent, 6)
			})
			ui.Textf(c, "%d%%", p.Volume).Label("提醒音量读数").Width(45.5).TextAlign(ui.End).FontSize(13).TextColor(a.theme.TextMuted)
		})
		a.alertDivider(c)
		a.alertPauseSelect(c, p)
		a.alertDivider(c)
		a.alertToggle(c, "阅读时静音", "正在查看最新消息时，不播放提醒音", &p.AwayOnly)
		a.alertDivider(c)
		a.alertToggle(c, "进入/退出音效", "进入聊天室，或加入/离开语音会话时播放声音", &p.Effects)
		a.alertHint(c, "暂停提醒时，收件箱仍会保留记录。")
	case "messages":
		a.alertHeading(c, "新消息", "普通聊天消息的提示方式", "message", 16)
		modes := [][2]string{{"off", "关闭"}, {"away", "未被查看时"}, {"always", "始终"}}
		a.alertChoices(c, "新消息悬浮提醒", "悬浮提醒", &p.MessageNotice, modes)
		a.alertChoices(c, "新消息提示声音", "提示声音", &p.Message, modes)
		a.systemRoomNoticeSwitch(c, "message", "新消息", false)
		a.systemRoomNoticeHint(c)
		a.alertHint(c, "“未被查看时”包括离开页面、浏览历史记录或打开其他面板。")
		ui.Text(c, "回复与提及").FontSize(16).FontWeight(600).LineHeight(1.5).Margin(28, 0, 0, 0)
		a.alertKind(c, "reply", "回复我", "显示在输入框上方", &p.ReplyNotice, &p.ReplySound, 15)
		a.alertKind(c, "mention", "@ 我", "保留该卡片，直到您查看或将其关闭", &p.MentionNotice, &p.MentionSound, 15)
		a.alertKind(c, "everyone", "全体提及", "有人提及聊天室中的所有人", &p.EveryoneNotice, &p.EveryoneSound, 15)
	case "presence":
		a.visibilitySettings(c)
		a.alertChoices(c, "成员动态提醒范围", "提醒范围", &p.Presence, [][2]string{{"off", "关闭"}, {"followed", "关注的人"}, {"all", "所有人"}})
		a.alertKind(c, "online", "成员上线", "在上线 2 秒后发出通知", &p.OnlineNotice, &p.OnlineSound, 16)
		a.alertKind(c, "offline", "成员下线", "在离开 15 秒后提醒，忽略短暂掉线", &p.OfflineNotice, &p.OfflineSound, 16)
		a.alertHint(c, "打开成员的个人资料卡，即可关注其在线或离线状态。")
		ui.Text(c, "已关注成员").FontSize(14).FontWeight(600).Margin(24, 0, 8, 0)
		ids := []string{}
		for id := range p.Followed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if len(ids) == 0 {
			ui.Text(c, "尚未关注任何成员。").FontSize(13).TextColor(a.theme.TextMuted)
		}
		for _, id := range ids {
			follow := p.Followed[id]
			ui.Row(c.Key(id)).FillWidth().Padding(8, 0).Gap(12).AlignItems(ui.Center).Children(func() {
				initial := "?"
				if runes := []rune(follow.Name); len(runes) > 0 {
					initial = string(runes[0])
				}
				ui.Box(c).Size(32, 32).Shrink(0).Radius(a.radius(8)).Background(alpha(a.theme.Accent, .16)).Center().Children(func() { ui.Text(c, initial).FontSize(14) })
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, follow.Name).FontSize(14).Wrap()
					detail := "上线提醒"
					if !follow.Online {
						detail = "下线提醒"
					} else if follow.Offline {
						detail += " · 下线提醒"
					}
					ui.Text(c, detail).FontSize(12).TextColor(a.theme.TextMuted)
				})
				a.alertAction(c, "取消关注 "+id).OnClick(func() { delete(p.Followed, id); a.saveAlertSettings() }).Children(func() { ui.Text(c, "取消关注").FontSize(13) })
			})
		}
		a.alertRecent(c)
	}
	if a.alerts.soundError != "" {
		ui.Text(c, a.alerts.soundError).Label("提示音状态").Wrap().FontSize(12)
	}
}

func (a *desktop) followMember(c *ui.Context, m member) {
	if len(a.members) == 0 || m.id == a.members[0].id {
		return
	}
	a.followMemberIn(c, m, a.alertScopeFor("chat", a.roomName))
}
func (a *desktop) followMemberIn(c *ui.Context, m member, scope string) {
	p := a.alertsFor(scope)
	follow, exists := p.Followed[m.id]
	for _, online := range []bool{true, false} {
		label := fmt.Sprintf("关注%s动态", map[bool]string{true: "上线", false: "下线"}[online])
		selected := exists && (online && follow.Online || !online && follow.Offline)
		ui.Button(c, label).Label(label + " " + m.id).Selected(selected).OnClick(func() {
			follow.Name = m.name
			if online {
				follow.Online = !selected
			} else {
				follow.Offline = !selected
			}
			if !follow.Online && !follow.Offline {
				delete(p.Followed, m.id)
			} else {
				p.Followed[m.id] = follow
			}
			a.persist()
		})
	}
}

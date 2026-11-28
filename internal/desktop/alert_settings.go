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
		a.alerts.transitions = map[string]presenceChange{}
		a.observePresence(true)
	}
	if a.alertsFor(a.currentAlertScope()).PausedUntil > time.Now().UnixMilli() {
		a.alerts.notice = nil
	}
	a.persist()
	a.settingsStatus = "已保存，仅对当前身份和会话生效。"
}
func (a *desktop) alertToggle(c *ui.Context, label, description string, value *bool) {
	ui.ButtonBase(c.Key(label)).Label(label).Role(ui.RoleSwitch).Checked(*value).FillWidth().Padding(10, 0).OnClick(func() { *value = !*value; a.saveAlertSettings() }).Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, label).FontSize(14)
				if description != "" {
					ui.Text(c, description).FontSize(12).Wrap().TextColor(a.theme.TextMuted)
				}
			})
			a.settingsSwitch(c, *value)
		})
	})
}
func (a *desktop) alertChoices(c *ui.Context, label string, value *string, options [][2]string) {
	ui.Text(c, label).Bold().FontSize(14).Margin(12, 0, 8, 0)
	ui.Row(c.Key(label)).Gap(8).Wrap().Children(func() {
		for _, o := range options {
			ui.Button(c, o[1]).Label(label + "：" + o[1]).Selected(*value == o[0]).OnClick(func() { *value = o[0]; a.saveAlertSettings() })
		}
	})
}
func (a *desktop) alertSettings(c *ui.Context, page string) {
	p := a.alertsFor(a.currentAlertScope())
	context := "公共房 · " + a.roomName
	if a.panel == "dm" {
		context = "当前私信会话"
	}
	if a.panel == "room-chat" {
		context = "用户房 · " + a.managedChat.room.Name
	}
	if a.panel == "rooms" && a.rooms.current != nil {
		context = "用户房 · " + a.rooms.current.Name
	}
	ui.Text(c, context+" · 偏好按身份和会话保存").Wrap().FontSize(12).TextColor(a.theme.TextMuted).Margin(0, 0, 12, 0)
	if p.PausedUntil > time.Now().UnixMilli() {
		ui.Text(c, "提醒已暂停，收件箱记录仍保留。").FontSize(13).Wrap()
	}
	switch page {
	case "sound":
		a.alertToggle(c, "提醒声音", "消息与成员动态的声音总开关", &p.Sound)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, "音量 · %d%%", p.Volume).Grow(1)
			ui.Button(c, "−").Label("降低提醒音量").Disabled(p.Volume == 0).OnClick(func() { p.Volume = max(0, p.Volume-5); a.saveAlertSettings() })
			ui.Button(c, "＋").Label("提高提醒音量").Disabled(p.Volume == 100).OnClick(func() { p.Volume = min(100, p.Volume+5); a.saveAlertSettings() })
		})
		ui.Text(c, "暂停提醒").Bold().Margin(20, 0, 8, 0)
		ui.Row(c).Gap(8).Wrap().Children(func() {
			for _, option := range []string{"正常提醒", "1 小时", "到明天", "直到手动恢复"} {
				ui.Button(c, option).OnClick(func() {
					now := time.Now()
					switch option {
					case "正常提醒":
						p.PausedUntil = 0
					case "1 小时":
						p.PausedUntil = now.Add(time.Hour).UnixMilli()
					case "到明天":
						p.PausedUntil = time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).UnixMilli()
					default:
						p.PausedUntil = 9007199254740991
					}
					a.saveAlertSettings()
				})
			}
		})
		a.alertToggle(c, "阅读时静音", "正在查看最新消息时，不播放提醒音", &p.AwayOnly)
		a.alertToggle(c, "进入/退出音效", "进入公共房、加入或离开语音会话时播放", &p.Effects)
	case "messages":
		modes := [][2]string{{"off", "关闭"}, {"away", "未被查看时"}, {"always", "始终"}}
		a.alertChoices(c, "新消息悬浮提醒", &p.MessageNotice, modes)
		a.alertChoices(c, "新消息提示声音", &p.Message, modes)
		ui.Button(c, "试听新消息音效").Margin(10, 0).OnClick(func() { a.playAlert("message", p.Volume) })
		for _, kind := range []struct {
			key, label    string
			notice, sound *bool
		}{{"reply", "回复我", &p.ReplyNotice, &p.ReplySound}, {"mention", "@ 我", &p.MentionNotice, &p.MentionSound}, {"everyone", "全体提及", &p.EveryoneNotice, &p.EveryoneSound}} {
			ui.Divider(c)
			ui.Text(c, kind.label).Bold().Margin(16, 0, 4, 0)
			a.alertToggle(c, kind.label+"：站内提醒", "", kind.notice)
			a.alertToggle(c, kind.label+"：声音", "", kind.sound)
			ui.Button(c, "试听"+kind.label+"音效").OnClick(func() {
				key := kind.key
				if key == "everyone" {
					key = "message"
				}
				a.playAlert(key, p.Volume)
			})
		}
	case "presence":
		if a.devFeatures {
			a.visibilitySettings(c)
		}
		a.alertChoices(c, "成员动态提醒范围", &p.Presence, [][2]string{{"off", "关闭"}, {"followed", "关注的人"}, {"all", "所有人"}})
		for _, kind := range []struct {
			key, label, detail string
			notice, sound      *bool
		}{{"online", "成员上线", "上线 2 秒后提醒", &p.OnlineNotice, &p.OnlineSound}, {"offline", "成员下线", "离开 15 秒后提醒，忽略短暂掉线", &p.OfflineNotice, &p.OfflineSound}} {
			ui.Text(c, kind.detail).FontSize(12).Margin(16, 0, 4, 0)
			a.alertToggle(c, kind.label+"：站内提醒", "", kind.notice)
			a.alertToggle(c, kind.label+"：声音", "", kind.sound)
			ui.Button(c, "试听"+kind.label+"音效").OnClick(func() { a.playAlert(kind.key, p.Volume) })
		}
		ui.Text(c, "关注的人").Bold().Margin(20, 0, 8, 0)
		ids := []string{}
		for id := range p.Followed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		if len(ids) == 0 {
			a.muted(c, "在成员资料卡关注上线／下线动态。")
		}
		for _, id := range ids {
			follow := p.Followed[id]
			ui.Button(c, "取消关注 "+follow.Name).Label("取消关注 " + id).OnClick(func() { delete(p.Followed, id); a.saveAlertSettings() })
		}
		ui.Text(c, "近期成员动态").Bold().Margin(20, 0, 8, 0)
		if a.currentAlertScope() == a.alerts.presenceScope {
			for _, text := range a.alerts.recent {
				ui.Text(c, text).FontSize(12).Wrap()
			}
		}
		if a.currentAlertScope() == a.alertScopeFor("room-chat", a.managedChat.room.ID) {
			for _, text := range a.managedChat.presenceRecent {
				ui.Text(c, text).FontSize(12).Wrap()
			}
		}
		if a.panel == "room-chat" || a.panel == "rooms" {
			a.muted(c, "用户房显示状态由房间连接决定；可在正式成员页关注成员。")
		}
		if a.panel == "dm" {
			a.muted(c, "私信没有成员上下线广播。")
		}
	}
	if a.alerts.soundError != "" {
		ui.Text(c, a.alerts.soundError).Label("提示音状态").Wrap().FontSize(12)
	}
	ui.Text(c, "提醒显示在应用内；关闭应用后不会发送通知。").FontSize(12).TextColor(a.theme.TextMuted).Margin(20, 0, 16, 0).Wrap()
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

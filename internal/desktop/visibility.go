package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
)

type visibilityState struct {
	value, pending, problem string
	sequence                uint64
}

func validVisibility(v string) bool { return v == "online" || v == "offline" || v == "hidden" }
func (a *desktop) resetVisibility() {
	a.visibility = visibilityState{sequence: a.visibility.sequence + 1}
}

func (n *chatClient) setVisibility(ctx context.Context, value string) (serverEvent, error) {
	if !validVisibility(value) {
		return serverEvent{}, errors.New("请选择有效的显示状态")
	}
	id := randomToken()
	reply := make(chan serverEvent, 1)
	n.mu.Lock()
	conn := n.conn
	if conn == nil || !n.ready {
		n.mu.Unlock()
		return serverEvent{}, errors.New("请等待聊天连接恢复")
	}
	n.requests[id] = reply
	n.mu.Unlock()
	defer func() { n.mu.Lock(); delete(n.requests, id); n.mu.Unlock() }()
	if err := n.write(conn, map[string]string{"type": "room:visibility", "requestId": id, "visibility": value}); err != nil {
		return serverEvent{}, err
	}
	select {
	case <-ctx.Done():
		return serverEvent{}, errors.New("保存超时，请重新连接核对显示状态")
	case <-n.done:
		return serverEvent{}, errors.New("聊天连接已断开")
	case e := <-reply:
		if e.Error != "" {
			return serverEvent{}, errors.New(e.Error)
		}
		if e.Type != "room:visibility" || !validVisibility(e.Visibility) {
			return serverEvent{}, errors.New("显示状态响应无效")
		}
		return e, nil
	}
}

func (a *desktop) changeVisibility(value string) {
	if !a.connected || a.client == nil || a.visibility.pending != "" || !validVisibility(value) || len(a.members) == 0 {
		return
	}
	a.visibility.sequence++
	seq, client, identity := a.visibility.sequence, a.client, a.members[0].id
	a.visibility.pending, a.visibility.problem = value, ""
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		e, err := client.setVisibility(ctx, value)
		a.post(func() {
			if a.client != client || seq != a.visibility.sequence || len(a.members) == 0 || a.members[0].id != identity {
				return
			}
			a.visibility.pending = ""
			if err != nil {
				a.visibility.problem = err.Error()
				return
			}
			if e.UserID != identity {
				a.visibility.problem = "显示状态身份不一致"
				return
			}
			a.visibility.value = e.Visibility
		})
	}()
}

func (a *desktop) visibleOnlineMembers() []member {
	var out []member
	for i, m := range a.members {
		if i == 0 && (a.visibility.value == "offline" || a.visibility.value == "hidden") {
			continue
		}
		out = append(out, m)
	}
	return out
}
func (a *desktop) offlineRoomMembers() []member {
	online := map[string]bool{}
	for _, m := range a.visibleOnlineMembers() {
		online[m.id] = true
	}
	var out []member
	for _, m := range a.knownMembers {
		if online[m.id] || len(a.members) > 0 && m.id == a.members[0].id && a.visibility.value == "hidden" {
			continue
		}
		out = append(out, m)
	}
	return out
}
func (a *desktop) memberOnline(id string) bool {
	for _, m := range a.visibleOnlineMembers() {
		if m.id == id {
			return true
		}
	}
	return false
}
func (a *desktop) visibilitySettings(c *ui.Context) {
	if a.panel == "dm" {
		return
	}
	state := &a.visibility
	managed := a.managedChat.auth != nil
	available := a.connected && validVisibility(state.value)
	if managed {
		state = &a.managedChat.visibility
		available = a.managedChat.ready && validVisibility(state.value)
	}
	ui.Text(c, "我的显示状态").FontSize(16).FontWeight(600).LineHeight(1.5)
	ui.Text(c, "控制其他成员在房间成员列表中所看到的状态。").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap().Margin(3, 0, 0, 0)
	value := state.value
	if state.pending != "" {
		value = state.pending
	}
	a.settingChoices(c, "房间显示状态", "在本房间的显示方式", &value, [][2]string{{"online", "正常显示"}, {"offline", "显示为离线"}, {"hidden", "从列表隐藏"}}, func(v string) bool {
		return !available || state.pending != "" || managed && !a.managedVisibilityAllowed(v)
	}, func(v string) {
		if managed {
			a.setManagedVisibility(v, false)
		} else {
			a.changeVisibility(v)
		}
	})
	if managed {
		a.alertHint(c, a.managedVisibilityPolicyDescription())
	}
	description := "用户在线时会出现在在线列表中；已登录的成员离开后，则会转入离线列表。"
	if state.value == "offline" {
		description = "保持在线，但在房间成员列表中显示为离线。"
	} else if state.value == "hidden" {
		description = "不会出现在本房间的在线或离线成员列表中。"
	}
	a.alertHint(c, description)
	note := "隐藏后仍可收发消息。消息中的身份仍可见，参加语音时仍会显示在语音列表。"
	if managed {
		note = "隐藏后仍可收发消息，消息中的身份仍可见。房主仍可在成员管理中管理你的成员资格。"
	}
	a.alertHint(c, note)
	status := state.problem
	if status == "" {
		if state.pending != "" {
			status = "正在保存…"
		} else if available {
			status = "已与服务器同步，仅对当前身份和这个房间生效。"
		} else if managed && a.managedChat.visibilityRequired {
			status = "房间显示规则已变更。请关闭设置，在聊天区确认新状态或暂时离开。"
		} else {
			status = "房间连接已断开或尚未同步显示状态，重新进入房间后即可设置。"
		}
	}
	ui.Text(c, status).Label("显示状态反馈").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap().Margin(12, 0, 24, 0)
}

func (a *desktop) managedVisibilityAllowed(value string) bool {
	if !validVisibility(value) {
		return false
	}
	policy := a.managedChat.room.VisibilityPolicy
	return value == "online" || policy != "online" && (value == "offline" || policy != "offline")
}
func (a *desktop) managedVisibilityPolicyDescription() string {
	switch a.managedChat.room.VisibilityPolicy {
	case "online":
		return "房间规则：不允许隐藏状态，仅可正常显示。"
	case "offline":
		return "房间规则：允许显示为离线，不允许从列表隐藏。"
	default:
		return "房间规则：允许完全隐藏。"
	}
}
func (a *desktop) setManagedVisibility(value string, confirm bool) {
	d := &a.managedChat
	if d.conn == nil || d.visibility.pending != "" || !validVisibility(d.visibility.value) || !a.managedVisibilityAllowed(value) || (!d.ready && !d.visibilityRequired) || d.visibilityRequired && !confirm {
		return
	}
	id := randomToken()
	body := map[string]any{"type": "room:visibility", "requestId": id, "visibility": value}
	if d.visibilityRequired {
		body["confirmPolicy"] = d.room.VisibilityPolicy
	}
	select {
	case d.conn.commands <- body:
		d.visibility.pending = value
		d.visibility.problem = ""
		d.visibilityRequest = id
		d.visibilitySentAt = time.Now()
	default:
		d.visibility.problem = "请求队列忙，请稍后重试"
	}
}
func (a *desktop) managedVisibilityConfirmation(c *ui.Context) {
	d := &a.managedChat
	ui.Scroll(c).Label("确认房间显示规则").Grow(1).MinHeight(0).Padding(24).Children(func() {
		ui.Column(c).MaxWidth(600).FillWidth().AlignSelf(ui.Center).Gap(16).Children(func() {
			ui.Text(c, "房间显示规则已变更").FontSize(18).FontWeight(600)
			rule := "本房间现在只允许正常显示。"
			if d.room.VisibilityPolicy != "online" {
				rule = "本房间现在允许正常显示或显示为离线，不允许从列表隐藏。"
			}
			ui.Text(c, rule+" 你的原状态尚未改变，消息收发已暂停。请选择允许的状态并确认后继续。").Wrap().LineHeight(1.7)
			ui.Text(c, "继续聊天时的显示状态").Label("显示状态字段说明").FontSize(14)
			selected := "请选择显示状态"
			options := []string{"请选择显示状态", "正常显示"}
			if a.managedVisibilityAllowed("offline") {
				options = append(options, "显示为离线")
			}
			if d.visibilityChoice == "online" {
				selected = "正常显示"
			} else if d.visibilityChoice == "offline" {
				selected = "显示为离线"
			}
			ui.Select(c, &selected, options).Label("继续聊天时的显示状态").FillWidth().MinHeight(44).Padding(8, 12).FontSize(16).Background(a.colors.composer).Border(1, a.colors.navigation).Disabled(d.visibility.pending != "" || !validVisibility(d.visibility.value)).OnChange(func() {
				d.visibilityChoice = map[string]string{"正常显示": "online", "显示为离线": "offline"}[selected]
			})
			ui.Row(c).FillWidth().Gap(12).Justify(ui.End).Wrap().Children(func() {
				a.roomButton(c, "确认新状态并继续", true).Disabled(d.visibilityChoice == "" || d.visibility.pending != "").OnClick(func() { a.setManagedVisibility(d.visibilityChoice, true) })
				a.roomButton(c, "暂时离开", false).OnClick(func() { a.openRoomLobby(); a.rooms.directoryMine = true })
			})
			ui.Text(c, "暂时离开会断开聊天，保留房间成员资格。").FontSize(13).TextColor(a.theme.TextMuted).Wrap()
			if d.visibility.problem != "" {
				ui.Text(c, d.visibility.problem).Wrap().FontSize(13)
			}
		})
	})
}

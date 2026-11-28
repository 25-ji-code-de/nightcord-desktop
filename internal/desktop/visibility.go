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
	if !a.devFeatures {
		return
	}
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
	if a.panel == "dm" || a.panel == "rooms" || a.panel == "room-chat" {
		return
	}
	ui.Text(c, "我的显示状态").Bold().Margin(0, 0, 8, 0)
	value := a.visibility.value
	if value == "" {
		value = "online"
	}
	if a.visibility.pending != "" {
		value = a.visibility.pending
	}
	ui.Row(c).Gap(8).Wrap().Children(func() {
		for _, item := range [][2]string{{"online", "正常显示"}, {"offline", "显示为离线"}, {"hidden", "从列表隐藏"}} {
			ui.Button(c, item[1]).Selected(value == item[0]).Disabled(!a.connected || a.visibility.pending != "").OnClick(func() { a.changeVisibility(item[0]) })
		}
	})
	a.muted(c, "仅影响本房间的成员列表。隐藏后仍可收发消息，消息身份和语音成员仍可见。访客显示离线时会从列表移除。")
	status := a.visibility.problem
	if a.visibility.pending != "" {
		status = "正在保存显示状态…"
	} else if !a.connected {
		status = "连接房间后可更改显示状态"
	}
	if status != "" {
		ui.Text(c, status).Label("显示状态反馈").Wrap().FontSize(12)
	}
	ui.Divider(c)
}

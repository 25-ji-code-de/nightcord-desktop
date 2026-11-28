package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Lookups use ordinary backwards pages so the main log remains contiguous.
// One request at a time, with an explicit continuation after eight pages.
type privateHistoryJump struct {
	target, from, highlight, before int64
	active                          bool
	reading                         bool
	pages                           int
	request, problem                string
	next, until                     time.Time
}

func (a *desktop) privateHistory(managed bool) (*privateHistoryJump, []dmMessage, *ui.ListState, bool) {
	if managed {
		d := &a.managedChat
		return &d.jump, a.managedMessages(), &d.list, d.more
	}
	d := &a.dm
	return &d.jump, d.messages, &d.list, d.more
}

func (a *desktop) cancelPrivateJump(managed bool) {
	j, _, _, _ := a.privateHistory(managed)
	j.active, j.request = false, ""
	if !managed && a.dm.job != nil && a.dm.job.kind == "locate" {
		a.dm.job.cancel()
		a.dm.job = nil
	}
}

func (a *desktop) locatePrivateMessage(seq int64, managed bool) {
	j, messages, list, _ := a.privateHistory(managed)
	a.cancelPrivateJump(managed)
	from := int64(0)
	if i, _ := list.Visible(); i >= 0 && i < len(messages) {
		from = messages[i].Seq
	}
	*j = privateHistoryJump{target: seq, from: from, active: seq > 0}
}

func (j *privateHistoryJump) pageDone(messages []dmMessage, problem string) {
	j.request = ""
	if !j.active {
		return
	}
	j.pages++
	if problem == "" && (len(messages) == 0 || messages[0].Seq >= j.before) {
		problem = "历史未向前推进，请稍后重试"
	}
	j.problem = problem
	if problem != "" {
		j.active = false
	}
	j.next = time.Now().Add(150 * time.Millisecond)
}

func (a *desktop) pollPrivateJumps(c *ui.Context) {
	for _, managed := range []bool{false, true} {
		j, messages, list, more := a.privateHistory(managed)
		source := "dm"
		if managed {
			source = "room-chat"
		}
		valid := a.panel == source && a.activePrivateDraft() != nil
		if !valid {
			a.cancelPrivateJump(managed)
			*j = privateHistoryJump{}
			continue
		}
		if !j.until.IsZero() && time.Now().Before(j.until) {
			c.After(50 * time.Millisecond)
		}
		if !j.active {
			continue
		}
		for i, m := range messages {
			if m.Seq == j.target {
				list.ScrollTo(i, ui.Center)
				j.highlight, j.until, j.active = m.Seq, time.Now().Add(2*time.Second), false
				c.After(50 * time.Millisecond)
				break
			}
		}
		if !j.active || j.request != "" {
			continue
		}
		if len(messages) == 0 || !more || j.target >= messages[0].Seq {
			j.active, j.problem = false, "原消息未找到，可能已不在保留的历史中"
			continue
		}
		if j.pages >= 8 {
			j.active, j.problem = false, "已查找 8 页历史，可继续向前查找"
			continue
		}
		c.After(50 * time.Millisecond)
		if time.Now().Before(j.next) {
			continue
		}
		j.before = messages[0].Seq
		if managed {
			d := &a.managedChat
			if !d.ready || d.historyRequest != "" || d.syncNeeded {
				continue
			}
			a.managedHistory(false)
			j.request = d.historyRequest
			if j.request == "" {
				j.active, j.problem = false, "请求队列忙，请稍后重试"
			}
		} else {
			d := &a.dm
			if !d.ready || d.job != nil {
				continue
			}
			a.dmDo("locate", d.selected, fmt.Sprintf("?before=%d", j.before), nil)
			j.request = "dm"
		}
	}
}

func (a *desktop) privateJumpBar(c *ui.Context, managed bool) {
	j, messages, list, _ := a.privateHistory(managed)
	if j.target == 0 || j.reading && j.problem == "" {
		return
	}
	ui.Row(c).Label("引用定位状态").FillWidth().Padding(4, 16).Gap(8).AlignItems(ui.Center).Children(func() {
		label := fmt.Sprintf("已定位消息 #%d", j.target)
		if j.active {
			label = fmt.Sprintf("正在查找消息 #%d · 已读 %d 页", j.target, j.pages)
		} else if j.problem != "" {
			label = j.problem
		}
		ui.Text(c, label).FontSize(12).Wrap().Grow(1).MinWidth(0)
		if j.problem != "" {
			label := "继续查找引用"
			if j.reading {
				label = "继续加载阅读位置"
			}
			ui.Button(c, label).Height(28).OnClick(func() {
				j.pages, j.problem, j.active = 0, "", true
				if managed && j.reading {
					r := &a.managedChat.reading
					r.pending, r.pendingAt = r.previous, time.Time{}
					r.resumePending = true
				}
			})
		}
		if j.from != 0 && !j.active {
			ui.Button(c, "返回原阅读位置").Height(28).OnClick(func() {
				for i, m := range messages {
					if m.Seq == j.from {
						list.ScrollTo(i, ui.Start)
						break
					}
				}
				*j = privateHistoryJump{}
			})
		}
		label = "关闭定位提示"
		if j.active {
			label = "取消查找引用"
		}
		ui.Button(c, label).Height(28).OnClick(func() { a.cancelPrivateJump(managed); *j = privateHistoryJump{} })
	})
}

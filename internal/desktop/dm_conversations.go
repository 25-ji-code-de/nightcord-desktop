package desktop

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) receivedDMRequest(cv dmConversation) bool {
	return a.dm.auth != nil && cv.Initiator != a.dm.auth.profile.ID && (cv.State == "pending" || cv.State == "rejected")
}

func (a *desktop) visibleDMConversations() []dmConversation {
	query := strings.ToLower(strings.TrimSpace(a.dm.query))
	var found []dmConversation
	for _, cv := range a.dm.conversations {
		if (a.dm.filter == "hidden") != cv.Hidden {
			continue
		}
		if a.dm.filter != "hidden" && (a.dm.filter == "requests") != a.receivedDMRequest(cv) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(cv.Peer.DisplayName), query) && !strings.Contains(strings.ToLower(cv.Peer.Username), query) && !strings.Contains(strings.ToLower(cv.Peer.ID), query) {
			continue
		}
		found = append(found, cv)
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].UpdatedAt == found[j].UpdatedAt {
			return found[i].ID < found[j].ID
		}
		return found[i].UpdatedAt > found[j].UpdatedAt
	})
	return found
}

func (a *desktop) dmConversationList(c *ui.Context, compact bool) {
	d := &a.dm
	column := ui.Column(c.Key("dm-conversations")).Label("私信会话栏").FillHeight().MinWidth(0).Background(a.colors.sidebar)
	if compact {
		column.Grow(1)
	} else {
		column.Width(280).Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(a.colors.navigation)
	}
	column.Children(func() {
		ui.Column(c).FillWidth().Padding(16, 12, 8, 12).Children(func() {
			ui.TextInput(c, &d.query).Label("查找会话").Placeholder("查找会话").FillWidth().MinWidth(0).Height(36).FontSize(13)
		})
		ui.Row(c).Padding(0, 12).Wrap().Gap(4).Children(func() {
			for _, tab := range []struct{ id, label string }{{"all", "最近会话"}, {"requests", "私信请求"}, {"hidden", "已拉黑的会话"}} {
				b := ui.Button(c, tab.label).Label("筛选" + tab.label).FontSize(12).AccessSelected(d.filter == tab.id || d.filter == "" && tab.id == "all").OnClick(func() {
					d.filter, d.selected = tab.id, ""
					d.messages = nil
				})
				if d.filter == tab.id || d.filter == "" && tab.id == "all" {
					b.Background(a.colors.canvas)
				}
			}
		})
		requests := 0
		for _, cv := range d.conversations {
			if !cv.Hidden && cv.State == "pending" && a.receivedDMRequest(cv) {
				requests++
			}
		}
		if requests > 0 && (d.filter == "" || d.filter == "all") {
			ui.Column(c).FillWidth().Padding(8, 12, 0, 12).Children(func() {
				ui.Button(c, fmt.Sprintf("新的私信请求 · %d", requests)).FillWidth().OnClick(func() { d.filter, d.selected = "requests", ""; d.messages = nil })
			})
		}
		ui.Scroll(c.Key("dm-conversation-scroll")).TrackScroll(&d.conversationScroll).Grow(1).MinHeight(0).Padding(8, 8, 16, 8).Children(func() {
			found := a.visibleDMConversations()
			if len(found) == 0 {
				label := "从成员资料卡开始一段对话。"
				if strings.TrimSpace(d.query) != "" {
					label = "没有找到会话"
				} else if d.filter == "requests" {
					label = "没有待处理的私信请求"
				} else if d.filter == "hidden" {
					label = "没有拉黑的会话"
				}
				ui.Text(c, label).FontSize(13).LineHeight(1.8).TextColor(a.theme.TextMuted).Margin(28, 12)
			}
			for _, cv := range found {
				b := ui.ButtonBase(c.Key(cv.ID)).Label("私信会话 "+cv.Peer.ID).FillWidth().MinHeight(64).Padding(10, 8).Radius(a.radius(6)).Disabled(d.job != nil).AccessSelected(d.selected == cv.ID).Transition(hoverMotion(100)).OnClick(func() { a.selectDM(cv.ID) })
				if d.selected == cv.ID {
					b.Background(a.colors.canvas)
				} else if b.Hovered() {
					b.Background(alpha(a.theme.Text, .06))
				}
				b.Children(func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						m := memberFor(serverUser{ID: cv.Peer.ID, Name: cv.Peer.DisplayName})
						ui.Box(c).Size(40, 40).Shrink(0).Children(func() { a.avatar(c, m, 40) })
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, m.name).FontSize(14).FontWeight(600).SingleLine().MaxWidthPercent(100)
							detail := "私信"
							switch {
							case cv.Hidden:
								detail = "已拉黑 · 消息仍会保存"
							case cv.State == "pending" && a.receivedDMRequest(cv):
								detail = "收到私信请求"
							case cv.State == "pending":
								detail = "等待对方接受"
							case cv.State == "rejected":
								detail = "请求已拒绝"
							case cv.RefuseIncoming:
								detail = "已拒收对方的新消息"
							case cv.Peer.Username != "":
								detail = "@" + cv.Peer.Username
							}
							ui.Text(c, detail).FontSize(12).TextColor(a.theme.TextMuted).SingleLine().MaxWidthPercent(100)
						})
						ui.Column(c).Shrink(0).Gap(4).AlignItems(ui.End).Children(func() {
							if cv.LastSeq > 0 {
								at, format := time.UnixMilli(cv.UpdatedAt).Local(), "1/2"
								if at.Format("2006-01-02") == c.Now().Local().Format("2006-01-02") {
									format = "15:04"
								}
								ui.Text(c, at.Format(format)).FontSize(11).TextColor(a.theme.TextMuted)
							}
							if cv.Unread > 0 && !cv.Hidden {
								ui.Text(c, navigationUnreadLabel(cv.Unread)).FontSize(11).TextColor(a.theme.Accent)
							}
						})
					})
				})
			}
		})
	})
}

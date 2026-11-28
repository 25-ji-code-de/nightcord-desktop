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
	fieldWidth := float32(212)
	if compact {
		w, _ := c.Size()
		if !a.mobile {
			w -= navigationWidth
		}
		fieldWidth = w - 2*a.mobileSize(12, 16) - 44
	}
	column := ui.Column(c.Key("dm-conversations")).Label("私信会话栏").FillHeight().MinWidth(0).Background(a.colors.sidebar)
	if compact {
		column.Grow(1)
	} else {
		column.Width(280).Shrink(0).BorderWidth(0, 1, 0, 0).BorderColor(a.colors.navigation)
	}
	column.Children(func() {
		if !a.devFeatures {
			a.mainDMListHeader(c, compact)
		}
		ui.Row(c).Width(fieldWidth+44).MinWidth(0).Margin(16, a.mobileSize(12, 16), 8, a.mobileSize(12, 16)).Padding(0, 10).Gap(8).MinHeight(a.mobileSize(36, 44)).Radius(a.radius(6)).Background(alpha(a.colors.navigation, .4)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["search"]).Size(16, 16).TextColor(a.theme.TextMuted)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.TextInput(c, &d.query).Label("查找会话").Placeholder("查找会话").Width(fieldWidth).MinWidth(0).Padding(8, 0).FontSize(a.mobileSize(13, 16)).Background(ui.Transparent).Border(0, ui.Transparent)
			})
		})
		if a.devFeatures {
			ui.Row(c).Padding(0, 12).Wrap().Gap(4).Children(func() {
				for _, tab := range []struct{ id, label string }{{"all", "最近会话"}, {"requests", "私信请求"}, {"hidden", "已隐藏的会话"}} {
					b := ui.Button(c, tab.label).Label("筛选" + tab.label).FontSize(12).AccessSelected(d.filter == tab.id || d.filter == "" && tab.id == "all").OnClick(func() {
						d.filter, d.selected = tab.id, ""
						d.messages = nil
					})
					if d.filter == tab.id || d.filter == "" && tab.id == "all" {
						b.Background(a.colors.canvas)
					}
				}
			})
		}
		requests := 0
		for _, cv := range d.conversations {
			if !cv.Hidden && cv.State == "pending" && a.receivedDMRequest(cv) {
				requests++
			}
		}
		if requests > 0 && (d.filter == "" || d.filter == "all") {
			ui.Column(c).FillWidth().Padding(8, 12, 0, 12).Children(func() {
				ui.ButtonBase(c).Label(fmt.Sprintf("新的私信请求 · %d", requests)).FillWidth().MinHeight(44).Padding(10).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.theme.Text, .04)).OnClick(func() { a.showDMList("requests") }).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons["envelope"]).Size(20, 20)
						ui.Text(c, "新的私信请求").FontSize(13).Grow(1)
						a.dmCount(c, requests)
					})
				})
			})
		}
		if !a.devFeatures {
			ui.Row(c).Height(36).Margin(8, 16, 4, 16).Gap(4).AlignItems(ui.Center).Children(func() {
				if d.filter != "" && d.filter != "all" {
					a.dmIcon(c, "返回会话", "format-chevron-left").OnClick(func() { a.showDMList("all") })
				}
				title := map[string]string{"requests": "私信请求", "hidden": "已隐藏的会话"}[d.filter]
				if title == "" {
					title = "最近会话"
				}
				heading := ui.Text(c, title).Label("私信筛选标题").TabStop(false).FontSize(13).FontWeight(500).TextColor(a.theme.TextMuted)
				if d.focusList {
					heading.Focus()
					d.focusList = false
				}
			})
		}
		ui.Scroll(c.Key("dm-conversation-scroll")).TrackScroll(&d.conversationScroll).Grow(1).MinHeight(0).Padding(0, a.mobileSize(8, 12), 16, a.mobileSize(8, 12)).Children(func() {
			found := a.visibleDMConversations()
			if len(found) == 0 {
				label := "从成员资料卡开始一段对话。"
				if strings.TrimSpace(d.query) != "" {
					label = "没有找到会话"
				} else if d.filter == "requests" {
					label = "没有待处理的私信请求"
				} else if d.filter == "hidden" {
					label = "没有隐藏的会话"
				}
				ui.Text(c, label).FontSize(13).LineHeight(1.8).TextColor(a.theme.TextMuted).Margin(28, 12)
			}
			for _, cv := range found {
				b := ui.ButtonBase(c.Key(cv.ID)).Label("私信会话 "+cv.Peer.ID).FillWidth().MinHeight(a.mobileSize(64, 72)).Padding(10, 8).Radius(a.radius(6)).Disabled(d.job != nil && (a.devFeatures || d.job.kind != "refresh" && d.job.kind != "history" && d.job.kind != "older" && d.job.kind != "locate")).AccessSelected(d.selected == cv.ID).Transition(hoverMotion(100)).OnClick(func() { a.selectDM(cv.ID) })
				if d.selected == cv.ID {
					b.Background(a.colors.canvas)
				} else if b.Hovered() {
					b.Background(alpha(a.theme.Text, .06))
				}
				b.Children(func() {
					ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
						m := memberFor(serverUser{ID: cv.Peer.ID, Name: cv.Peer.DisplayName})
						ui.Box(c).Size(36, 36).Shrink(0).Children(func() { a.avatar(c, m, 36) })
						ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
							ui.Text(c, m.name).FontSize(14).FontWeight(600).SingleLine().MaxWidthPercent(100)
							detail := "私信"
							switch {
							case cv.Hidden:
								detail = "已隐藏 · 消息仍会保存"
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
								a.dmCount(c, cv.Unread)
							}
						})
					})
				})
			}
		})
		if !a.devFeatures && !compact && a.pass != nil {
			ui.ButtonBase(c).Label("查看我的资料").Height(56).FillWidth().Padding(8, 16).Background(alpha(a.theme.Text, .04)).OnClick(func() {
				a.profile = memberFor(serverUser{ID: a.pass.profile.ID, Name: a.pass.profile.DisplayName, Authenticated: true})
				a.profileOpen = true
			}).Children(func() {
				ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
					a.avatar(c, memberFor(serverUser{ID: a.pass.profile.ID, Name: a.pass.profile.DisplayName}), 32)
					ui.Text(c, a.pass.profile.DisplayName).FontSize(13).FontWeight(600)
				})
			})
		}

	})
}

func (a *desktop) dmCount(c *ui.Context, n int) {
	ui.Text(c, navigationUnreadLabel(n)).FontSize(11).FontWeight(600).LineHeight(14.0/11).Padding(1, 4).MinWidth(16).Radius(99).Background(a.theme.Accent).TextColor(a.colors.sidebar).TextAlign(ui.Center)
}

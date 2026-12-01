package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) panelFrame(c *ui.Context, key, title, icon string, body func()) {
	ui.Column(c.Key(key)).Label(title + "面板").Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c).Label("工具标题栏").DragWindow().Height(48).Shrink(0).Padding(0, a.mobileSize(24, 12)).Gap(a.mobileSize(10, 8)).AlignItems(ui.Center).
			Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(a.toolHeaderDivider()).Children(func() {
			if a.mobile {
				a.iconButton(c, "drawer-toggle", "menu", "切换成员列表", 36, 20).Bind(&a.drawerToggle).Height(44).Margin(0, 0, 0, -4).OnClick(func() { a.drawerOpen = true })
			} else {
				ui.Icon(c, icons[icon]).Size(19, 19).TextColor(a.colors.icon)
			}
			ui.Text(c, title).FontSize(16).LineHeight(1.4).FontWeight(600)
			ui.Text(c, a.currentRoomLabel()).SingleLine().MinWidth(0).FontSize(12).TextColor(a.theme.TextMuted).Padding(0, 0, 0, 12).BorderWidth(0, 0, 0, 1).BorderColor(alpha(a.settingsLineColor(), .18))
			ui.Spacer(c)
			back := a.toolFocus(ui.Button(c, "返回聊天")).Height(a.mobileSize(36, 44)).Shrink(0).Padding(4, 0, 4, 12).FontSize(12).Border(0, ui.Transparent).Background(ui.Transparent).TextColor(a.theme.TextMuted).Transition(hoverMotion(120)).OnClick(func() { a.goCurrentChat(false); a.composer.Focus(c) })
			if back.Hovered() {
				back.TextColor(a.theme.Text)
			}
			if a.window != nil {
				a.windowButtons(c).Margin(0, 16-a.mobileSize(24, 12), 0, 8)
			}
		})
		scroll := ui.Scroll(c.Key(key + "-body")).Grow(1).MinHeight(0)
		if key == "search" || key == "inbox" {
			scroll.TrackScroll(&a.toolResults.scroll)
		} else if key == "help" {
			scroll.TrackScroll(&a.help.scroll)
		} else if strings.HasPrefix(key, "tasks:") {
			scroll.TrackScroll(&a.taskPanelScroll)
		}
		scroll.Children(func() {
			if a.storageError != "" {
				ui.Text(c, "本地存储不可用或数据无法读取，改动仅在当前窗口保留。").Label("工具存储提示").Role(ui.RoleStatus).FontSize(13).LineHeight(1.6).TextColor(a.theme.Text).Margin(16, a.mobileSize(28, 20), 0, a.mobileSize(28, 20)).Padding(10, 12).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .08)).Wrap()
			}
			content := ui.Column(c).FillWidth().MaxWidth(1040).Padding(a.mobileSize(24, 20), a.mobileSize(28, 20), a.mobileSize(40, 24), a.mobileSize(28, 20))
			if key == "help" {
				content.MaxWidth(900).AlignSelf(ui.Center).Padding(a.mobileSize(28, 24), a.mobileSize(36, 20), 40, a.mobileSize(36, 20))
			}
			content.Children(body)
		})
	})
}

func (a *desktop) muted(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(12).TextColor(a.theme.TextMuted).LineHeight(1.5)
}
func (a *desktop) empty(c *ui.Context, title, detail string) {
	ui.Column(c).Padding(40, 16).Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(17).Bold()
		a.muted(c, detail)
	})
}

func (a *desktop) searchPanel(c *ui.Context) {
	a.panelFrame(c, "search", "搜索", "search", func() {
		ui.Row(c).Gap(10).Children(func() {
			ui.Box(c).Grow(1).MinWidth(0).Children(func() {
				a.toolInput(c, "query", "搜索关键词", "搜索聊天记录", &a.searchQuery).Bind(&a.searchInput).AutoFocus().Height(40).Padding(8, 10, 8, 40)
				ui.Icon(c, icons["search"]).Absolute().Left(13).Top(12).Size(17, 17).TextColor(a.colors.icon)
			})
			filter := a.toolFocus(ui.ButtonBase(c)).Label("筛选").Size(56, 40).Shrink(0).Center().TextColor(a.theme.TextMuted).OnClick(func() { a.searchFilters = !a.searchFilters }).Radius(a.radius(3)).Transition(hoverMotion(120))
			if a.searchFilters {
				filter.Background(alpha(a.settingsLineColor(), .06)).TextColor(a.theme.Text)
			}
			filter.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "筛选").FontSize(13)
					icon := ui.Icon(c, icons["filter-chevron"]).Size(6, 6)
					if a.searchFilters {
						icon.Rotate(180)
					}
				})
			})
		})
		if a.searchFilters {
			a.searchFilterFields(c)
		}
		ui.Text(c, "当前房间 · 已加载的聊天记录").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(12, 0, 20, 0)
		results := a.searchResults()
		if err := a.searchError(); err != "" {
			ui.Text(c, err).Role(ui.RoleStatus).FontSize(12).TextColor(a.theme.TextMuted).Margin(0, 0, 12, 0)
			a.toolEmpty(c, "请调整日期范围。")
			return
		}
		ui.Textf(c, "%d 条结果 · 最新消息在前", len(results)).Label(fmt.Sprintf("%d 条结果", len(results))).Role(ui.RoleStatus).FontSize(12).TextColor(a.theme.TextMuted).Margin(0, 0, 12, 0)
		a.renderToolResults(c, results, false, "没有找到匹配消息，试试其他关键词或筛选条件。")
	})
}

func (a *desktop) resultCard(c *ui.Context, m message, inbox bool) {
	container := ui.Column(c.Key(m.id)).Margin(0, -12).Radius(a.radius(3))
	if inbox && !a.toolReadMessages()[m.id] {
		container.Background(alpha(a.theme.Accent, .065))
	}
	container.Children(func() {
		if inbox && !a.toolReadMessages()[m.id] {
			ui.Box(c).Absolute().Left(0).Top(14).Bottom(14).Width(2).Background(a.theme.Accent)
		}
		b := a.toolFocus(ui.ButtonBase(c)).Label(fmt.Sprintf("跳转 %d", m.id)).Padding(14, 12).FillWidth().OnClick(func() {
			if inbox {
				a.toolReadMessages()[m.id] = true
				a.persist()
			}
			a.jumpTo(m.id)
			a.toolJumpFocusID = m.id
		}).Transition(hoverMotion(120))
		if b.Hovered() {
			b.Background(alpha(a.settingsLineColor(), .035))
		}
		if a.toolResults.focusID == m.id || inbox && a.inboxFocusPending && a.inboxFocusID == m.id {
			b.Focus()
			a.toolResults.focusID = 0
			a.inboxFocusPending = false
		}
		a.trackToolResultFocus(b, m.id)
		b.Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
				a.messageAvatar(c, m, 34, 14)
				ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
					ui.Row(c).Label(fmt.Sprintf("结果消息头 %d", m.id)).Wrap().GapX(10).GapY(6).AlignItems(ui.Baseline).Children(func() {
						ui.Text(c, m.author.name).Label(fmt.Sprintf("结果作者 %d", m.id)).FontSize(14).LineHeight(1.4).FontWeight(600).MinWidth(0)
						ui.Text(c, messageTimeLabel(m, c.Now())).Label(fmt.Sprintf("结果时间 %d", m.id)).Tooltip(m.date + " " + m.when).FontSize(11).LineHeight(1.4).TextColor(a.theme.TextMuted).SingleLine().Shrink(0)
						if inbox && !a.toolReadMessages()[m.id] {
							ui.Text(c, "未读").FontSize(10).LineHeight(1.4).TextColor(a.theme.Accent).SingleLine().Shrink(0)
						}
						if inbox {
							var kinds []string
							for _, reason := range a.messageAlertReasons(m) {
								if label := map[string]string{"mention": "@ 我", "reply": "回复我", "everyone": "全体提及"}[reason]; label != "" {
									kinds = append(kinds, label)
								}
							}
							ui.Text(c, strings.Join(kinds, " · ")).FontSize(16).LineHeight(1.4).TextColor(a.theme.Text)
						}
					})

					ui.Column(c).Label(fmt.Sprintf("结果正文 %d", m.id)).Children(func() {
						ui.Text(c, toolMessagePreview(m.body)).FontSize(14).LineHeight(1.65).MaxLines(3)
					})
				})
			})
		})
		if inbox {
			label := "标为已读"
			if a.toolReadMessages()[m.id] {
				label = "标为未读"
			}
			// The web button is inline and its baseline adds 6.5 px to the row.
			read := a.toolButton(c, label).Label(fmt.Sprintf("已读 %d", m.id)).Height(28).FontSize(11).Margin(-1.5, 0, 8, 48).AlignSelf(ui.Start).OnClick(func() {
				a.toolReadMessages()[m.id] = !a.toolReadMessages()[m.id]
				a.persist()
				if a.unreadOnly {
					a.focusNextInbox(m.id)
				}
			})
			a.trackToolResultFocus(read, m.id)
		}
	})
}

func (a *desktop) inboxPanel(c *ui.Context) {
	a.panelFrame(c, "inbox", "收件箱", "envelope", func() {
		ui.Text(c, "回复与提及你的消息，都在这里。").FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0)
		ui.Column(c).FillWidth().MinWidth(0).Gap(12).Children(func() {
			ui.Row(c).FillWidth().Wrap().GapX(16).GapY(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.settingsLineColor(), .12)).Children(func() {
				ui.Row(c).Label("阅读状态").Role(ui.RoleGroup).Wrap().GapX(20).GapY(8).Children(func() {
					a.filterTab(c, "全部提醒", !a.unreadOnly, func() { a.unreadOnly = false }).Height(a.mobileSize(40, 44)).Bind(&a.inboxFilterHandle)
					a.filterTab(c, "只看未读", a.unreadOnly, func() { a.unreadOnly = true }).Height(a.mobileSize(40, 44)).Label("仅看未读")
				})
				a.toolButton(c, "全部标为已读").Height(a.mobileSize(32, 44)).Disabled(a.unreadCount() == 0).OnClick(func() {
					for _, m := range a.inboxMessages() {
						if a.isMention(m) {
							a.toolReadMessages()[m.id] = true
						}
					}
					a.persist()
					a.inboxFilterHandle.Focus(c)
				})
			})
			ui.Row(c).Label("提醒类型").Role(ui.RoleGroup).FillWidth().Wrap().Gap(8).Children(func() {
				for _, item := range []struct{ key, label string }{{"", "所有类型"}, {"mention", "@ 我"}, {"reply", "回复我"}, {"everyone", "全体提及"}} {
					selected := a.inboxKind == item.key
					button := a.toolButton(c, item.label).Checked(selected).FontSize(13).MinWidth(a.mobileSize(0, 44)).Height(a.mobileSize(32, 44)).Padding(6, 10).Background(alpha(a.settingsLineColor(), .04)).OnClick(func() { a.inboxKind = item.key })
					if selected {
						button.TextColor(a.theme.Text).Background(alpha(a.theme.Accent, .14))
					} else if button.Hovered() {
						button.Background(alpha(a.settingsLineColor(), .08))
					}
				}
			})
		})

		mentions := a.inboxMessages()
		ui.Textf(c, "%d 条未读 · %d 条提醒", a.unreadCount(), len(mentions)).Role(ui.RoleStatus).FontSize(12).TextColor(a.theme.TextMuted).Margin(20, 0, 12, 0)
		var results []message
		for _, m := range mentions {
			if a.inboxMatches(m) {
				results = append(results, m)
			}
		}
		empty := "没有符合条件的回复或提及。"
		if a.unreadOnly {
			empty = "没有未读提醒。"
		}
		a.renderToolResults(c, results, true, empty)
	})
}

func (a *desktop) inboxMatches(m message) bool {
	if !a.isMention(m) || a.unreadOnly && a.toolReadMessages()[m.id] {
		return false
	}
	if a.inboxKind == "" {
		return true
	}
	for _, reason := range a.messageAlertReasons(m) {
		if reason == a.inboxKind {
			return true
		}
	}
	return false
}
func (a *desktop) focusNextInbox(id int) {
	a.inboxFocusPending = true
	a.inboxFocusID = 0
	// Prefer the following visible row; fall back to the previous row at the end.
	found := false
	messages := a.inboxMessages()
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.id == id {
			found = true
			continue
		}
		if !a.inboxMatches(m) {
			continue
		}
		a.inboxFocusID = m.id
		if found {
			break
		}
	}
}

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"unicode/utf16"
)

func (a *desktop) dmCompact(c *ui.Context) bool {
	w, _ := c.Size()
	return w <= 768 || w <= 1024 && c.Preferences().Pointer == ui.PointerCoarse
}
func (a *desktop) dmIcon(c *ui.Context, label, icon string) ui.Element {
	return a.iconButton(c, label, icon, label, a.mobileSize(36, 44), 20).Radius(a.radius(6))
}
func (a *desktop) showDMList(filter string) {
	a.flushDMReads()
	d := &a.dm
	if d.filter != filter {
		d.selected = ""
		d.messages = nil
		d.historyLoaded = false
	}
	d.filter = filter
	d.query = ""
	d.listOnly = true
	d.manageOpen = false
	d.settingsMenuOpen = false
	a.closePrivatePicker()
	d.focusDraft = false
	d.focusList = true
}
func (a *desktop) dmMenu(c *ui.Context, trigger ui.Element, open *bool, body func()) {
	ui.PopoverBase(c, trigger, open, func(panel ui.Element) {
		panel.AttachTo(trigger, ui.AnchorBottomRight, ui.AnchorTopRight).Top(8).Width(240).Padding(6).Radius(a.radius(8)).Border(1, alpha(a.theme.Text, .12)).Background(a.colors.sidebar).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Children(body)
	})
}
func (a *desktop) dmMenuAction(c *ui.Context, label, description string, action func()) {
	b := ui.ButtonBase(c.Key(label)).Label(label).MinHeight(a.mobileSize(40, 44)).FillWidth().Padding(10, 12).Radius(a.radius(4)).TextAlign(ui.Start).OnClick(action).Transition(hoverMotion(150))
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .08))
	}
	b.Children(func() {
		ui.Column(c).Gap(4).Children(func() {
			ui.Text(c, label).FontSize(13).FontWeight(500)
			if description != "" {
				ui.Text(c, description).FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).Wrap()
			}
		})
	})
}
func (a *desktop) mainDMListHeader(c *ui.Context, compact bool) {
	d := &a.dm
	ui.Row(c).Label("私信列表标题栏").Height(chatHeaderHeight(c)).FillWidth().Padding(0, a.mobileSize(16, 12)).Gap(12).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).DragWindow().Children(func() {
		if compact {
			a.dmIcon(c, "打开导航", "menu").OnClick(func() { a.drawerOpen = true })
		}
		title := ui.Text(c, "私信").Label("私信列表标题").TabStop(false).FontSize(16).FontWeight(600).Grow(1)
		if d.focusList && (d.filter == "" || d.filter == "all") {
			title.Focus()
			d.focusList = false
		}
		trigger := a.dmIcon(c, "私信管理", "more").OnClick(func() { d.manageOpen = !d.manageOpen })
		a.dmMenu(c, trigger, &d.manageOpen, func() {
			a.dmMenuAction(c, "私信请求", "", func() { a.showDMList("requests") })
			a.dmMenuAction(c, "已隐藏的会话", "", func() { a.showDMList("hidden") })
			a.dmMenuAction(c, "返回聊天室", "", func() { d.manageOpen = false; a.goCurrentChat(false) })
		})
		if compact {
			a.windowButtons(c)
		}
	})
}
func (a *desktop) mainDMPanel(c *ui.Context) {
	d := &a.dm
	compact := a.dmCompact(c)
	d.compact = compact
	ui.Column(c.Key("dm-panel")).Label("私信面板").Grow(1).MinWidth(0).FillHeight().Children(func() {
		status := d.status
		if a.dmMode() == "off" {
			status = "私信暂未开放。"
		} else if a.pass == nil {
			status = "请使用 SEKAI Pass 登录后查看私信。"
		}
		if status != "" {
			ui.Text(c, status).Label("私信连接状态").Role(ui.RoleStatus).FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Padding(10, 24).Wrap().FillWidth().Shrink(0)
		}
		if d.problem != "" {
			ui.Column(c.Key("dm-error")).Label("私信错误").Role(ui.RoleAlert).FillWidth().Shrink(0).Padding(10, 24).Background(alpha(ui.Hex("#E57373"), .1)).BorderWidth(0, 0, 0, 2).BorderColor(ui.Hex("#E57373")).Children(func() {
				ui.Text(c, d.problem).FontSize(13).LineHeight(1.6).TextColor(a.theme.Text).Wrap().FillWidth().MinWidth(0)
			})
			ui.Button(c, "重试同步").AlignSelf(ui.Start).Margin(6, 24).MinHeight(32).FontSize(13).FocusRingColor(a.theme.Accent).Disabled(d.job != nil).OnClick(func() {
				if d.watch == nil {
					a.reconnectDM()
				} else {
					d.dirty = true
				}
			})
		}
		ui.Row(c.Key("dm-layout")).Label("私信布局").Grow(1).MinHeight(0).FillWidth().Children(func() {
			if !compact || d.selected == "" || d.listOnly {
				a.dmConversationList(c, compact)
			}
			if !compact || d.selected != "" && !d.listOnly {
				ui.Column(c.Key("dm-thread")).Label("私信消息区").Grow(1).MinWidth(0).FillHeight().Children(func() { a.mainDMThread(c, compact) })
			}
		})
	})
}
func (a *desktop) mainDMThread(c *ui.Context, compact bool) {
	d := &a.dm
	cv := a.dmSelected()
	if cv == nil {
		ui.Row(c).Height(chatHeaderHeight(c)).FillWidth().Justify(ui.End).Children(func() { a.windowButtons(c) })
		ui.Column(c).Grow(1).FillWidth().Center().Padding(32).Gap(12).Children(func() {
			ui.Icon(c, icons["plane"]).Size(40, 40).TextColor(a.colors.icon)
			title, description := "开始一段对话", "从成员资料卡发起私信，或在左侧选择一段会话。"
			if d.filter == "requests" {
				title, description = "私信请求", "选择一项请求，查看对方发送的消息，然后决定是否接受。"
			}
			if d.filter == "hidden" {
				title, description = "已隐藏的会话", "选择一段会话恢复显示，即可查看隐藏期间收到的消息。"
			}
			ui.Text(c, title).FontSize(18).FontWeight(600)
			ui.Text(c, description).MaxWidth(296).Wrap().TextAlign(ui.Center).FontSize(14).LineHeight(1.8).TextColor(a.theme.TextMuted)
			if a.pass == nil && a.dmAvailable() {
				ui.Button(c, "登录 SEKAI Pass").OnClick(a.openConnection)
			}
		})
		return
	}
	ui.Row(c).Label("私信会话标题栏").Height(chatHeaderHeight(c)).FillWidth().Padding(0, a.mobileSize(16, 8), 0, a.mobileSize(24, 8)).Gap(a.mobileSize(12, 4)).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).DragWindow().Children(func() {
		if compact {
			a.dmIcon(c, "返回会话列表", "format-chevron-left").OnClick(func() { a.showDMList(d.filter) })
		}
		a.avatar(c, memberFor(cv.Peer.serverUser()), 28)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			title := ui.Text(c, cv.Peer.DisplayName).Label("私信会话标题").TabStop(false).FontSize(a.mobileSize(14, 15)).FontWeight(600).SingleLine()
			if d.focusThread {
				title.Focus()
				d.focusThread = false
			}
			label := "私信"
			if cv.Peer.Username != "" {
				label = "@" + cv.Peer.Username
			}
			ui.Text(c, label).FontSize(11).TextColor(a.theme.TextMuted).SingleLine()
		})
		trigger := a.dmIcon(c, "会话设置", "more").OnClick(func() { d.settingsMenuOpen = !d.settingsMenuOpen })
		a.dmMenu(c, trigger, &d.settingsMenuOpen, func() {
			refuse, description := "拒收消息", "新消息将被拦截，发送者会收到通知。"
			if cv.RefuseIncoming {
				refuse, description = "解除拒收", "恢复接收对方的新消息。"
			}
			a.dmMenuAction(c, refuse, description, func() {
				d.settingsMenuOpen = false
				a.dmDo("refuse", cv.ID, "/refuse", map[string]bool{"refuseIncoming": !cv.RefuseIncoming})
			})
			hide, description := "隐藏会话", "内容和通知将被隐藏，但消息仍会保存。"
			if cv.Hidden {
				hide, description = "恢复显示", "恢复显示消息和提醒。"
			}
			a.dmMenuAction(c, hide, description, func() {
				d.settingsMenuOpen = false
				a.dmDo("hide", cv.ID, "/hide", map[string]bool{"hidden": !cv.Hidden})
			})
		})
		a.windowButtons(c)
	})
	if cv.Hidden {
		ui.Box(c).Grow(1)
		a.mainDMRequestActions(c, cv)
		return
	}
	if d.more && len(d.messages) > 0 {
		ui.Button(c, "加载更早的消息").FontSize(12).AlignSelf(ui.Center).Margin(12, 0, 0, 0).Disabled(d.job != nil).OnClick(func() { a.dmDo("older", cv.ID, fmt.Sprintf("?before=%d", d.messages[0].Seq), nil) })
	}
	if cv.State != "accepted" || cv.RefuseIncoming {
		a.mainDMRequestCard(c, cv)
	}
	a.mainDMLog(c, cv)
	if len(d.messages) == 0 && len(a.visibleDMSends(cv.ID)) == 0 && cv.State == "accepted" && d.historyLoaded {
		ui.Text(c, "发一条消息，打个招呼吧。").FontSize(14).Margin(24).TextColor(a.theme.TextMuted)
	}
	a.privateJumpBar(c, false)
	a.privateLatestButton(c, &d.list, len(d.messages)+len(a.visibleDMSends(cv.ID)))
	if (cv.State == "pending" || cv.State == "rejected") && a.receivedDMRequest(*cv) {
		a.mainDMRequestActions(c, cv)
	}
	if d.mode == "on" && (cv.State == "none" || cv.State == "accepted") {
		a.mainDMComposer(c, cv)
	}
}
func (a *desktop) mainDMRequestCard(c *ui.Context, cv *dmConversation) {
	ui.Column(c).Margin(a.mobileSize(24, 16), a.mobileSize(24, 16), a.mobileSize(28, 24), a.mobileSize(24, 16)).Padding(a.mobileSize(20, 16)).Gap(8).Radius(a.radius(8)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .12)).Children(func() {
		title, description := "", "先发一条消息介绍自己，对方接受后即可继续交流。"
		if cv.State == "pending" {
			title, description = "等待对方接受", "已发送私信请求，等待对方接受。"
			if a.receivedDMRequest(*cv) {
				title, description = cv.Peer.DisplayName+" 想与你交流", "在决定是否接受之前，先看看对方发来的信息。"
			}
		}
		if cv.State == "rejected" {
			title, description = "请求已拒绝", "此私信请求已被拒绝。"
		}
		if cv.State == "accepted" && cv.RefuseIncoming {
			description = "你已拒收对方的新消息。已有记录仍然保留。"
		}
		if title != "" {
			ui.Text(c, "私信请求").FontSize(12).TextColor(a.theme.TextMuted)
			ui.Text(c, title).FontSize(18).FontWeight(600).Wrap()
		}
		ui.Text(c, description).FontSize(14).LineHeight(1.8).TextColor(a.theme.TextMuted).Wrap()
	})
}
func (a *desktop) mainDMRequestActions(c *ui.Context, cv *dmConversation) {
	d := &a.dm
	ui.Column(c).FillWidth().Padding(a.mobileSize(20, 16), a.mobileSize(24, 16)).Gap(14).Background(a.colors.sidebar).BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		description := "一旦接受，你们就可以互相发送消息了。"
		if cv.Hidden {
			description = "会话已隐藏，新消息仍会保存，但不会提醒你。恢复显示后可查看全部记录。"
		} else if cv.State == "rejected" {
			description = "改变主意了？你仍然可以允许进行此对话。"
		}
		ui.Text(c, description).FontSize(13).LineHeight(1.7).Wrap()
		ui.Row(c).FillWidth().Gap(10).Justify(ui.End).Children(func() {
			if cv.Hidden {
				ui.PrimaryButton(c, "恢复显示").Disabled(d.job != nil).OnClick(func() { a.dmDo("hide", cv.ID, "/hide", map[string]bool{"hidden": false}) })
				return
			}
			if cv.State == "pending" {
				ui.Button(c, "拒绝请求").Height(a.mobileSize(40, 44)).Disabled(d.job != nil || d.mode != "on").OnClick(func() { a.dmDo("reject", cv.ID, "/reject", map[string]any{}) })
			}
			label := "接受请求"
			if cv.State == "rejected" {
				label = "重新允许交流"
			}
			ui.PrimaryButton(c, label).Height(a.mobileSize(40, 44)).Disabled(d.job != nil || d.mode != "on").OnClick(func() { a.dmDo("accept", cv.ID, "/accept", map[string]any{}) })
		})
	})
}
func (a *desktop) mainDMComposer(c *ui.Context, cv *dmConversation) {
	d := &a.dm
	draft := a.dmDraft()
	composer := ui.Column(c.Key("dm-composer")).Label("私信输入栏").Padding(a.mobileSize(16, 10), a.mobileSize(24, 12)).Gap(6)
	composer.Children(func() {
		box := ui.Column(c).FillWidth().Padding(a.mobileSize(12, 10), a.mobileSize(12, 8), a.mobileSize(6, 4), a.mobileSize(12, 8)).Radius(a.radius(12)).Background(a.colors.composer)
		if box.FocusWithin() {
			box.InsetShadow(0, 0, 0, 1, alpha(a.theme.Accent, .35))
		}
		box.Children(func() {
			a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
			input := ui.TextArea(c.Key("dm-draft"), &draft.Text).Bind(&d.composer).Label("私信输入框").Placeholder("写一条私信…").Lines(1, 6).MaxHeight(140).MinHeight(25).FillWidth().Padding(0, 4).FontSize(a.mobileSize(15, 16)).LineHeight(1.65).Background(ui.Transparent).Border(0, ui.Transparent).Disabled(draft.ClientID != "").OnTextKey(func(k ui.TextKey) bool {
				if a.dmPickerKey(draft, k) {
					return true
				}
				if a.privateCompletionKey(c, draft, k) {
					return true
				}
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					draft.Text = k.Text()
					a.dmSend()
					return true
				}
				return false
			})
			a.privateDraftSelection(input, draft, &d.focusDraft)
			ui.Row(c).FillWidth().Gap(4).Margin(8, 0, 0, 0).AlignItems(ui.Center).Children(func() {
				for _, kind := range []string{"emoji", "sticker"} {
					label, icon := "选择表情", "emoji"
					if kind == "sticker" {
						label, icon = "选择贴纸", "sticker"
					}
					a.dmIcon(c, label, icon).Disabled(draft.ClientID != "" || !d.ready).OnClick(func() {
						if a.privatePicker.open && a.privatePicker.state.kind == kind {
							a.closePrivatePicker()
							return
						}
						a.privatePicker = privatePickerState{open: true, focus: true, auth: a.pass, source: "dm", id: cv.ID, text: draft.Text, state: completionState{kind: kind}}
						if kind == "sticker" {
							a.loadStickers()
						}
					})
				}
				ui.Box(c).Grow(1)
				count := len(utf16.Encode([]rune(draft.Text)))
				if count >= 200 {
					ui.Text(c, fmt.Sprintf("%d / 256", count)).FontSize(11).TextColor(a.theme.TextMuted)
				}
				label := "发送私信"
				if draft.ClientID != "" {
					label = "重试发送"
				}
				a.dmIcon(c, label, "plane").TextColor(a.theme.Accent).Disabled(!d.ready || strings.TrimSpace(draft.Text) == "" || count > 256).OnClick(a.dmSend)
			})
		})
		if draft.ClientID != "" && d.job == nil {
			a.muted(c, "原消息可能已保存，重试沿用消息编号。")
			ui.Button(c, "保留文字并重新编辑").OnClick(func() { draft.ClientID = ""; draft.Kind, draft.WireText = "", ""; d.focusDraft = true })
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
	a.dmMediaPicker(c, composer)
}

func (a *desktop) mainDMLog(c *ui.Context, cv *dmConversation) {
	d := &a.dm
	pending := a.visibleDMSends(d.selected)
	d.list.Key = func(i int) any {
		if i < len(d.messages) {
			return d.messages[i].Seq
		}
		return pending[i-len(d.messages)].draft.ClientID
	}
	d.list.FollowAnimation = &privateFollowMotion
	ui.List(c.Key("dm-log-"+d.selected), &d.list, len(d.messages)+len(pending), func(i int) {
		if i >= len(d.messages) {
			a.dmOutgoingRow(c, pending[i-len(d.messages)])
			return
		}
		m := d.messages[i]
		name := cv.Peer.DisplayName
		own := m.SenderID == d.auth.profile.ID
		if own {
			name = "你"
		}
		var previous *dmMessage
		if i > 0 {
			previous = &d.messages[i-1]
		}
		a.dmMessageRow(c, m, previous, name, own,
			d.ready && d.mode == "on" && cv.State == "accepted" && a.dmDraft().ClientID == "",
			func() { a.setPrivateReply(a.dmDraft(), m, name); d.focusDraft = true },
			func() {
				a.privateQuote(c, m.ReplyTo, d.messages, func(id string) string {
					if id == d.auth.profile.ID {
						return "你"
					}
					return cv.Peer.DisplayName
				}, &d.list, false)
			})
	}).Grow(1).MinHeight(0).Padding(16, 0)

}

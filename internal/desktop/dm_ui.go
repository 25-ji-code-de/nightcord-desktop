package desktop

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) dmPanel(c *ui.Context) {
	if !a.devFeatures {
		a.mainDMPanel(c)
		return
	}
	d := &a.dm
	ui.Column(c.Key("dm-panel")).Label("私信面板").Grow(1).MinWidth(0).FillHeight().Children(func() {
		a.accountPanelHeader(c, "私信", "返回房间", func() { a.goChat(false) })
		if a.pass == nil {
			a.empty(c, "登录后使用私信", "使用 SEKAI Pass 登录后，从房间成员资料卡发起私信。")
			ui.Button(c, "登录 SEKAI Pass").OnClick(a.openConnection)
			return
		}
		ui.Row(c).Padding(8, 16).Gap(12).AlignItems(ui.Center).Children(func() {
			status := d.status
			if d.job != nil {
				status += " · 正在同步…"
			}
			ui.Text(c, status).FontSize(12).Grow(1).MinWidth(0).Wrap()
			ui.Button(c, "刷新私信").Disabled(d.job != nil).OnClick(func() {
				if d.watch == nil {
					a.reconnectDM()
				} else {
					d.dirty = true
				}
			})
		})
		if d.problem != "" {
			ui.Text(c, d.problem).Label("私信错误").FontSize(13).Wrap().Padding(6, 16)
		}
		if d.mode == "read-only" {
			a.muted(c, "服务器私信处于只读模式。")
		}
		width, _ := c.Size()
		compact := width <= 768 || width <= 1024 && c.Preferences().Pointer == ui.PointerCoarse
		ui.Row(c.Key("dm-layout")).Label("私信布局").Grow(1).MinHeight(0).FillWidth().Children(func() {
			if !compact || d.selected == "" {
				a.dmConversationList(c, compact)
			}
			if !compact || d.selected != "" {
				ui.Column(c.Key("dm-thread")).Label("私信消息区").Grow(1).MinWidth(0).FillHeight().Children(func() { a.dmThread(c) })
			}
		})
	})
}

func (a *desktop) dmThread(c *ui.Context) {
	d := &a.dm
	cv := a.dmSelected()
	if cv == nil {
		a.empty(c, "开始一段对话", "从成员资料卡发起私信，或在左侧选择一段会话。")
		return
	}
	ui.Row(c).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Button(c, "会话列表").Disabled(d.job != nil).OnClick(func() { d.selected = ""; d.messages = nil })
		ui.Text(c, cv.Peer.DisplayName).FontSize(16).Bold()
		state := map[string]string{"none": "首条消息将发送私信申请", "pending": "等待接受私信申请", "accepted": "已接受", "rejected": "申请已拒绝"}[cv.State]
		ui.Text(c, state).FontSize(12)
		if (cv.State == "pending" || cv.State == "rejected") && cv.Initiator != d.auth.profile.ID {
			ui.Button(c, "接受申请").Disabled(d.job != nil || d.mode != "on").OnClick(func() { a.dmDo("accept", cv.ID, "/accept", map[string]any{}) })
			ui.Button(c, "拒绝申请").Disabled(d.job != nil || d.mode != "on" || cv.State == "rejected").OnClick(func() { a.dmDo("reject", cv.ID, "/reject", map[string]any{}) })
		}
	})
	ui.Row(c).Padding(0, 16).Gap(8).Wrap().Children(func() {
		hide := "隐藏会话"
		if cv.Hidden {
			hide = "恢复会话"
		}
		ui.Button(c, hide).Disabled(d.job != nil).OnClick(func() { a.dmDo("hide", cv.ID, "/hide", map[string]bool{"hidden": !cv.Hidden}) })
		refuse := "拒收对方消息"
		if cv.RefuseIncoming {
			refuse = "允许对方消息"
		}
		ui.Button(c, refuse).Disabled(d.job != nil).OnClick(func() { a.dmDo("refuse", cv.ID, "/refuse", map[string]bool{"refuseIncoming": !cv.RefuseIncoming}) })
		ui.Button(c, "标记已读").Disabled(d.job != nil || len(d.messages) == 0).OnClick(func() { a.dmDo("read", cv.ID, "/read", map[string]int64{"seq": d.messages[len(d.messages)-1].Seq}) })
		ui.Button(c, "更早消息").Disabled(d.job != nil || !d.more || len(d.messages) == 0).OnClick(func() { a.dmDo("older", cv.ID, fmt.Sprintf("?before=%d", d.messages[0].Seq), nil) })
	})
	if cv.Hidden {
		a.empty(c, "会话已隐藏", "恢复会话后可查看历史；隐藏不会阻止对方发送，拒收需单独设置。")
		return
	}
	d.list.Key = func(i int) any { return d.messages[i].Seq }
	d.list.FollowAnimation = &privateFollowMotion
	ui.List(c.Key("dm-log-"+d.selected), &d.list, len(d.messages), func(i int) {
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
			d.ready && d.job == nil && d.mode == "on" && cv.State == "accepted" && a.dmDraft().ClientID == "",
			func() { a.setPrivateReply(a.dmDraft(), m, name); d.focusDraft = true },
			func() {
				a.privateQuote(c, m.ReplyTo, d.messages, func(id string) string {
					if id == d.auth.profile.ID {
						return "你"
					}
					return cv.Peer.DisplayName
				}, &d.list, false)
			})
	}).Grow(1).MinHeight(0)
	a.privateJumpBar(c, false)
	a.privateLatestButton(c, &d.list, len(d.messages))
	if d.mode != "on" || cv.State != "none" && cv.State != "accepted" {
		return
	}
	draft := a.dmDraft()
	composer := ui.Column(c.Key("dm-composer-"+d.selected)).Padding(12, 16).Gap(6)
	composer.Children(func() {
		a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
		input := ui.TextArea(c, &draft.Text).Bind(&d.composer).Label("私信输入框").Placeholder("发送私信…").Lines(1, 3).MaxHeight(84).FillWidth().Disabled(draft.ClientID != "").OnTextKey(func(k ui.TextKey) bool {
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

		ui.Row(c).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			label := "发送私信"
			if draft.ClientID != "" {
				label = "重试发送"
			}
			a.privatePickerButtons(c, "dm", d.selected, draft, d.job != nil || !d.ready || d.mode != "on" || (cv.State != "none" && cv.State != "accepted"))
			ui.PrimaryButton(c, label).Disabled(d.job != nil || !d.ready || d.mode != "on" || strings.TrimSpace(draft.Text) == "" || (draft.ClientID == "" && cv.State != "none" && cv.State != "accepted")).OnClick(a.dmSend)
			ui.Text(c, fmt.Sprintf("%d / 256 · Enter 发送", len(utf16.Encode([]rune(draft.Text))))).FontSize(11)
			if draft.ClientID != "" && d.job == nil {
				ui.Button(c, "保留文字并重新编辑").OnClick(func() { draft.ClientID = ""; draft.Kind, draft.WireText = "", ""; d.focusDraft = true })
			}
		})
		if draft.ClientID != "" && d.job == nil {
			a.muted(c, "原消息可能已保存。重试沿用消息编号；重新编辑前请刷新核对历史。")
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
}

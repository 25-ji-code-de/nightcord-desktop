package desktop

import (
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) managedChatPanel(c *ui.Context) {
	d := &a.managedChat
	ui.Column(c.Key(fmt.Sprintf("managed-chat-%d", d.epoch))).Label("用户房聊天").Grow(1).MinWidth(0).FillHeight().Children(func() {
		if a.devFeatures {
			a.accountPanelHeader(c, d.room.Name, "房间管理", a.openRooms)
		} else {
			a.managedHeader(c)
		}
		if d.auth == nil {
			a.empty(c, "登录后进入用户房", "请先在用户房管理中选择已加入的房间。")
			return
		}
		a.managedChatStatus(c)
		if d.visibilityRequired {
			a.managedVisibilityConfirmation(c)
			return
		}
		if d.blocked {
			a.empty(c, "无法访问当前房间", "请在房间管理中核对成员资格后重新进入。")
			return
		}
		a.managedChatLog(c)
		if !a.devFeatures {
			ui.Box(c.Key("managed-reading-anchor")).Height(0).FillWidth().Children(func() { a.managedReadingBottom(c) })
			a.managedComposer(c)
			return
		}
		a.privateLatestButton(c, &d.list, len(d.messages))
		a.devManagedComposer(c)
	})
}

func (a *desktop) managedChatStatus(c *ui.Context) {
	d := &a.managedChat
	ui.Row(c).Hidden(!a.devFeatures && d.ready && !d.more && !d.syncNeeded).Padding(8, 16).Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
		ui.Text(c, fmt.Sprintf("%s · %d 人在线", d.status, len(d.online))).FontSize(12)
		ui.Button(c, "重连用户房").OnClick(a.reconnectManagedChat)
		ui.Button(c, "更早的用户房消息").Disabled(!d.ready || !d.more || d.historyRequest != "").OnClick(func() { a.managedHistory(false) })
		ui.Button(c, "加载用户房新消息").Disabled(!d.ready || d.historyRequest != "").OnClick(func() { a.managedHistory(true) })
	})
	if d.mode == "read-only" || d.room.Status == "archived" {
		ui.Text(c, "房间当前只读，可查看历史").FontSize(12).Padding(4, 16)
	}
	if d.problem != "" {
		ui.Text(c, d.problem).Label("用户房聊天错误").Wrap().FontSize(12).Padding(4, 16)
	}
}

func (a *desktop) managedChatLog(c *ui.Context) {
	d := &a.managedChat
	d.list.Key = func(i int) any { return d.messages[i].Seq }
	d.list.FollowAnimation = &privateFollowMotion
	d.reading.rows = map[int]ui.Rect{}
	ui.Column(c.Key("managed-log-area")).Grow(1).MinHeight(0).FillWidth().Children(func() {
		a.prepareFolds("managed:"+d.room.ID, a.toolMessages())
		list := ui.List(c.Key("managed-log"), &d.list, len(d.messages), func(i int) {
			m := d.messages[i]
			a.foldRow(c, int(m.Seq), func() {
				a.managedMessageRow(c, m,
					d.ready && d.mode == "on" && d.room.Status == "active" && a.managedDraft().ClientID == "",
					func() { a.setPrivateReply(a.managedDraft(), m.dmMessage, m.Sender.DisplayName); d.focusDraft = true },
					func() { a.privateQuote(c, m.ReplyTo, a.managedMessages(), a.managedMemberName, &d.list, true) })
			})
		}).Label("用户房消息列表").Fill().TrackScroll(&d.reading.scroll).Padding(a.mobileSize(16, 12), 0).Gap(2)
		d.reading.bounds = list.Bounds()
		if !a.devFeatures {
			a.managedReadingTab(c)
		}
	})
	a.privateJumpBar(c, true)
}

func (a *desktop) devManagedComposer(c *ui.Context) {
	d := &a.managedChat
	draft := a.managedDraft()
	composer := ui.Column(c).Padding(12, 16).Gap(8)
	composer.Children(func() {
		a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
		input := ui.TextArea(c, &draft.Text).Bind(&d.composer).Label("用户房消息输入").FillWidth().Lines(2, 4).MaxHeight(100).Disabled(draft.ClientID != "").Placeholder("发送文字到用户房").OnTextKey(func(k ui.TextKey) bool {
			return a.privateDraftKey(c, draft, k, a.sendManagedChat)
		})
		a.privateDraftSelection(input, draft, &d.focusDraft)
		ui.Row(c).Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
			label := "发送用户房消息"
			if draft.ClientID != "" {
				label = "重试用户房消息"
			}
			a.privatePickerButtons(c, "room-chat", d.room.ID, draft, !d.ready || d.mode != "on" || d.room.Status != "active")
			ui.PrimaryButton(c, label).Disabled(!d.ready || d.pending != "" || d.mode != "on" || d.room.Status != "active").OnClick(a.sendManagedChat)
			ui.Text(c, fmt.Sprintf("%d / 256", len(utf16.Encode([]rune(draft.Text))))).FontSize(11)
			if draft.ClientID != "" && d.pending == "" {
				ui.Button(c, "保留文字重新编辑").OnClick(func() {
					draft.resumeEditing()
					d.focusDraft = true
					d.problem = "原消息可能已保存；重新发送前请核对历史"
				})
			}
		})
		if draft.ClientID != "" {
			a.muted(c, "等待确认或使用原编号重试；重新编辑前请先核对历史。")
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
}

// Resolve identity tokens for display without rendering public-room resources.
func managedDisplayText(text string) string {
	var out strings.Builder
	for _, part := range sekaiParts(text) {
		if part.kind == "mention" {
			out.WriteString(mentionDisplay(part))
		} else {
			out.WriteString(part.raw)
		}
	}
	return out.String()
}

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) goCurrentChat(bottom bool) {
	if a.guardRoomNavigation(func() { a.goCurrentChat(bottom) }) {
		return
	}
	if !a.devFeatures && a.managedChat.auth != nil {
		a.panel = "room-chat"
		a.managedChat.focusDraft = true
		a.mentionPicker = false
		if bottom {
			a.managedChat.list.ScrollToEnd()
		}
		return
	}
	a.goChat(bottom)
}
func (a *desktop) currentRoomLabel() string {
	if !a.devFeatures && a.managedChat.auth != nil {
		return a.managedChat.room.Name
	}
	return a.publicRoomName()
}
func (a *desktop) toolMessages() []message {
	if a.devFeatures || a.managedChat.auth == nil {
		return a.messages
	}
	out := make([]message, 0, len(a.managedChat.messages))
	for _, m := range a.managedChat.messages {
		when := time.UnixMilli(m.Timestamp).Local()
		profile := serverUser{ID: m.Sender.ID, Name: m.Sender.DisplayName, Username: m.Sender.Username, Authenticated: m.Sender.Authenticated, IsMobile: m.Sender.IsMobile}
		body := m.Text
		if m.ReplyTo > 0 {
			body = fmt.Sprintf("<$SEKAI:Reply::%d> %s", m.ReplyTo, body)
		}
		ids, all := a.messageMentions(body)
		out = append(out, message{id: int(m.Seq), author: memberFor(profile), body: body, date: when.Format("2006-01-02"), when: when.Format("15:04:05"), mentions: ids, everyone: all})
	}
	return out
}
func (a *desktop) toolReadMessages() map[int]bool {
	if a.devFeatures || a.managedChat.auth == nil {
		return a.readMessages
	}
	if a.managedChat.readMessages == nil {
		a.managedChat.readMessages = map[int]bool{}
	}
	return a.managedChat.readMessages
}
func (a *desktop) managedHeader(c *ui.Context) {
	d := &a.managedChat
	ui.Row(c).Label("聊天标题栏").Height(chatHeaderHeight(c)).Shrink(0).DragWindow().Padding(0, 16, 0, a.mobileSize(16, 8)).AlignItems(ui.Center).Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
		if a.mobile {
			a.iconButton(c, "managed-menu", "menu", "切换成员列表", 44, 24).Bind(&a.drawerToggle).OnClick(func() { a.drawerOpen = true })
		}
		ui.Icon(c, icons["channel"]).Size(24, 24).Margin(0, 10)
		ui.Text(c, d.room.Name).Label("当前房间名称").FontSize(16).FontWeight(600).MinWidth(0).SingleLine().Grow(1)
		a.roomButton(c, "房间信息", false).Background(ui.Transparent).OnClick(func() {
			a.rooms.current = &d.room
			a.rooms.screen = "detail"
			a.openRooms()
			if a.rooms.current == nil {
				a.roomsDo("get", d.room.ID, nil)
			}
		})
		a.windowButtons(c)
	})
}
func (a *desktop) managedMemberList(c *ui.Context) {
	d := &a.managedChat
	ui.Scroll(c.Key("managed-members")).Grow(1).MinHeight(0).Padding(12, 8, 0, 8).Children(func() {
		ui.ButtonBase(c).Label("用户房频道").Height(40).FillWidth().Padding(8).Margin(0, 0, 8, 0).Radius(a.radius(6)).Background(a.colors.canvas).TextAlign(ui.Start).OnClick(func() { a.goCurrentChat(true); a.drawerOpen = false }).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["channel"]).Size(24, 24).Margin(0, 10)
				ui.Text(c, d.room.Name).FontSize(15).MinWidth(0).SingleLine()
			})
		})
		online := map[string]bool{}
		for _, id := range d.online {
			online[id] = true
		}
		for _, isOnline := range []bool{true, false} {
			count := 0
			for _, m := range d.members {
				if m.Status == "active" && online[m.ID] == isOnline {
					count++
				}
			}
			title, icon := "文字聊天", "text"
			if !isOnline {
				title, icon = "离线", "offline"
			}
			if !isOnline {
				a.memberHeading(c, "speaker", "语音聊天", 0)
			}
			if !isOnline || !a.classicMembers {
				a.memberHeading(c, icon, title, count)
			}
			for _, m := range d.members {
				if m.Status != "active" || online[m.ID] != isOnline {
					continue
				}
				profile := serverUser{ID: m.ID, Name: m.DisplayName, Username: m.Username, Authenticated: m.Authenticated, IsMobile: m.IsMobile}
				a.memberRow(c, memberFor(profile), 6, isOnline)
			}
		}
	})
}
func (a *desktop) mainManagedMessageRow(c *ui.Context, m managedMessage, canReply bool, reply, quote func()) {
	width, _ := c.Size()
	pad, size, nameSize, timeSize, headerGap, avatarFont := float32(16), float32(40), float32(15), float32(12), float32(8), float32(18)
	if width <= 768 {
		pad, size, avatarFont = 12, 36, 16
	}
	if width <= 480 {
		size, nameSize, timeSize, headerGap, avatarFont = 32, 14, 11, 6, 14
	}
	author := memberFor(serverUser{ID: m.Sender.ID, Name: m.Sender.DisplayName, Username: m.Sender.Username, Authenticated: m.Sender.Authenticated, IsMobile: m.Sender.IsMobile})
	row := ui.Row(c.Key(m.Seq)).Label(fmt.Sprintf("用户房消息 %d", m.Seq)).TabStop(false).FillWidth().Padding(8, pad).Gap(12).AlignItems(ui.Start).Transition(hoverMotion(100))
	if a.managedChat.reading.rows != nil {
		a.managedChat.reading.rows[int(m.Seq)] = row.Bounds()
	}
	if a.managedChat.reading.pending.ID == int(m.Seq) && a.managedChat.jump.highlight == m.Seq {
		row.Focus(ui.FocusOptions{PreventScroll: true})
	}
	row.ContextMenu(func(menu *ui.Menu) {
		if menu.Item("回复").Disabled(!canReply).Chosen() {
			reply()
		}
		if menu.Item("复制文本").Chosen() {
			c.Services().WriteClipboard(readableMessage(m.Text))
		}
		if menu.Item("复制消息源码").Chosen() {
			c.Services().WriteClipboard(m.Text)
		}
	})
	if a.managedMessageMentioned(m.Text) {
		opacity := float32(.1)
		if row.Hovered() {
			opacity = .15
		}
		warning := ui.Hex("#FAA61A")
		row.Background(alpha(warning, opacity)).BorderWidth(0, 0, 0, 2).BorderColor(warning).Padding(8, pad, 8, 14)
	} else if row.Hovered() {
		row.Background(ui.RGBA(4, 4, 5, .07))
	}
	if a.managedChat.jump.highlight == m.Seq && time.Now().Before(a.managedChat.jump.until) {
		row.Background(alpha(a.theme.Accent, .22))
	}
	row.Children(func() {
		ui.ButtonBase(c).Label(fmt.Sprintf("消息头像 %d", m.Seq)).Size(size, size).Shrink(0).OnClick(func() { a.profile = author; a.profileOpen = true }).Children(func() { a.avatarText(c, author, size, avatarFont) })
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Label(fmt.Sprintf("用户房消息头 %d", m.Seq)).Wrap().Gap(headerGap).AlignItems(ui.Baseline).Children(func() {
				ui.ButtonBase(c).Label(fmt.Sprintf("消息发送者 %d", m.Seq)).Tooltip(author.name).Padding(0).MinWidth(0).MaxWidthPercent(70).OnClick(func() { a.profile = author; a.profileOpen = true }).Children(func() { ui.Text(c, author.name).FontSize(nameSize).FontWeight(600).SingleLine() })
				verifiedBadge(c, author.profile)
				ui.Text(c, roomTimeLabel(time.UnixMilli(m.Timestamp), c.Now())).FontSize(timeSize).TextColor(a.theme.TextMuted).SingleLine().Shrink(0)
			})
			if m.ReplyTo > 0 {
				quote()
			}
			a.privateMessageBody(c, m.dmMessage, true)
		})
		a.messageReplyAction(c, row, fmt.Sprintf("回复用户房消息 %d", m.Seq), canReply, reply)
	})
}
func (a *desktop) managedComposer(c *ui.Context) {
	d := &a.managedChat
	draft := a.managedDraft()
	w, h := c.Size()
	outer, inner, minHeight, font, button := float32(16), float32(12), float32(61), float32(15), float32(32)
	if w <= 768 {
		outer, inner, minHeight, font, button = 12, 10, 60, 16, 44
	}
	if w <= 480 {
		outer, inner, minHeight = 8, 6, 56
	}
	if w <= 768 && w > h {
		outer, inner = 8, 8
	}
	writable := d.ready && d.mode == "on" && d.room.Status == "active" && draft.ClientID == ""
	composer := ui.Column(c).Label("用户房输入栏").Shrink(0).Padding(outer).Gap(6)
	composer.Children(func() {
		a.privateReplyPreview(c, draft, func() { d.focusDraft = true })
		var trigger ui.Element
		focused := false
		row := ui.Row(c).Padding(inner, a.mobileSize(16, 10)).Gap(a.mobileSize(12, 8)).AlignItems(ui.Center).MinHeight(minHeight).Radius(a.radius(12)).Background(a.colors.composer)
		row.Children(func() {
			input := ui.TextArea(c, &draft.Text).Bind(&d.composer).Label("用户房消息输入").Grow(1).MinWidth(0).MinHeight(font*1.5).Lines(1, 7).MaxHeight(140).FontSize(font).LineHeight(1.5).Padding(0).Background(ui.Transparent).Border(0, ui.Transparent).FocusRing(false).Disabled(!writable).Placeholder("发送消息").OnTextKey(func(k ui.TextKey) bool {
				if a.privateCompletionKey(c, draft, k) {
					return true
				}
				if k.Key == ui.KeyEnter && k.Mods == 0 {
					draft.Text = k.Text()
					a.sendManagedChat()
					return true
				}
				return false
			})
			a.privateDraftSelection(input, draft, &d.focusDraft)
			focused = input.Focused()
			ui.Row(c).Gap(a.mobileSize(8, 0)).Children(func() {
				a.composerButton(c, "managed-mention", "composer-at", "插入用户房提及", button).Disabled(!writable).OnClick(func() {
					a.insertManagedMention()
				})
				trigger = a.composerButton(c, "managed-format", "format", "文本格式", button).Disabled(!writable).OnClick(a.toggleFormat)
				a.composerButton(c, "managed-picker", "emoji", "选择表情", button).Disabled(!writable).OnClick(func() {
					a.privatePicker = privatePickerState{open: true, focus: true, auth: a.pass, source: "room-chat", id: d.room.ID, state: completionState{kind: "sticker"}}
					a.loadStickers()
				})
			})
		})
		if focused {
			row.DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Stroke(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.theme.Accent, a.radius(16), 2)
			})
		}
		a.formatPanel(c, trigger, row)
		if draft.ClientID != "" && d.pending == "" {
			ui.Button(c, "重试用户房消息").Disabled(!d.ready).OnClick(a.sendManagedChat)
			ui.Button(c, "保留文字重新编辑").OnClick(func() { draft.ClientID = ""; draft.Kind, draft.WireText = "", ""; d.focusDraft = true })
		}
		a.privateCompletionPanel(c, draft, d.composer.Focused(c), composer.FocusWithin())
	})
}

func (a *desktop) insertManagedMention() {
	d := &a.managedChat
	draft := a.managedDraft()
	if !d.ready || d.mode != "on" || d.room.Status != "active" || draft.ClientID != "" {
		return
	}
	runes := []rune(draft.Text)
	start, end := max(0, min(draft.start, len(runes))), max(0, min(draft.end, len(runes)))
	if end < start {
		end = start
	}
	next := string(runes[:start]) + "@" + string(runes[end:])
	if utf16Length(next) > 256 {
		return
	}
	draft.Text = next
	pos := start + 1
	draft.caret = &pos
	d.focusDraft = true
	a.loadManagedMentions()
}

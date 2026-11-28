package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) mainDMQuote(c *ui.Context, label string, seq int64) {
	b := ui.ButtonBase(c).Label(fmt.Sprintf("引用消息 %d", seq)).Tooltip(label).FillWidth().MinWidth(0).
		Margin(4, 0, 8, 0).Padding(0, 0, 0, 10).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).
		OnClick(func() { a.locatePrivateMessage(seq, false) })
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["message-reply"]).Size(14, 14).Shrink(0).TextColor(a.theme.TextMuted)
			ui.Text(c, label).FontSize(12).Grow(1).MinWidth(0).SingleLine().TextColor(a.theme.TextMuted)
		})
	})
}

func (a *desktop) mainDMMessageRow(c *ui.Context, m dmMessage, previous *dmMessage, name string, own, canReply bool, reply, quote func()) {
	if a.dm.selectionConversation != a.dm.selected || a.panel != "dm" {
		a.dm.selectedMessage = 0
		a.dm.selectionConversation = a.dm.selected
	}
	if !canReply && a.dm.selectedMessage == m.Seq {
		a.dm.selectedMessage = 0
	}
	originalReply := reply
	reply = func() { a.dm.selectedMessage = 0; originalReply() }
	compact := a.dmCompact(c)
	padX, padY, padTextX, avatarSize := float32(24), float32(10), float32(14), float32(34)
	if compact {
		padX, padY, padTextX, avatarSize = 16, 9, 12, 28
	}
	newDay, grouped := privateMessageGroup(m, previous)
	person := memberFor(serverUser{ID: m.SenderID, Name: name})
	if own && a.pass != nil {
		person = a.accountMember()
	} else if cv := a.dmSelected(); cv != nil && cv.Peer.ID == m.SenderID {
		person = memberFor(cv.Peer.serverUser())
	}
	name = person.name
	ui.Column(c.Key(m.Seq)).Label(fmt.Sprintf("私信 %d", m.Seq)).FillWidth().Children(func() {
		if newDay {
			ui.Row(c).FillWidth().Margin(8, padX, 20, padX).Gap(12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Grow(1).Height(1).Background(alpha(a.theme.Text, .08))
				ui.Text(c, time.UnixMilli(m.Timestamp).Local().Format("1月2日")).Font(referenceMono()).FontSize(11).LineHeight(1.5).TextColor(a.theme.TextMuted)
				ui.Box(c).Grow(1).Height(1).Background(alpha(a.theme.Text, .08))
			})
		}
		vertical := float32(10)
		if grouped {
			vertical = 2
		}
		row := ui.Row(c).Label(fmt.Sprintf("私信消息行 %d", m.Seq)).TabStop(true).FillWidth().Padding(vertical, padX).Gap(10).AlignItems(ui.Start)
		row.OnShortcut(0, ui.KeyEscape, func() { a.dm.selectedMessage = 0; a.dm.composer.Focus(c) })
		toggle := func() {
			if !canReply {
				return
			}
			if a.dm.selectedMessage == m.Seq {
				a.dm.selectedMessage = 0
			} else {
				a.dm.selectedMessage = m.Seq
			}
		}
		if canReply {
			row.OnClick(toggle)
		}
		if a.dm.selectedMessage == m.Seq && row.PressedOutside() {
			a.dm.selectedMessage = 0
		}
		row.ContextMenu(func(menu *ui.Menu) {
			if menu.Item("回复").Disabled(!canReply).Chosen() {
				reply()
			}
			if menu.Item("复制文本").Chosen() {
				c.Services().WriteClipboard(m.Text)
			}
		})
		row.Children(func() {
			if own {
				ui.Box(c).Grow(1)
			}
			size := avatarSize
			avatar := func() {
				ui.Box(c).Size(size, size).Shrink(0).Margin(2, 0, 0, 0).Children(func() {
					if !grouped {
						a.avatar(c, person, size)
					}
				})
			}
			if !own {
				avatar()
			}
			width, _ := c.Size()
			maximum := float32(560)
			if a.dmCompact(c) {
				maximum = width - 108
			} else {
				maximum = min(maximum, (width-navigationWidth-280-48)*.72)
			}
			body := ui.Column(c).MaxWidth(maximum).MinWidth(0)
			body.Children(func() {
				if !grouped {
					header := ui.Row(c).Gap(8).Margin(0, 2, 6, 2).AlignItems(ui.Baseline)
					if own {
						header.Justify(ui.End)
					}
					header.Children(func() {
						clock := func() {
							ui.Text(c, time.UnixMilli(m.Timestamp).Local().Format("15:04")).Font(referenceMono()).FontSize(11).TextColor(a.theme.TextMuted)
						}
						if own {
							clock()
						}
						ui.Text(c, name).Label(fmt.Sprintf("消息发送者 %d", m.Seq)).FontSize(13).FontWeight(600)
						if !own {
							clock()
						}
					})
				}
				bg := alpha(a.theme.Text, .04)
				if own {
					bg = a.colors.composer
				}
				surface := ui.Column(c).Padding(padY, padTextX).Radius(a.radius(8)).Background(bg).Border(1, alpha(a.settingsLineColor(), .08)).Transition(hoverMotion(150))
				if (row.Hovered() && c.Preferences().Pointer != ui.PointerCoarse) || row.FocusWithin() || a.dm.selectedMessage == m.Seq {
					surface.BorderColor(alpha(a.theme.Text, .22))
				}
				if a.dm.jump.highlight == m.Seq && time.Now().Before(a.dm.jump.until) {
					surface.Background(alpha(a.theme.Accent, .22))
				}
				if m.Kind == "sticker" {
					surface.Padding(2, 0).Background(ui.Transparent).BorderColor(ui.Transparent)
				}
				surface.Children(func() {
					if m.ReplyTo > 0 {
						quote()
					}
					a.privateMessageBody(c, m, false, toggle)
				})
			})
			show := (row.Hovered() && c.Preferences().Pointer != ui.PointerCoarse) || row.FocusWithin() || a.dm.selectedMessage == m.Seq
			target := float32(0)
			if show {
				target = 1
			}
			opacity := row.AnimateWith("reply", target, 150*time.Millisecond, ui.CubicBezier(0, 0, .58, 1))
			action := a.dmIcon(c, fmt.Sprintf("回复私信 %d", m.Seq), "message-reply").Absolute().Size(32, 32).Top(24).Background(a.colors.sidebar).Border(1, a.colors.navigation).Opacity(opacity).Translate(0, 4*(1-opacity)).Shadow(0, 2, 4, 0, ui.RGBA(0, 0, 0, .3)).HitTest(func(_, _ float32, _ ui.Rect) bool { return show }).Disabled(!canReply).OnClick(reply)
			if action.Hovered() {
				action.Background(a.colors.canvas)
			}
			if own {
				action.AttachTo(body, ui.AnchorTopLeft, ui.AnchorTopRight).Left(-8)
			} else {
				action.AttachTo(body, ui.AnchorTopRight, ui.AnchorTopLeft).Right(-8)
			}
			if grouped {
				action.Top(2)
			}
			if compact {
				action.Size(44, 44).Top(-8)
				if own {
					action.Left(32)
				} else {
					action.Right(32)
				}
			}
			if own {
				avatar()
			} else {
				ui.Box(c).Grow(1)
			}
		})
	})
}

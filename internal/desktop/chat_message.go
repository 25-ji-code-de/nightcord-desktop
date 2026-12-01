package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

func messageFontSize(c *ui.Context) float32 {
	width, _ := c.Size()
	if width <= 480 {
		return 14
	}
	return 15
}

func (a *desktop) pollMessageHighlight(c *ui.Context) {
	if a.highlightID == 0 {
		a.highlightStarted = time.Time{}
		return
	}
	if a.highlightStarted.IsZero() {
		a.highlightStarted = c.Now()
	}
	remaining := 2*time.Second - c.Now().Sub(a.highlightStarted)
	if remaining <= 0 {
		a.highlightID = 0
		a.highlightStarted = time.Time{}
		return
	}
	c.After(remaining)
}

func (a *desktop) messageRow(c *ui.Context, m message) {
	width, _ := c.Size()
	pad, avatarSize, avatarFont := float32(16), float32(40), float32(18)
	nameSize, timeSize, headerGap := float32(15), float32(12), float32(8)
	if width <= 768 {
		pad, avatarSize, avatarFont = 12, 36, 16
	}
	if width <= 480 {
		avatarSize, avatarFont, nameSize, timeSize, headerGap = 32, 14, 14, 11, 6
	}
	row := ui.Row(c.Key(m.id)).Label(fmt.Sprintf("消息 %d", m.id)).TabStop(false).Padding(8, pad).Gap(12).AlignItems(ui.Start).Transition(hoverMotion(100))
	a.trackFoldInteraction(row, m.id)
	if a.toolJumpFocusID == m.id && a.panel == "chat" {
		row.Focus(ui.FocusOptions{PreventScroll: true})
		a.toolJumpFocusID = 0
	}
	row.ContextMenu(func(menu *ui.Menu) {
		if !m.system && menu.Item("回复").Chosen() {
			a.replyTo(m, c)
		}
		if menu.Item("复制文本").Chosen() {
			c.Services().WriteClipboard(readableMessage(m.body))
		}
		if menu.Item("复制消息源码").Chosen() {
			c.Services().WriteClipboard(m.body)
		}
	})
	if a.reading.rows != nil {
		a.reading.rows[m.id] = row.Bounds()
	}
	hovered := row.Hovered()
	if a.isMention(m) {
		opacity := float32(.1)
		if hovered {
			opacity = .15
		}
		warning := ui.Hex("#FAA61A")
		row.Background(alpha(warning, opacity)).BorderWidth(0, 0, 0, 2).BorderColor(warning).Padding(8, pad, 8, 14)
	} else if hovered {
		row.Background(ui.RGBA(4, 4, 5, .07))
	}
	if m.id == a.highlightID {
		opacity := float32(.2)
		if !c.Preferences().ReduceMotion {
			progress := min(float32(1), max(float32(0), float32(c.Now().Sub(a.highlightStarted))/float32(2*time.Second)))
			opacity = .4 - .2*ui.CubicBezier(0, 0, .58, 1)(progress)
			c.AnimationFrame()
		}
		row.Background(alpha(a.theme.Accent, opacity))
	}
	row.Children(func() {
		if m.system {
			ui.Box(c).Size(avatarSize, avatarSize).Shrink(0).Radius(a.radius(avatarSize / 2)).Background(m.author.color).Center().Children(func() { ui.Icon(c, icons["channel"]).Size(24, 24) })
		} else if m.sender != nil {
			a.messageAvatar(c, m, avatarSize, avatarFont)
		} else {
			ui.ButtonBase(c.Key("message-avatar")).Label("查看资料 "+m.author.name).Tooltip("查看 "+m.author.name+" 的资料").Size(avatarSize, avatarSize).Shrink(0).Radius(a.radius(avatarSize / 2)).OnClick(func() { a.openMessageProfile(m) }).Children(func() { a.messageAvatar(c, m, avatarSize, avatarFont) })
		}
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Label(fmt.Sprintf("消息头 %d", m.id)).Gap(headerGap).AlignItems(ui.Baseline).Wrap().Children(func() {
				if m.sender != nil {
					ui.Text(c, m.author.name).Label(fmt.Sprintf("消息作者 %d", m.id)).Tooltip(m.author.name).MinWidth(0).MaxWidthPercent(70).FontWeight(600).FontSize(nameSize).SingleLine()
				} else {
					ui.ButtonBase(c.Key("message-author")).Label(fmt.Sprintf("消息作者 %d", m.id)).Tooltip(m.author.name).MinWidth(0).MaxWidthPercent(70).Padding(0).OnClick(func() {
						if !m.system {
							a.openMessageProfile(m)
						}
					}).Children(func() { ui.Text(c, m.author.name).FontWeight(600).FontSize(nameSize).SingleLine() })
				}
				verifiedBadge(c, m.author.profile)
				a.forwardedBadge(c, m)
				ui.Text(c, messageTimeLabel(m, c.Now())).Tooltip(m.date + " " + m.when).FontSize(timeSize).TextColor(a.theme.TextMuted).SingleLine().Shrink(0)
			})
			ui.Column(c.Key("message-body")).Label(fmt.Sprintf("消息正文 %d", m.id)).FillWidth().MinWidth(0).Children(func() {
				if m.system {
					a.messageBody(c, m.body)
				} else {
					a.foldedBody(c, m.id, m.body, func() { a.messageBody(c, m.body) })
				}
			})
		})
		if m.system {
			return
		}
		a.messageReplyAction(c, row, fmt.Sprintf("回复消息 %d", m.id), true, func() { a.replyTo(m, c) })
	})
}

func (a *desktop) openMessageProfile(m message) {
	snapshot := m.author
	if m.sender != nil {
		snapshot = memberFor(*m.sender)
	}
	a.showProfile(snapshot, true)
}

func (a *desktop) messageReplyAction(c *ui.Context, row ui.Element, label string, enabled bool, action func()) {
	shown := row.Hovered() || row.FocusWithin()
	target := float32(0)
	if shown {
		target = 1
	}
	visibility := row.AnimateWith("reply-visible", target, 150*time.Millisecond, ui.CubicBezier(0, 0, .58, 1))
	reply := ui.ButtonBase(c.Key("message-reply")).Label(label).Tooltip("回复此消息").Absolute().Top(-12).Right(12).Size(32, 32).Radius(a.radius(4)).Background(a.colors.sidebar).Border(1, a.colors.navigation).TextColor(ui.Hex("#B9BBBE")).Shadow(0, 2, 4, 0, ui.RGBA(0, 0, 0, .3)).ZIndex(1).Center().Opacity(visibility).Translate(0, 4*(1-visibility)).IgnoreInput(!shown).Transition(hoverMotion(100)).Disabled(!enabled).OnClick(action)
	scale := float32(1)
	if reply.Hovered() {
		scale = 1.05
		reply.Background(a.colors.canvas).TextColor(a.theme.Text).BorderColor(ui.Hex("#6D638A")).Shadow(0, 4, 8, 0, ui.RGBA(0, 0, 0, .4))
	}
	if reply.Pressed() {
		scale = .95
		reply.Background(a.colors.sidebar)
	}
	scale = .95 + (reply.AnimateWith("hover-scale", scale, 150*time.Millisecond, ui.CubicBezier(0, 0, .58, 1))-.95)*visibility
	reply.Scale(scale, scale)
	reply.Children(func() { ui.Icon(c, icons["message-reply"]).Size(20, 20) })
}

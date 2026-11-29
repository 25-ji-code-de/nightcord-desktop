package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
)

// Completion belongs to the draft, including its dismissed token. Changing
// conversations or accounts can never apply an old candidate to another input.
type privateCompletion struct {
	state      completionState
	text       string
	start, end int
	list       ui.ListState
	reveal     bool
}

func (a *desktop) activePrivateDraft() *dmDraft {
	if a.pass == nil {
		return nil
	}
	if a.panel == "dm" && a.dm.auth == a.pass {
		if cv := a.dmSelected(); cv != nil && !cv.Hidden {
			return a.dmDraft()
		}
	}
	if a.panel == "room-chat" && a.managedChat.auth == a.pass && !a.managedChat.blocked {
		return a.managedDraft()
	}
	return nil
}

func (a *desktop) dismissPrivateCompletion() bool {
	d := a.activePrivateDraft()
	if d == nil || d.complete.state.kind == "" {
		return false
	}
	d.complete.state = completionState{}
	return true
}

func (a *desktop) syncPrivateCompletion(d *dmDraft) {
	p := &d.complete
	if p.text == d.Text && p.start == d.start && p.end == d.end {
		return
	}
	p.text, p.start, p.end = d.Text, d.start, d.end
	p.state = completionAt(d.Text, d.start, d.end)
	// Private inputs never borrow public-room names, everyone or AI targets.
	if p.state.kind == "mention" {
		if a.panel != "room-chat" {
			p.state = completionState{}
		} else if !a.managedChat.mentions.loaded || time.Since(a.managedChat.mentions.loadedAt) > time.Minute {
			a.loadManagedMentions()
		}
	}
	p.list.ScrollTo(0, ui.Start)
	if p.state.kind == "sticker" {
		a.loadStickers()
	}
}

func (a *desktop) choosePrivateCompletion(d *dmDraft, o completionOption, c *ui.Context) bool {
	p := &d.complete
	if a.activePrivateDraft() != d || d.ClientID != "" || p.state.kind == "" || p.text != d.Text {
		return false
	}
	if o.person != nil {
		valid := false
		for _, current := range a.privateCompletionOptions(d) {
			if current.person != nil && current.person.id == o.person.id && current.insertion == o.insertion {
				valid = true
				break
			}
		}
		if !valid {
			return false
		}
	}
	r := []rune(d.Text)
	start, end := p.state.start, p.state.end
	if start < 0 || end < start || end > len(r) {
		return false
	}
	if p.state.kind == "sticker" && end < len(r) && r[end] == ']' {
		end++
	}
	d.Text = string(r[:start]) + o.insertion + string(r[end:])
	caret := start + len([]rune(o.insertion))
	d.caret = &caret
	d.complete = privateCompletion{text: d.Text, start: caret, end: caret}
	if a.panel == "dm" {
		a.dm.composer.Focus(c)
	} else {
		a.managedChat.composer.Focus(c)
	}
	return true
}

func (a *desktop) privateCompletionKey(c *ui.Context, d *dmDraft, k ui.TextKey) bool {
	p := &d.complete
	if k.Mods != 0 || p.state.kind == "" || a.activePrivateDraft() != d || d.ClientID != "" {
		return false
	}
	if k.Key == ui.KeyEscape {
		p.state = completionState{}
		return true
	}
	options := a.privateCompletionOptions(d)
	switch k.Key {
	case ui.KeyUp, ui.KeyDown:
		if len(options) > 0 {
			delta := 1
			if k.Key == ui.KeyUp {
				delta = -1
			}
			p.state.selected = (p.state.selected + delta + len(options)) % len(options)
			p.reveal = true
		}
		return true
	case ui.KeyEnter, ui.KeyTab:
		if p.state.kind == "mention" && a.managedChat.mentions.job != nil {
			return true
		}
		// A text event ahead of the current frame needs a fresh token range.
		// Do not insert into the stale range or accidentally send the draft.
		if k.Text() != p.text {
			return true
		}
		if len(options) > 0 {
			if a.choosePrivateCompletion(d, options[p.state.selected%len(options)], c) {
				k.SetText(d.Text)
			}
			return true
		}
		p.state = completionState{}
	}
	return false
}

func (a *desktop) privateCompletionPanel(c *ui.Context, d *dmDraft, focused, within bool) {
	p := &d.complete
	if d.ClientID != "" || a.privatePicker.open || a.imageOpen || (!focused && !within) {
		p.state = completionState{}
		return
	}
	if focused {
		a.syncPrivateCompletion(d)
	}
	if p.state.kind == "" {
		return
	}
	options := a.privateCompletionOptions(d)
	if len(options) > 0 {
		p.state.selected %= len(options)
	}
	ui.Column(c.Key("private-completion")).Bind(&a.alerts.completion).Label("会话自动补全").Absolute().BottomPercent(100).Left(16).Right(16).MaxWidth(420).ZIndex(5).
		Padding(6).Gap(4).Radius(a.radius(8)).Background(a.colors.sidebar).Border(1, alpha(a.theme.Text, .15)).Shadow(0, -3, 12, 0, ui.RGBA(0, 0, 0, .25)).Children(func() {
		ui.Text(c, "↑ ↓ 选择 · Enter / Tab 插入 · Esc 关闭").FontSize(11).TextColor(a.theme.TextMuted).Padding(2, 6)
		if len(options) == 0 {
			label := "没有匹配项，继续输入或按 Esc 关闭"
			if p.state.kind == "mention" {
				m := &a.managedChat.mentions
				if m.job != nil {
					label = "正在读取房间成员…"
				} else if m.problem != "" {
					label = m.problem
					ui.Button(c, "重试读取成员").OnClick(a.loadManagedMentions)
				}
			}
			if p.state.kind == "sticker" && len(a.stickers) == 0 {
				label = "正在加载贴纸…"
				if a.stickersError != "" {
					label = a.stickersError
					ui.Button(c, "重试加载贴纸").OnClick(a.loadStickers)
				}
			}
			ui.Text(c, label).Wrap().FontSize(12).Padding(6)
			return
		}
		if p.reveal {
			p.list.ScrollTo(p.state.selected, ui.Center)
			p.reveal = false
		}
		ui.List(c.Key(p.state.kind), &p.list, len(options), func(i int) {
			o := options[i]
			label := "补全 " + o.label
			if o.person != nil {
				label = "提及候选 " + o.person.id
			}
			b := ui.ButtonBase(c.Key(o.insertion)).Label(label).Tooltip(o.label+" · "+o.detail).Height(42).FillWidth().Radius(a.radius(4)).Padding(4, 8).Transition(hoverMotion(100))
			if i == p.state.selected || b.Hovered() {
				b.Background(alpha(a.theme.Accent, .16))
			}
			b.OnClick(func() { a.choosePrivateCompletion(d, o, c) }).Children(func() {
				ui.Row(c).Fill().Gap(10).AlignItems(ui.Center).Children(func() {
					if o.person != nil {
						a.avatar(c, *o.person, 28)
					} else if o.emoji != nil {
						a.emojiImage(c, o.emoji, 28)
					} else {
						netimage.Image(c, o.sticker.url, netimage.Options{MaxSide: 128, Fit: ui.Contain}).Size(28, 28)
					}
					ui.Text(c, o.label).FontSize(13).SingleLine().Grow(1).MinWidth(0)
					ui.Text(c, o.detail).FontSize(11).SingleLine().MaxWidth(110).TextColor(a.theme.TextMuted)
				})
			})
		}).Height(min(float32(168), float32(len(options)*42)))
	})
}

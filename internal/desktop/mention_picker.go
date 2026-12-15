package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) mentionAvatar(c *ui.Context, candidate mentionCandidate, size float32) {
	if candidate.kind == "user" {
		a.avatar(c, candidate.member, size)
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Radius(a.radius(6)).Background(alpha(ui.Hex("#A78BFA"), .12)).Center().Children(func() {
		ui.Icon(c, icons["mention-"+candidate.kind]).Size(18, 18).TextColor(ui.Hex("#A78BFA"))
	})
}

func (a *desktop) mentionPanel(c *ui.Context) {
	groups := a.mentionGroups(a.mentionQuery)
	inputColor := ui.Hex("#1E1B24")
	subtleColor := ui.Hex("#888888")
	if a.paletteName == "indigo" {
		inputColor = ui.Hex("#1E203C")
		subtleColor = ui.Hex("#9FA9CD")
	}
	var rows []ui.Element
	closePicker := func() { a.mentionPicker = false; a.composer.Focus(c) }
	ui.Column(c.Key("mention-picker")).Label("提及选择器").Grow(1).MinHeight(0).Transition(pickerMotion()).Children(func() {
		ui.Row(c).Padding(14, 10, 4, 16).Gap(8).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "提及成员").Label("提及成员标题").FontSize(14).FontWeight(600).LineHeight(20.0 / 14)
				ui.Text(c, "选中后插入到输入框光标处").FontSize(12).LineHeight(16.0 / 12).TextColor(a.theme.TextMuted)
			})
			a.iconButton(c, "close-mentions", "close", "关闭提及成员", a.mobileSize(28, 44), 16).OnClick(closePicker)
		})
		a.mentionSearch(c, groups, inputColor)
		rows = a.mentionRows(c, groups, subtleColor)
	})
	a.bindMentionKeys(c, rows, closePicker)
}

func (a *desktop) mentionSearch(c *ui.Context, groups []mentionGroup, inputColor ui.Color) {
	search := ui.Row(c).Height(a.mobileSize(36, 46)).Shrink(0).Margin(8, 10, 6, 10).Padding(0, 9).Gap(6).AlignItems(ui.Center).
		Radius(a.radius(6)).Border(1, ui.RGBA(255, 255, 255, .14)).Background(alpha(inputColor, .55))
	if a.mentionInput.Focused(c) {
		search.BorderColor(alpha(a.theme.Accent, .75)).Background(alpha(inputColor, .8)).Shadow(0, 0, 0, 2, alpha(a.theme.Accent, .28))
	}
	search.Children(func() {
		ui.Icon(c, icons["search"]).Size(16, 16).Shrink(0).TextColor(a.colors.icon)
		input := ui.TextInput(c, &a.mentionQuery).Bind(&a.mentionInput).Label("筛选成员").Placeholder("搜索成员").Grow(1).MinWidth(0).Height(32).
			FontSize(a.mobileSize(13, 16)).Padding(0).Border(0, ui.Transparent).Background(ui.Transparent).FocusRingColor(ui.Transparent).PlaceholderColor(a.theme.TextMuted)
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && len(groups) > 0 {
				a.insertMention(groups[0].members[0].member, c)
				return true
			}
			return false
		})
	})
}

func (a *desktop) mentionRows(c *ui.Context, groups []mentionGroup, subtleColor ui.Color) []ui.Element {
	var rows []ui.Element
	ui.Scroll(c.Key("mention-list")).Grow(1).MinHeight(0).Padding(2, 10, 14, 10).Children(func() {
		if len(groups) == 0 {
			ui.Column(c).Margin(36, 8).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["search"]).Size(22, 22).Opacity(.7).TextColor(a.theme.TextMuted)
				ui.Text(c, "没有找到匹配的成员").FontSize(13).TextColor(a.theme.TextMuted)
			})
		}
		for i, group := range groups {
			container := ui.Column(c.Key(group.label)).FillWidth().Shrink(0)
			if i > 0 {
				container.Margin(0)
			} // Adjacent CSS margins collapse into the heading's 10px.
			container.Children(func() {
				ui.Text(c, group.label).Margin(10, 6, 3, 6).FontSize(12).LineHeight(16.0 / 12).FontWeight(600).TextColor(a.theme.TextMuted)
				for _, candidate := range group.members {
					rows = append(rows, a.mentionRow(c, candidate, subtleColor))
				}
			})
		}
	})
	return rows
}

func (a *desktop) mentionRow(c *ui.Context, candidate mentionCandidate, subtleColor ui.Color) ui.Element {
	m := candidate.member
	b := ui.ButtonBase(c.Key(candidate.kind + ":" + m.id)).Label("提及 " + m.name).Tooltip(candidate.title).FillWidth().Height(46).Shrink(0).
		Padding(6).Radius(a.radius(4)).Transition(hoverMotion(120)).OnClick(func() { a.insertMention(m, c) })
	muted := a.theme.TextMuted
	if b.Hovered() || b.Focused() {
		b.Background(ui.RGBA(255, 255, 255, .1))
		muted = a.theme.Text
	}
	b.Children(func() {
		ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
			a.mentionAvatar(c, candidate, 32)
			ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
				ui.Text(c, m.name).Label("提及名称 " + m.id).FontSize(14).Height(18).LineHeight(18.0 / 14).FontWeight(500).SingleLine().TextAlign(ui.Start)
				ui.Text(c, candidate.detail).Label("提及身份 " + m.id).FontSize(12).Height(16).LineHeight(16.0 / 12).TextColor(muted).SingleLine().TextAlign(ui.Start)
			})
			if candidate.kind == "user" {
				color := alpha(subtleColor, .5)
				if candidate.online {
					color = a.colors.online
				}
				ui.Box(c).Label("提及状态 "+m.id).Size(8, 8).Shrink(0).Radius(4).Background(color)
			}
		})
	})
	return b
}

func (a *desktop) bindMentionKeys(c *ui.Context, rows []ui.Element, closePicker func()) {
	active := a.mentionInput.Focused(c)
	current := -1
	for i, row := range rows {
		if row.Focused() {
			active = true
			current = i
			break
		}
	}
	if !active {
		return
	}
	c.OnShortcut(0, ui.KeyEscape, closePicker)
	if len(rows) == 0 {
		return
	}
	focus := func(i int) { rows[i].Focus(); rows[i].ScrollIntoView() }
	c.OnShortcut(0, ui.KeyDown, func() { focus((current + 1) % len(rows)) })
	c.OnShortcut(0, ui.KeyUp, func() {
		if current < 0 {
			focus(len(rows) - 1)
		} else {
			focus((current + len(rows) - 1) % len(rows))
		}
	})
	if current >= 0 {
		c.OnShortcut(0, ui.KeyHome, func() { focus(0) })
		c.OnShortcut(0, ui.KeyEnd, func() { focus(len(rows) - 1) })
	}
}

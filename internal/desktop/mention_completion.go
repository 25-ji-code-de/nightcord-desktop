package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) completionPanel(c *ui.Context) {
	if a.completion.kind == "emoji" || a.completion.kind == "sticker" {
		a.mediaPicker(c)
		return
	}
	options := a.completionOptions()
	if len(options) == 0 {
		return
	}
	ui.Scroll(c.Key("completion")).Bind(&a.alerts.completion).Label("输入补全").Absolute().Left(a.mobileSize(16, 12)).Bottom(a.mobileSize(85, 76)).Width(242).MaxHeight(240).
		Radius(a.radius(4)).Background(ui.Hex("#2F3136")).Border(1, ui.Hex("#202225")).Shadow(0, -4, 12, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
		for i, o := range options {
			candidate := *o.candidate
			b := ui.ButtonBase(c.Key(candidate.kind+":"+o.person.id)).Label("补全 "+o.label).Tooltip(candidate.title).FillWidth().MinHeight(44).Shrink(0).Padding(6, 10)
			if i == a.completion.selected || b.Hovered() {
				b.Background(ui.Hex("#40444B"))
			}
			if i == a.completion.selected && a.completionReveal {
				b.ScrollIntoView()
			}
			b.OnClick(func() { a.chooseCompletion(o, c) }).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
					a.mentionAvatar(c, candidate, 24)
					if candidate.kind == "user" {
						ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
							ui.Text(c, o.label).FontSize(14).LineHeight(1.5).SingleLine()
							ui.Text(c, o.detail).FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted).SingleLine()
						})
						color := ui.Hex("#747F8D")
						if candidate.online {
							color = ui.Hex("#43B581")
						}
						ui.Box(c).Size(8, 8).Shrink(0).Radius(4).Background(color)
					} else {
						ui.Text(c, o.label).FontSize(14).Grow(1).MinWidth(0).SingleLine()
						ui.Text(c, o.detail).FontSize(12).TextColor(a.theme.TextMuted).Shrink(0)
					}
				})
			})
		}
	})
	a.completionReveal = false
}

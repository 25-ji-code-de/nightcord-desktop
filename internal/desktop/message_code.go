package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

func (a *desktop) codeBlock(c *ui.Context, p sekaiPart, key string) {
	revealKey := a.messageRevealKey(key + "|" + p.raw)
	collapsed := descBool(p, "collapse") && !a.revealed[revealKey]
	ui.Column(c).FillWidth().Margin(6, 0).Radius(a.radius(6)).Clip().Background(ui.RGBA(20, 16, 30, .65)).ContextMenu(func(menu *ui.Menu) {
		if menu.Item("复制代码").Chosen() {
			c.Services().WriteClipboard(p.text)
		}
	}).Children(func() {
		ui.Row(c).Padding(4, 10).Gap(8).AlignItems(ui.Center).Background(ui.RGBA(0, 0, 0, .25)).BorderWidth(0, 0, 1, 0).BorderColor(ui.RGBA(255, 255, 255, .06)).Children(func() {
			if p.desc["name"] != "" {
				ui.Text(c, p.desc["name"]).FontSize(12).LineHeight(1.6).FontWeight(600).TextColor(ui.RGBA(255, 255, 255, .85))
			}
			if lang := p.desc["lang"]; lang != "" && lang != "plain" {
				ui.Text(c, strings.ToLower(lang)).Font(referenceMono()).FontSize(12).LineHeight(1.6).TextColor(ui.RGBA(255, 255, 255, .385))
			}
			ui.Spacer(c)
			if descBool(p, "collapse") {
				text, label := "Collapse", "收起代码"
				if collapsed {
					text, label = "Expand", "展开代码"
				}
				ui.Button(c, text).Label(label).FontSize(11).LineHeight(1.6).Padding(1, 8).Height(22).Radius(a.radius(4)).Background(ui.Transparent).Border(1, ui.RGBA(255, 255, 255, .15)).TextColor(ui.RGBA(255, 255, 255, .55)).OnClick(func() { a.revealed[revealKey] = !a.revealed[revealKey] })
			}
		})
		viewport := ui.Box(c).FillWidth().Clip()
		if collapsed {
			viewport.MaxHeight(60.75)
		}
		viewport.Children(func() {
			ui.ScrollHorizontal(c).FillWidth().Padding(12, 16).BorderWidth(1, 1, 1, 3).BorderColor(ui.RGBA(255, 255, 255, .08)).Gradient(ui.RGBA(43, 38, 51, .9), ui.RGBA(30, 25, 40, .95), 145).Children(func() {
				ui.Text(c, p.text).Font(referenceMono()).FontSize(13.5).LineHeight(1.6).TextColor(ui.Hex("#E0D4F7")).Selectable().ContextMenu(func(menu *ui.Menu) {
					if menu.Item("复制代码").Chosen() {
						c.Services().WriteClipboard(p.text)
					}
				})
			})
			if collapsed {
				ui.Box(c).Absolute().Left(0).Right(0).Top(24).Bottom(0).LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: ui.RGBA(30, 25, 40, 0), At: 0}, {Color: ui.RGBA(30, 25, 40, .9), At: 1}}})
			}
		})
	})
}

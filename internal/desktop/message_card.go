package desktop

import (
	"net/url"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) embedCard(c *ui.Context, p sekaiPart) {
	source := safeResource(p.text, "files")
	if source == "" {
		ui.Text(c, p.raw)
		return
	}
	title := p.desc["title"]
	if title == "" {
		title = source
	}
	site := p.desc["domain"]
	if site == "" {
		u, _ := url.Parse(source)
		site = u.Hostname()
	}
	accent := a.theme.Accent
	if hexColorPattern.MatchString(p.desc["color"]) {
		accent = ui.Hex("#" + strings.TrimPrefix(p.desc["color"], "#"))
	}
	font := messageFontSize(c)
	siteInk, titleInk, descInk, arrowInk := ui.RGBA(136, 136, 136, .55), ui.Hex("#CBBDE2"), ui.Hex("#888888"), ui.RGBA(255, 255, 255, .2)
	if a.paletteName == "indigo" || a.paletteName == "plum-orchid" {
		siteInk, titleInk, descInk, arrowInk = a.theme.TextMuted, a.theme.Text, a.theme.TextMuted, a.theme.TextMuted
	}
	background := ui.Hex("#2F273F")
	if a.paletteName == "indigo" {
		background = ui.Hex("#242642")
	}
	if a.paletteName == "plum-orchid" {
		background = ui.Hex("#362B47")
	}
	card := ui.ButtonBase(c).Label("打开链接 "+title).MaxWidth(480).FillWidth().MinWidth(0).Margin(0, 0, 6, 0).Radius(a.radius(6)).Clip().Background(alpha(background, .9)).Transition(hoverMotion(200)).OnClick(func() { a.openLink(c, source) })
	if card.Hovered() {
		card.Background(alpha(a.theme.SurfaceHover, .85))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Width(4).Shrink(0).Background(accent)
			ui.Column(c).Grow(1).MinWidth(0).Padding(10, 12).Children(func() {
				ui.Text(c, strings.ToUpper(site)).FontSize(font*.75).LetterSpacing(.5).LineHeight(0).TextColor(siteInk).Margin(0, 0, 2, 0).SingleLine()
				ui.Text(c, title).FontSize(font*.95).FontWeight(600).LineHeight(0).TextColor(titleInk).Margin(0, 0, 4, 0).SingleLine()
				ui.Text(c, source).Font(referenceMono()).FontSize(font*.75).LineHeight(0).TextColor(ui.Hex("#666666")).Margin(2, 0, 0, 0).SingleLine()
				if p.desc["desc"] != "" {
					ui.Text(c, p.desc["desc"]).FontSize(font * .85).LineHeight(0).TextColor(descInk).MaxLines(2)
				}
			})
			ui.Box(c).Padding(0, 12).Center().Children(func() { ui.Text(c, "↗").FontSize(font * 1.2).FontWeight(300).TextColor(arrowInk) })
		})
	})
}

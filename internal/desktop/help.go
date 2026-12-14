package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type helpState struct {
	mounted, searching bool
	active, target     string
	open, saved        map[string]bool
	input              ui.Handle
	scroll             ui.ScrollState
}

func (a *desktop) initHelp() {
	if a.help.mounted {
		return
	}
	a.help = helpState{mounted: true, active: helpContent.Sections[0].ID, open: map[string]bool{}, saved: map[string]bool{}}
}

func (a *desktop) filterHelp() {
	searching := strings.TrimSpace(a.helpQuery) != ""
	if searching && !a.help.searching {
		a.help.saved = map[string]bool{}
		for id, open := range a.help.open {
			a.help.saved[id] = open
		}
	}
	if !searching && a.help.searching {
		a.help.open = a.help.saved
	}
	a.help.searching = searching
}

func (a *desktop) revealHelp(id string) {
	for _, ch := range helpContent.Sections {
		for _, e := range ch.Entries {
			if id != ch.ID && id != e.ID {
				continue
			}
			a.helpQuery = ""
			a.filterHelp()
			a.help.active = ch.ID
			if id == e.ID || len(ch.nodes) == 0 {
				a.help.open[e.ID] = true
				a.help.target = e.ID
			} else {
				a.help.target = ch.ID
			}
			return
		}
	}
}

// A layout-only marker gives the target the same 24px reveal offset as main.
func helpScrollTarget(c *ui.Context) {
	ui.Box(c).Absolute().Top(-24).Left(0).Size(1, 1).IgnoreInput(true).ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollStart, Animation: &ui.Smooth})
}

func (a *desktop) helpPanel(c *ui.Context) {
	a.initHelp()
	a.filterHelp()
	renderQuery := a.helpQuery
	words := strings.Fields(strings.ToLower(renderQuery))
	searching := len(words) > 0
	a.panelFrame(c, "help", "帮助", "help", func() {
		a.helpSearch(c, searching)
		chapters, count := helpContent.results(words)
		if searching {
			ui.Textf(c, "找到 %d 项相关内容", count).Role(ui.RoleStatus).FontSize(13).TextColor(a.theme.TextMuted).Margin(0, 0, 16, 0)
		}
		if count == 0 {
			a.toolEmpty(c, "没有找到相关内容，试试其他关键词。")
		}
		shownChapter := false

		for _, ch := range chapters {
			if !searching && a.help.active != ch.ID {
				continue
			}
			chapterTop := float32(4)
			if shownChapter {
				chapterTop += 28
			}
			shownChapter = true
			ui.Column(c.Key(ch.ID)).Margin(chapterTop, 0, 0, 0).Children(func() {
				h := ui.Text(c, ch.Title).FontSize(17).FontWeight(600).LineHeight(1.6).Margin(0, 0, 8, 0).TabStop(false)
				if a.help.target == ch.ID {
					h.Focus()
					helpScrollTarget(c)
					a.help.target = ""
				}
				if !searching && len(ch.nodes) > 0 {
					ui.Column(c).TextColor(a.theme.TextMuted).Margin(0, 0, 20, 0).Children(func() { a.helpProse(c, ch.nodes) })
				}
				for _, e := range ch.Entries {
					a.helpEntry(c, e, searching)
				}
			})
		}
		ui.Row(c).Wrap().GapX(24).GapY(8).Margin(24, 0, 0, 0).Children(func() {
			for _, link := range [][2]string{{"反馈问题", "#help-反馈问题"}, {"关于 Nightcord", "#help-关于-nightcord"}} {
				footer := a.helpLink(c, link[0], link[1]).MinHeight(44).FontSize(13).UnderlineOffset(4).TextColor(a.theme.TextMuted)
				if footer.Hovered() {
					footer.TextColor(a.theme.Text)
				}
			}
		})
		ui.Text(c, "桌面版说明：帮助正文沿用网页版；本地数据保存在本机。桌面退出后不接收推送，后台托盘运行时仍可提醒。官方媒体的离线能力取决于 embed／lite 版本。").FontSize(12).LineHeight(1.6).Wrap().TextColor(a.theme.TextMuted).Margin(16, 0, 0, 0)
	})
	a.helpRenderedQuery = renderQuery
}

func (a *desktop) helpSearch(c *ui.Context, searching bool) {
	ui.Text(c, "关于 Nightcord，你可能想知道的事。").FontSize(15).LineHeight(1.9).TextColor(a.theme.TextMuted).Margin(0, 0, 24, 0)
	ui.Box(c).FillWidth().Children(func() {
		a.toolInput(c, "help-query", "搜索帮助", "搜索帮助内容", &a.helpQuery).Bind(&a.help.input).FillWidth().MinWidth(0).Height(44).Padding(10, 96, 10, 14).Radius(a.radius(6)).Border(1, alpha(a.settingsLineColor(), .12)).AutoFocus()
		if a.helpQuery != "" {
			clear := a.toolFocus(ui.Button(c, "清除搜索")).Label("帮助清除搜索").Absolute().Right(4).Top(0).Height(44).Padding(0, 12).FontSize(12).Border(0, ui.Transparent).Background(ui.Transparent).OnClick(func() { a.helpQuery = ""; a.filterHelp(); a.help.input.Focus(c) })
			if clear.Hovered() {
				clear.Underline().UnderlineOffset(4)
			}
		}
	})
	ui.Row(c).Label("帮助主题").Wrap().Gap(a.mobileSize(8, 6)).Margin(a.mobileSize(24, 20), 0, a.mobileSize(28, 24), 0).Children(func() {
		for _, ch := range helpContent.Sections {
			selected := !searching && a.help.active == ch.ID
			b := a.toolButton(c, ch.Title).Label("帮助主题 "+ch.Title).MinHeight(44).Padding(9, a.mobileSize(14, 11)).Radius(a.radius(6)).FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Background(alpha(a.settingsLineColor(), .045)).Transition(hoverMotion(150)).Checked(selected).OnClick(func() { a.help.active = ch.ID; a.helpQuery = ""; a.filterHelp(); a.help.scroll.Y = 0 })
			if b.Hovered() {
				b.Background(alpha(a.settingsLineColor(), .09)).TextColor(a.theme.Text)
			}
			if selected {
				b.Background(a.colors.composer).Border(1, alpha(a.theme.Accent, .6)).TextColor(a.theme.Text)
			}
		}
	})
}

func (a *desktop) helpEntry(c *ui.Context, e helpArticle, searching bool) {
	ui.Column(c.Key(e.ID)).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.settingsLineColor(), .14)).Children(func() {
		open := a.help.open[e.ID]
		if searching && a.helpRenderedQuery != a.helpQuery {
			open = true
			a.help.open[e.ID] = true
		}
		b := a.toolFocus(ui.ButtonBase(c)).Label(e.Title).MinHeight(56).Padding(14, 40, 14, a.mobileSize(12, 4)).Radius(a.radius(4)).OnClick(func() { a.help.open[e.ID] = !a.help.open[e.ID] })
		if a.help.target == e.ID {
			b.Focus()
			helpScrollTarget(c)
			a.help.target = ""
		}
		if b.Hovered() {
			b.Background(alpha(a.settingsLineColor(), .045))
		}
		b.Children(func() {
			text := ui.Text(c, e.Title).FontSize(15).LineHeight(1.6).Wrap().FillWidth()
			if open {
				text.FontWeight(600)
			}
			icon := ui.Icon(c, icons["chevron-down"]).Size(12, 12).Absolute().Right(16).Top(22).TextColor(a.theme.TextMuted)
			if open {
				icon.Rotate(180)
			}
		})
		if open {
			ui.Column(c).Padding(4, a.mobileSize(12, 4), 22, a.mobileSize(12, 4)).Children(func() { a.helpProse(c, e.nodes) })
		}
	})
}

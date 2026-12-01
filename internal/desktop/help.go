package desktop

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
)

//go:embed assets/catalog/help.json
var helpCatalog []byte

type helpArticle struct {
	ID, Title, HTML string
	nodes           []*html.Node
	text            string
}
type helpChapter struct {
	ID, Title, HTML string
	Entries         []helpArticle
	nodes           []*html.Node
	text            string
}
type helpDocument struct {
	Reference, Title, Intro string
	Sections                []helpChapter
}

var helpContent = loadHelp()

func helpNodes(source string) []*html.Node {
	doc, err := html.Parse(strings.NewReader(source))
	if err != nil {
		panic(err)
	}
	var body *html.Node
	var find func(*html.Node)
	find = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "body" {
			body = n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(doc)
	var nodes []*html.Node
	for n := body.FirstChild; n != nil; n = n.NextSibling {
		nodes = append(nodes, n)
	}
	return nodes
}
func helpText(nodes []*html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return b.String()
}
func loadHelp() helpDocument {
	var doc helpDocument
	if err := json.Unmarshal(helpCatalog, &doc); err != nil {
		panic(err)
	}
	for i := range doc.Sections {
		ch := &doc.Sections[i]
		ch.nodes = helpNodes(ch.HTML)
		ch.text = strings.ToLower(ch.Title + "\n" + helpText(ch.nodes))
		if len(ch.Entries) == 0 {
			ch.Entries = []helpArticle{{ID: ch.ID + "-about", Title: "项目说明与法律条款", HTML: ch.HTML}}
			ch.nodes = nil
		}
		for j := range ch.Entries {
			e := &ch.Entries[j]
			e.nodes = helpNodes(e.HTML)
			e.text = strings.ToLower(e.Title + "\n" + helpText(e.nodes))
		}
	}
	return doc
}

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
func helpMatches(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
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
func (a *desktop) helpLink(c *ui.Context, label, target string) ui.Element {
	var link ui.Element
	if strings.HasPrefix(target, "#") {
		link = a.toolFocus(ui.Text(c, label)).Role(ui.RoleLink).TabStop(true).Cursor(ui.CursorPointer).OnClick(func() { a.revealHelp(strings.TrimPrefix(target, "#")) })
	} else {
		link = a.toolFocus(a.webLink(c, label, target))
	}
	link.Underline().UnderlineOffset(3.6).DecorationColor(alpha(a.settingsLineColor(), .45))
	if link.Hovered() {
		link.TextColor(a.theme.AccentHover).DecorationColor(a.theme.AccentHover)
	}
	return link
}

func (a *desktop) helpInline(c *ui.Context, n *html.Node) {
	if n.Type == html.TextNode {
		ui.Text(c, n.Data)
		return
	}
	if n.Data == "a" {
		for _, attr := range n.Attr {
			if attr.Key == "href" {
				a.helpLink(c, helpText([]*html.Node{n}), attr.Val)
				return
			}
		}
	}
	if n.Data == "code" {
		ui.RichText(c, ui.Span{Text: helpText([]*html.Node{n}), Font: "monospace", Size: 13.5, Background: a.colors.composer, Radius: 3, PaddingX: 5, PaddingY: 2})
		return
	}
	element := ui.RichText(c)
	switch n.Data {
	case "strong":
		element.FontWeight(600)
	case "em":
		element.Italic()
	case "small":
		element.FontSize(13).TextColor(a.theme.TextMuted)
	}
	element.Children(func() {
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			a.helpInline(c, child)
		}
	})
}
func (a *desktop) helpProse(c *ui.Context, nodes []*html.Node) {
	for index, n := range nodes {
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) == "" {
			continue
		}
		last := true
		for _, next := range nodes[index+1:] {
			if next.Type != html.TextNode || strings.TrimSpace(next.Data) != "" {
				last = false
				break
			}
		}
		bottom := float32(14)
		if last {
			bottom = 0
		}
		switch n.Data {
		case "ul", "ol":
			listBottom := float32(16)
			if last {
				listBottom = 0
			}
			ui.Column(c).FillWidth().Gap(8).Margin(0, 0, listBottom, 0).Children(func() {
				number := 1
				for li := n.FirstChild; li != nil; li = li.NextSibling {
					if li.Data != "li" {
						continue
					}
					mark := "•"
					if n.Data == "ol" {
						mark = fmt.Sprintf("%d.", number)
					}
					number++
					ui.Row(c).AlignItems(ui.Start).Gap(5).Children(func() {
						ui.Text(c, mark).Width(19.75).TextAlign(ui.End).FontSize(15).LineHeight(1.95).TextColor(a.theme.TextMuted)
						ui.RichText(c).Selectable().Grow(1).MinWidth(0).FontSize(15).LineHeight(1.95).Children(func() {
							for child := li.FirstChild; child != nil; child = child.NextSibling {
								a.helpInline(c, child)
							}
						})
					})
				}
			})
		case "table":
			var rows []*html.Node
			var visit func(*html.Node)
			visit = func(node *html.Node) {
				if node.Data == "tr" {
					rows = append(rows, node)
					return
				}
				for x := node.FirstChild; x != nil; x = x.NextSibling {
					visit(x)
				}
			}
			visit(n)
			ui.Column(c).Role(ui.RoleTable).FillWidth().Margin(20, 0, min(bottom, 1)*20, 0).Children(func() {
				for _, row := range rows {
					var cells []*html.Node
					for x := row.FirstChild; x != nil; x = x.NextSibling {
						if x.Data == "td" || x.Data == "th" {
							cells = append(cells, x)
						}
					}
					ui.Row(c).Role(ui.RoleRow).FillWidth().AlignItems(ui.Stretch).Children(func() {
						for i, cell := range cells {
							box := ui.Column(c).Role(ui.RoleCell).Label("帮助单元格 "+helpText([]*html.Node{cell})).Grow(7/float32(max(1, len(cells)-1))).Basis(0).MinWidth(0).Padding(a.mobileSize(12, 10), a.mobileSize(14, 8)).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.settingsLineColor(), .14))
							if i == 0 {
								// Flex bases include padding. Offset the first base so its
								// final border box is 30% of the table plus its padding,
								// matching main's content-box fixed table layout.
								padding := a.mobileSize(14, 8)
								base := (10 + padding + .3*2*padding*float32(len(cells)-1)) / .7
								box.Grow(3).Basis(base).Padding(a.mobileSize(12, 10), a.mobileSize(14, 8), a.mobileSize(12, 10), 10)
							}
							if cell.Data == "th" {
								box.Role(ui.RoleColumnHeader).Background(alpha(a.settingsLineColor(), .045)).FontWeight(500)
							}
							box.Children(func() {
								ui.RichText(c).Selectable().FillWidth().FontSize(14).LineHeight(1.8).Children(func() {
									for child := cell.FirstChild; child != nil; child = child.NextSibling {
										a.helpInline(c, child)
									}
								})
							})
						}
					})
				}
			})
		default:
			ui.RichText(c).Selectable().FillWidth().FontSize(15).LineHeight(1.95).Margin(0, 0, bottom, 0).Children(func() { a.helpInline(c, n) })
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
		count := 0
		for _, ch := range helpContent.Sections {
			for _, e := range ch.Entries {
				if helpMatches(ch.text, words) || helpMatches(e.text, words) {
					count++
				}
			}
		}
		if searching {
			ui.Textf(c, "找到 %d 项相关内容", count).Role(ui.RoleStatus).FontSize(13).TextColor(a.theme.TextMuted).Margin(0, 0, 16, 0)
		}
		if count == 0 {
			a.toolEmpty(c, "没有找到相关内容，试试其他关键词。")
		}
		shownChapter := false
		for _, ch := range helpContent.Sections {
			shown := []helpArticle{}
			for _, e := range ch.Entries {
				if !searching || helpMatches(ch.text, words) || helpMatches(e.text, words) {
					shown = append(shown, e)
				}
			}
			if len(shown) == 0 || !searching && a.help.active != ch.ID {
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
				for _, e := range shown {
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

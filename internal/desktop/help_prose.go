package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"golang.org/x/net/html"
)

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
	// Ignore trailing whitespace when assigning the last block's margin.
	for len(nodes) > 0 && helpWhitespace(nodes[len(nodes)-1]) {
		nodes = nodes[:len(nodes)-1]
	}
	for index, n := range nodes {
		if helpWhitespace(n) {
			continue
		}
		last := index == len(nodes)-1
		bottom := float32(14)
		if last {
			bottom = 0
		}
		switch n.Data {
		case "ul", "ol":

			a.helpList(c, n, last)
		case "table":
			a.helpTable(c, n, bottom)
		default:
			ui.RichText(c).Selectable().FillWidth().FontSize(15).LineHeight(1.95).Margin(0, 0, bottom, 0).Children(func() { a.helpInline(c, n) })
		}
	}
}

func helpWhitespace(n *html.Node) bool {
	return n.Type == html.TextNode && strings.TrimSpace(n.Data) == ""
}

func (a *desktop) helpList(c *ui.Context, n *html.Node, last bool) {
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
}

func (a *desktop) helpTable(c *ui.Context, n *html.Node, bottom float32) {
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
}

package desktop

import (
	_ "embed"
	"encoding/json"
	"strings"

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

func helpMatches(text string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

// Return chapter copies so filtering never modifies the embedded catalogue.
func (doc helpDocument) results(words []string) ([]helpChapter, int) {
	var shown []helpChapter
	count := 0
	for _, ch := range doc.Sections {
		if !helpMatches(ch.text, words) {
			entries := ch.Entries
			ch.Entries = nil
			for _, e := range entries {
				if helpMatches(e.text, words) {
					ch.Entries = append(ch.Entries, e)
				}
			}
		}
		if len(ch.Entries) > 0 {
			shown = append(shown, ch)
			count += len(ch.Entries)
		}
	}
	return shown, count
}

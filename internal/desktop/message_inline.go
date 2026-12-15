package desktop

import (
	"strings"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func (a *desktop) inlinePart(c *ui.Context, p sekaiPart, key string, depth int) {
	switch p.kind {
	case "reply":
		a.messageReply(c, p)
	case "stamp":
		a.inlineStamp(c, p)
	case "mention":
		a.inlineMention(c, p)
	case "format":
		revealKey := a.messageRevealKey(key + "|" + p.raw)
		text := p.text
		if text == "" && p.desc["color"] != "" {
			text = p.desc["color"]
		}
		var e ui.Element
		if descBool(p, "spoiler") {
			e = a.spoilerText(c, text, revealKey)
			if !a.revealed[revealKey] {
				return
			}
		} else {
			a.collectText(text)
			e = ui.Text(c, text)
		}
		if color := p.desc["color"]; color != "" {
			preserve := descBool(p, "preserve")
			value := formatTextColor(color, preserve)
			e.TextColor(value).TextShadow(0, 0, 5, alpha(value, .4))
			if preserve {
				e.FontWeight(600).Tooltip("TrueColor: #" + strings.TrimPrefix(color, "#"))
			}
		}
	case "":
		a.inlineMarkdown(c, p.text, key, depth)
	default:
		a.collectText(p.raw)
		ui.Text(c, p.raw)
	}
}
func (a *desktop) inlineMarkdown(c *ui.Context, text, key string, depth int) {
	if depth > 8 {
		a.collectText(text)
		ui.Text(c, text)
		return
	}
	for len(text) > 0 {
		// Match the web's supported inline markdown, keeping unknown syntax literal.
		at := len(text)
		mark := ""
		for _, candidate := range []string{"`", "**", "*", "~~", "||", "https://", "http://"} {
			if i := strings.Index(text, candidate); i >= 0 && i < at {
				at = i
				mark = candidate
			}
		}
		if at > 0 {
			a.inlinePlain(c, text[:at])
			text = text[at:]
			if len(text) == 0 {
				return
			}
		}
		if strings.HasPrefix(mark, "http") {
			end := strings.IndexFunc(text, func(r rune) bool { return r == ' ' || r == '\n' || r == '\r' || r == '\t' || r == '<' || r == '>' })
			if end < 0 {
				end = len(text)
			}
			href := text[:end]
			a.collectText(href)
			a.webLink(c, href, href).Label("打开网页 " + href).TextColor(a.theme.Accent)
			text = text[end:]
			continue
		}
		if mark == "" {
			a.inlinePlain(c, text)
			return
		}
		end := strings.Index(text[len(mark):], mark)
		if end < 0 {
			a.inlinePlain(c, mark)
			text = text[len(mark):]
			continue
		}
		inner := text[len(mark) : len(mark)+end]
		text = text[len(mark)*2+end:]
		switch mark {
		case "`":
			a.collectText(inner)
			ui.RichText(c, ui.Span{Text: inner, Font: referenceMono(), Size: messageFontSize(c) * .9, Color: ui.Hex("#F8C555"), Background: a.settingsPanelColor(), Radius: a.radius(3), PaddingX: 7, PaddingY: 3})
		case "||":
			a.inlinePart(c, sekaiPart{kind: "format", raw: "||" + inner + "||", text: inner, desc: map[string]string{"spoiler": "true"}}, key, depth+1)
		default:
			e := ui.RichText(c)
			if mark == "**" {
				e.FontWeight(700).TextColor(a.theme.Text)
			}
			if mark == "*" {
				e.Italic().TextColor(ui.Hex("#E0D4F7"))
				if a.paletteName == "indigo" || a.paletteName == "plum-orchid" {
					e.TextColor(a.theme.TextMuted)
				}
			}
			if mark == "~~" {
				e.Strikethrough().Opacity(.7)
			}
			e.Children(func() { a.inlineMarkdown(c, inner, key, depth+1) })
		}
	}
}
func (a *desktop) inlinePlain(c *ui.Context, text string) {
	r := a.renderMessageSized(text, messageFontSize(c), c)
	a.collectInline(r)
	if len(r.objects) == 0 {
		ui.Text(c, text)
		return
	}
	ui.RichText(c, r.spans...).DrawObjects(r.draw)
}

// Every Markdown text run shares inline object drawing and source selection,
// including runs before/after blockquotes and text inside a quote.
func (a *desktop) richMessageLine(c *ui.Context, body func()) {
	r := renderedMessage{objects: map[int]inlineImage{}}
	outer := ui.Column(c).FillWidth().MinWidth(0).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
		var texts []string
		for _, part := range parts {
			texts = append(texts, r.selectedText(part.Start, part.End))
		}
		return transfer.TextData(strings.Join(texts, "\n"))
	})
	r.maxWidth = max(float32(1), outer.Bounds().W)
	outer.DrawOver(func(_ *ui.Painter, box ui.Rect) {
		// Only measured, visible runs request another frame. Off-screen list
		// rows may keep zero bounds and must not continuously invalidate.
		if box.W > 0 && box.W != r.maxWidth {
			c.Invalidate()
		}
	})
	outer.Children(func() {
		ui.RichText(c).FontSize(messageFontSize(c)).LineHeight(1.6).Children(func() {
			previous := a.inlineRender
			a.inlineRender = &r
			defer func() { a.inlineRender = previous }()
			body()
		}).DrawObjects(r.draw)
	})
}

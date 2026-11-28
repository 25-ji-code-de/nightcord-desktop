package desktop

import (
	"fmt"
	"github.com/egoist/mygo/transfer"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
var hexColorPattern = regexp.MustCompile(`^#?(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

func safeResource(raw, kind string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "" {
		if (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil {
			return raw
		}
		return ""
	}
	clean := strings.TrimPrefix(raw, "/")
	if uuidPattern.MatchString(clean) {
		folder := "files"
		if kind == "image" {
			folder = "images"
		}
		if kind == "stamp" {
			folder = "stickers"
		}
		return "https://r2.nightcord.de5.net/" + folder + "/" + clean
	}
	if clean == "" || strings.Contains(clean, "..") || strings.ContainsAny(clean, "\\?#") {
		return ""
	}
	return "https://r2.nightcord.de5.net/" + clean
}

var stampNumber = regexp.MustCompile(`(?i)^(?:stamp[_-]?)?(\d+)$`)

func stampResource(p sekaiPart) string {
	if descBool(p, "custom") {
		return safeResource(p.text, "stamp")
	}
	name := strings.TrimSpace(p.text)
	if name == "" {
		return ""
	}
	if descBool(p, "library") {
		category, filename, ok := strings.Cut(name, "_")
		if ok {
			return "https://sticker.nightcord.de5.net/stickers/" + encodeURIComponent(strings.ToLower(category)) + "/" + encodeURIComponent(filename) + ".png"
		}
	}
	if m := stampNumber.FindStringSubmatch(name); m != nil {
		name = "stamp" + m[1]
	}
	return "https://sticker.nightcord.de5.net/stickers/" + url.PathEscape(strings.ToLower(name)) + ".png"
}
func descBool(p sekaiPart, key string) bool {
	switch strings.ToLower(p.desc[key]) {
	case "true", "1", "yes":
		return true
	}
	return false
}

func formatTextColor(raw string, preserve bool) ui.Color {
	hex := strings.TrimPrefix(raw, "#")
	if (len(hex) != 3 && len(hex) != 6) || !hexColorPattern.MatchString(hex) {
		return ui.Hex("#FFFFFF")
	}
	c := ui.Hex("#" + hex)
	// Keep the reference renderer's channel-weighted brightness calculation.
	if !preserve && (.2126*float64(c.R)+.7152*float64(c.G)+.0722*float64(c.B))/255 < .45 {
		lighten := func(v uint8) uint8 { return uint8(math.Round(float64(v) + (255-float64(v))*.6)) }
		c.R, c.G, c.B = lighten(c.R), lighten(c.G), lighten(c.B)
	}
	return c
}

func imageBox(desc map[string]string) (float32, float32) {
	iw, _ := strconv.ParseFloat(desc["w"], 32)
	ih, _ := strconv.ParseFloat(desc["h"], 32)
	return boundedImageBox(iw, ih)
}

func boundedImageBox(iw, ih float64) (float32, float32) {
	if iw <= 0 || ih <= 0 || math.IsNaN(iw) || math.IsNaN(ih) || math.IsInf(iw, 0) || math.IsInf(ih, 0) {
		return 400, 225
	}
	maxWidth := float64(200)
	if iw > 400 {
		maxWidth = 400
	}
	w := min(iw, maxWidth)
	h := w * ih / iw
	if h > 400 {
		h = 400
		w = h * iw / ih
	}
	return float32(max(1, math.Round(w))), float32(max(1, math.Round(h)))
}
func (a *desktop) messageBody(c *ui.Context, body string) {
	parts := sekaiParts(body)
	if len(parts) == 1 && parts[0].kind == "stamp" {
		a.stickerBlock(c, parts[0])
		return
	}
	if a.mediaParagraph(c, body, parts) {
		return
	}
	if !strings.Contains(body, "<$SEKAI:") && !strings.ContainsAny(body, "*`~|[") && !strings.Contains(body, "http") && !strings.HasPrefix(body, "> ") && !strings.Contains(body, "\n> ") {
		a.plainMessageBody(c, body)
		return
	}
	ui.Column(c).MinWidth(0).Children(func() {
		var inline []sekaiPart
		flush := func() {
			if n := len(inline); n > 0 && inline[n-1].kind == "" {
				inline[n-1].text = strings.TrimSuffix(inline[n-1].text, "\n")
				if inline[n-1].text == "" {
					inline = inline[:n-1]
				}
			}
			if len(inline) == 0 {
				return
			}
			a.richMessageLine(c, func() {
				for i, p := range inline {
					a.inlinePart(c.Key(i), p, body, 0)
				}
			})
			inline = nil
		}
		for i, p := range parts {
			if p.kind == "" && (strings.HasPrefix(p.text, "> ") || strings.Contains(p.text, "\n> ")) {
				flush()
				a.quotedText(c.Key(i), p.text, body)
				continue
			}
			switch p.kind {
			case "image", "files", "reply", "embed", "code":
				flush()
				a.messageBlock(c.Key(i), p, body)
			default:
				inline = append(inline, p)
			}
		}
		flush()
	})
}
func (a *desktop) inlinePart(c *ui.Context, p sekaiPart, key string, depth int) {
	switch p.kind {
	case "stamp":
		r := a.stickerInline(c, p)
		a.collectInline(r)
		ui.RichText(c, r.spans...).Label(p.raw).Tooltip(p.text).DrawObjects(r.draw)
	case "mention":
		a.collectText(mentionDisplay(p))
		link := ui.Link(c, mentionDisplay(p), "").Label("提及 " + p.text).TextColor(a.theme.Accent).TextBackground(alpha(a.theme.Accent, .2)).Radius(a.radius(3))
		switch strings.ToLower(p.desc["type"]) {
		case "ai":
			link.TextColor(ui.Hex("#FFB48A")).TextBackground(ui.RGBA(255, 85, 0, .22))
		case "all":
			link.TextColor(ui.Hex("#FECACA")).TextBackground(ui.RGBA(239, 68, 68, .25)).FontWeight(700)
		case "role":
			link.TextColor(ui.Hex("#BAE6FD")).TextBackground(ui.RGBA(56, 189, 248, .22))
		}
		scope := a.messageScope
		link.OnClick(func() { a.messageMention(c, p, scope) })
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
func (a *desktop) messageBlock(c *ui.Context, p sekaiPart, key string) {
	switch p.kind {
	case "reply":
		id, err := strconv.Atoi(p.text)
		if err != nil || id <= 0 {
			ui.Text(c, p.raw)
			return
		}
		if a.messageScope != nil {
			a.privateQuote(c, int64(id), a.managedMessages(), a.managedMemberName, &a.managedChat.list, true)
			return
		}
		preview := "回复消息"
		found := false
		for _, m := range a.messages {
			if m.id == id {
				preview = m.author.name + ": " + readableMessage(m.body)
				found = true
				break
			}
		}
		ui.Button(c, "↪ "+preview).Label("查看回复 "+p.text).AlignSelf(ui.Start).MaxWidthPercent(100).FontSize(12).TextColor(a.theme.TextMuted).Background(alpha(a.colors.navigation, .25)).Border(0, ui.Transparent).Disabled(!found).OnClick(func() { a.jumpTo(id) })
	case "stamp":
		a.stickerBlock(c, p)
	case "image":
		source := safeResource(p.text, p.kind)
		if source == "" {
			ui.Text(c, p.raw)
			return
		}
		revealKey := a.messageRevealKey(key + "|" + p.raw)
		if descBool(p, "spoiler") && !a.revealed[revealKey] {
			ui.Button(c, "点击显示图片").Size(260, 146).OnClick(func() { a.revealed[revealKey] = true })
			return
		}
		a.imageMessage(c, source, p)
	case "embed":
		a.embedCard(c, p)
	case "files":
		a.fileCard(c, p)
	case "code":
		a.codeBlock(c, p, key)
	}
}
func (a *desktop) replyTo(m message, c *ui.Context) {
	a.goChat(false)
	a.insertDraft(fmt.Sprintf("<$SEKAI:Reply::%d> ", m.id), c)
}

// Every Markdown text run shares inline object drawing and source selection,
// including runs before/after blockquotes and text inside a quote.
func (a *desktop) richMessageLine(c *ui.Context, body func()) {
	r := renderedMessage{objects: map[int]inlineImage{}}
	ui.Column(c).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
		var texts []string
		for _, part := range parts {
			texts = append(texts, r.selectedText(part.Start, part.End))
		}
		return transfer.TextData(strings.Join(texts, "\n"))
	}).Children(func() {
		ui.RichText(c).FontSize(messageFontSize(c)).LineHeight(1.6).Children(func() {
			previous := a.inlineRender
			a.inlineRender = &r
			defer func() { a.inlineRender = previous }()
			body()
		}).DrawObjects(r.draw)
	})
}

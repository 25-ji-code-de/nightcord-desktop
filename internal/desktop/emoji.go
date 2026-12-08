package desktop

import (
	_ "embed"
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
)

// Catalog from Nightcord's emoji-data.js and emoji-unicode-data.js (AGPL-3.0).
// Artwork is bundled from the official CDN; unknown resources fall back to netimage.
//
//go:embed assets/catalog/emoji.json
var emojiCatalog []byte

type emoji struct {
	Name                            string `json:"name"`
	Category                        string `json:"category"`
	Unicode                         string `json:"unicode"`
	name, unicode, description, url string
}

var emojis = loadEmoji()
var emojiNames, emojiUnicode = indexEmoji()

func loadEmoji() []emoji {
	var entries []emoji
	if err := json.Unmarshal(emojiCatalog, &entries); err != nil {
		panic(err)
	}
	for i := range entries {
		e := &entries[i]
		e.name, e.unicode, e.description = e.Name, e.Unicode, e.Category
		e.url = "https://emojis.nightcord.de5.net/" + encodeURIComponent(e.Category) + "/" + encodeURIComponent(e.Name) + ".png"
	}
	return entries
}

func indexEmoji() (map[string]*emoji, map[string]*emoji) {
	names, unicode := map[string]*emoji{}, map[string]*emoji{}
	for i := range emojis {
		e := &emojis[i]
		names[strings.ToLower(e.name)] = e
		if e.unicode != "" {
			unicode[strings.ReplaceAll(e.unicode, "\ufe0f", "")] = e
		}
	}
	return names, unicode
}

type inlineDecoration struct{ paint func(*ui.Painter, ui.Rect) }
type inlineImage struct {
	decoration *inlineDecoration
	url        string
	source     ui.ImageSource
	inset      float32
	media      *imageMedia
	visibility *textStickerVisibility
	frame      uint64
}

type renderedMessage struct {
	maxWidth  float32 // available width for atomic inline controls
	spans     []ui.Span
	objects   map[int]inlineImage
	originals []string // one source fragment for every displayed rune
}

func (a *desktop) renderMessage(body string, context ...*ui.Context) renderedMessage {
	return a.renderMessageSized(body, 15, context...)
}

func (a *desktop) renderMessageSized(body string, fontSize float32, context ...*ui.Context) renderedMessage {
	r := renderedMessage{objects: make(map[int]inlineImage)}
	var plain strings.Builder
	flush := func() {
		if plain.Len() > 0 {
			r.spans = append(r.spans, ui.Span{Text: plain.String()})
			plain.Reset()
		}
	}
	// Match complete graphemes so unknown ZWJ/skin-tone sequences stay intact.
	var seg segmenter.Segmenter
	_ = seg.InitWithString(body)
	graphemes := map[int]int{}
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		graphemes[g.OffsetInBytes] = g.LengthInBytes
	}
	for i := 0; i < len(body); {
		var e *emoji
		n := 0
		if body[i] == ':' {
			if end := strings.IndexByte(body[i+1:], ':'); end >= 0 {
				n = end + 2
				e = emojiNames[strings.ToLower(body[i+1:i+n-1])]
			}
		}
		if e == nil {
			n = graphemes[i]
			if n > 0 {
				e = emojiUnicode[strings.ReplaceAll(body[i:i+n], "\ufe0f", "")]
			}
		}
		if e != nil {
			obj := inlineImage{url: e.url, inset: .04 * fontSize}
			var err error
			if len(context) > 0 {
				obj.source, err = a.localOrNetworkImage(context[0], e.url, 128)
			}
			if err == nil {
				flush()
				r.objects[len(r.originals)] = obj
				r.spans = append(r.spans, ui.Span{Text: "\ufffc", ObjectWidth: 1.455 * fontSize, ObjectHeight: 1.075 * fontSize, ObjectDescent: .3 * fontSize})
				r.originals = append(r.originals, body[i:i+n])
				i += n
				continue
			}
		}
		ch, size := utf8.DecodeRuneInString(body[i:])
		plain.WriteRune(ch)
		r.originals = append(r.originals, body[i:i+size])
		i += size
	}
	flush()
	return r
}

func encodeURIComponent(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

func (r renderedMessage) draw(p *ui.Painter, at int, rect ui.Rect) {
	if obj, ok := r.objects[at]; ok && obj.decoration != nil {
		obj.decoration.paint(p, rect)
	} else if ok && obj.source != nil {
		if v := obj.visibility; v != nil {
			if v.frame+1 < obj.frame || v.frame == 0 {
				p.After(time.Millisecond)
			}
			v.frame = obj.frame
		}
		rect.X += obj.inset
		rect.W -= 2 * obj.inset
		p.Image(obj.source, rect, ui.Contain)
	}
}

func (r renderedMessage) selectedText(start, end int) string {
	start = max(0, min(start, len(r.originals)))
	end = max(start, min(end, len(r.originals)))
	return strings.Join(r.originals[start:end], "")
}

func (a *desktop) collectInline(r renderedMessage) {
	if a.inlineRender == nil {
		return
	}
	for at, obj := range r.objects {
		a.inlineRender.objects[len(a.inlineRender.originals)+at] = obj
	}
	a.inlineRender.originals = append(a.inlineRender.originals, r.originals...)
}

func (a *desktop) collectText(text string) {
	if a.inlineRender == nil {
		return
	}
	for _, r := range text {
		a.inlineRender.originals = append(a.inlineRender.originals, string(r))
	}
}

func (a *desktop) plainMessageBody(c *ui.Context, body string) {
	r := a.renderMessageSized(body, messageFontSize(c), c)
	ui.Column(c).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
		texts := make([]string, 0, len(parts))
		for _, part := range parts {
			texts = append(texts, r.selectedText(part.Start, part.End))
		}
		return transfer.TextData(strings.Join(texts, "\n"))
	}).Children(func() {
		ui.RichText(c, r.spans...).Label(body).FontSize(messageFontSize(c)).LineHeight(1.6).DrawObjects(r.draw)
	})
}

func (a *desktop) emojiImage(c *ui.Context, e *emoji, size float32) {
	src, err := a.localOrNetworkImage(c, e.url, 128)
	if err != nil {
		ui.Text(c, e.unicode).FontSize(size).Size(size, size)
		return
	}
	if src == nil {
		ui.Box(c).Size(size, size)
		return
	}
	ui.Image(c, src).Size(size, size).Fit(ui.Contain)
}

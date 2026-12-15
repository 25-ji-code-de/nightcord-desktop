package desktop

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func descBool(p sekaiPart, key string) bool {
	switch strings.ToLower(p.desc[key]) {
	case "true", "1", "yes":
		return true
	}
	return false
}

var hexColorPattern = regexp.MustCompile(`^#?(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)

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
			case "image", "files", "embed", "code":
				flush()
				a.messageBlock(c.Key(i), p, body)
			default:
				inline = append(inline, p)
			}
		}
		flush()
	})
}
func (a *desktop) messageBlock(c *ui.Context, p sekaiPart, key string) {
	switch p.kind {
	case "reply":
		a.messageReply(c, p)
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

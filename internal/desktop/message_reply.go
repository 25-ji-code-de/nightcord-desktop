package desktop

import (
	"fmt"
	"github.com/go-text/typesetting/segmenter"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

var replyChipIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="currentColor"><path d="M10 9V5l-7 7 7 7v-4.1c5 0 8.5 1.6 11 5.1-1-5-4-10-11-11z"/></svg>`))

func (a *desktop) publicReplyPreview(id int) (string, bool) {
	for _, m := range a.messages {
		if m.id == id {
			return replyCaption(m.author.name, m.body), true
		}
	}
	return "回复消息", false
}

func (a *desktop) managedReplyPreview(seq int64) (string, bool) {
	for _, m := range a.managedChat.messages {
		if m.Seq == seq {
			body := m.Text
			if m.Kind == "sticker" {
				body = ""
			}
			return replyCaption(m.Sender.DisplayName, body), true
		}
	}
	return "回复消息", false
}

// The browser's chip is atomic within the surrounding text flow. A rich-text
// object retains that behavior and selection boundaries without a separate
// full-width row or a text-only hit target.
func (a *desktop) replyChip(c *ui.Context, key, preview string, action func()) {
	if a.inlineRender == nil {
		a.richMessageLine(c, func() { a.replyChip(c, key, preview, action) })
		return
	}
	link := ui.Text(c, "").Label(key).Tooltip(preview).Role(ui.RoleButton).TabStop(true).Cursor(ui.CursorPointer).OnClick(action).FocusRing(false)
	bg, ink, border := ui.RGBA(40, 35, 50, .4), ui.Hex("#B8B8BD"), ui.Hex("#7C6FAC")
	hoverBG, hoverInk, hoverBorder := ui.RGBA(65, 55, 90, .5), ui.Hex("#EEEEEE"), ui.Hex("#9D8EC4")
	if a.paletteName == "indigo" || a.paletteName == "plum-orchid" {
		bg, ink, border = alpha(a.settingsPanelColor(), .5), a.theme.TextMuted, a.theme.AccentPressed
		hoverBG, hoverInk, hoverBorder = a.theme.SurfaceHover, a.theme.Text, a.theme.Accent
	}
	accent := alpha(ui.Hex("#7C6FAC"), .8)
	if link.Hovered() {
		bg, ink, border, accent = hoverBG, hoverInk, hoverBorder, ui.Hex("#9D8EC4")
	}
	motion := ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1)}
	bg = link.AnimateColor("background", bg, motion)
	ink = link.AnimateColor("ink", ink, motion)
	border = link.AnimateColor("border", border, motion)
	font := ui.Font{Family: a.theme.Font, Size: messageFontSize(c) * .85, Weight: 500, LineHeight: 1.6}
	maxText := max(float32(1), a.inlineRender.maxWidth-41) // border/padding/icon/gap and right margin
	cache := ui.Local(link, "layout", func() replyChipLayout { return replyChipLayout{} })
	if cache.layout == nil || cache.preview != preview || cache.font != font || cache.width != maxText {
		*cache = replyChipLayout{preview: preview, font: font, width: maxText, layout: shapeReplyPreview(preview, font, maxText)}
	}
	tw, th := cache.layout.Size()
	baseline := cache.layout.Lines()[0].Baseline
	r := renderedMessage{originals: []string{""}, objects: map[int]inlineImage{}}
	r.spans = []ui.Span{{Text: "\ufffc", ObjectWidth: min(tw, maxText) + 41, ObjectHeight: baseline + 3, ObjectDescent: th - baseline + 5}}
	r.objects[0] = inlineImage{decoration: &inlineDecoration{paint: func(p *ui.Painter, box ui.Rect) {
		box.W -= 4
		box.H -= 2
		radius := a.radius(4)
		p.Fill(box, bg, radius)
		p.Clip(box, radius, func() {
			p.Fill(ui.Rect{X: box.X, Y: box.Y, W: 3, H: box.H}, border, 0)
			p.Icon(replyChipIcon, ui.Rect{X: box.X + 9, Y: box.Y + (box.H-12)/2, W: 12, H: 12}, accent)
			p.TextLayout(cache.layout, box.X+29, box.Y+3, ink)
		})
		if link.FocusVisible() {
			p.Stroke(ui.Rect{X: box.X - 4, Y: box.Y - 4, W: box.W + 8, H: box.H + 8}, ui.Hex("#D1C1F2"), radius+4, 2)
		}
	}}}
	a.collectInline(r)
	link.Children(func() { ui.RichText(c, r.spans...).Label(preview).DrawObjects(r.draw) })
}

type replyChipLayout struct {
	preview string
	font    ui.Font
	width   float32
	layout  *ui.TextLayout
}

var replyCollapsedSpace = regexp.MustCompile(`[ \t\r\n\f]+`)

func shapeReplyPreview(preview string, font ui.Font, width float32) *ui.TextLayout {
	text := strings.Trim(replyCollapsedSpace.ReplaceAllString(preview, " "), " ")
	layout := ui.ShapeText(text, font, 0)
	w, _ := layout.Size()
	if w <= width {
		return layout
	}
	// Cut only at grapheme boundaries, preserving emoji/combining sequences.
	var seg segmenter.Segmenter
	_ = seg.InitWithString(text)
	ends := []int{0}
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		ends = append(ends, g.OffsetInBytes+g.LengthInBytes)
	}
	lo, hi := 0, len(ends)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		candidate := ui.ShapeText(text[:ends[mid]]+"…", font, 0)
		w, _ := candidate.Size()
		if w <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return ui.ShapeText(text[:ends[lo]]+"…", font, 0)
}

func (a *desktop) messageReply(c *ui.Context, p sekaiPart) {
	id, err := strconv.Atoi(strings.TrimSpace(p.text))
	if err != nil || id <= 0 {
		a.collectText(p.raw)
		ui.Text(c, p.raw)
		return
	}
	scope := a.messageScope
	publicRoom, publicScope := a.roomName, a.alertScopeFor("chat", a.roomName)
	preview, found := a.publicReplyPreview(id)
	key := fmt.Sprintf("查看回复 %d", id)
	if scope != nil {
		preview, found = a.managedReplyPreview(int64(id))
		key = fmt.Sprintf("引用消息 %d", id)
	}
	// Legacy v1 carries its own preview; v2 derives it from this room's history.
	if strings.HasPrefix(p.raw, "[re:") {
		preview = p.desc["preview"]
		if preview == "" {
			preview = "回复"
		}
	}
	a.replyChip(c, key, preview, func() {
		if !scope.valid(a) {
			return
		}
		if scope != nil {
			a.locatePrivateMessage(int64(id), true)
		} else if found && a.managedChat.auth == nil && a.roomName == publicRoom && a.alertScopeFor("chat", a.roomName) == publicScope {
			a.jumpTo(id)
		}
	})
}

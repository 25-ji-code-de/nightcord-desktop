package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func mentionKind(p sekaiPart) string {
	kind := strings.ToLower(p.desc["type"])
	if kind == "" {
		kind = "user"
	}
	return kind
}
func mentionInteractive(p sekaiPart) bool {
	switch mentionKind(p) {
	case "user":
		return p.text != ""
	case "ai":
		for _, persona := range aiPersonas {
			if persona.id == p.text {
				return true
			}
		}
	}
	return false
}
func (a *desktop) inlineMention(c *ui.Context, p sekaiPart) {
	text, kind := mentionDisplay(p), mentionKind(p)
	title := "Mention: " + strings.TrimPrefix(text, "@")
	if kind == "ai" {
		title = "AI: " + strings.TrimPrefix(text, "@")
	}
	label := ui.Text(c, "").Label("提及 " + p.text).Tooltip(title)
	scope := a.messageScope
	publicRoom, publicOwner := a.roomName, a.alertScopeFor("chat", a.roomName)
	if mentionInteractive(p) {
		label.Role(ui.RoleButton).TabStop(true).Cursor(ui.CursorPointer).FocusRing(false).OnClick(func() {
			if scope == nil && (a.managedChat.auth != nil || a.roomName != publicRoom || a.alertScopeFor("chat", a.roomName) != publicOwner) {
				return
			}
			a.messageMention(c, p, scope)
		})
	}
	bg, ink := alpha(a.theme.Accent, .28), ui.Hex("#EEE8FF")
	hoverBG := alpha(a.theme.Accent, .45)
	weight := 600
	switch kind {
	case "ai":
		bg, ink, hoverBG = ui.RGBA(255, 85, 0, .22), ui.Hex("#FFB48A"), ui.RGBA(255, 85, 0, .4)
	case "all":
		bg, ink, hoverBG = ui.RGBA(239, 68, 68, .25), ui.Hex("#FECACA"), ui.RGBA(239, 68, 68, .4)
		weight = 700
	case "role":
		bg, ink = ui.RGBA(56, 189, 248, .22), ui.Hex("#BAE6FD")
	}
	if label.Hovered() || label.Focused() {
		bg, ink = hoverBG, ui.Hex("#FFFFFF")
	}
	motion := ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.25, .1, .25, 1)}
	bg, ink = label.AnimateColor("mention-background", bg, motion), label.AnimateColor("mention-ink", ink, motion)
	font := ui.Font{Family: a.theme.Font, Size: messageFontSize(c) * .95, Weight: weight, LineHeight: 1.6}
	width := float32(1000)
	if a.inlineRender != nil {
		width = max(float32(1), a.inlineRender.maxWidth-14)
	}
	cache := ui.Local(label, "layout", func() replyChipLayout { return replyChipLayout{} })
	if cache.layout == nil || cache.preview != text || cache.font != font || cache.width != width {
		*cache = replyChipLayout{preview: text, font: font, width: width, layout: shapeReplyPreview(text, font, width)}
	}
	tw, th := cache.layout.Size()
	baseline := cache.layout.Lines()[0].Baseline
	r := renderedMessage{originals: []string{text}, objects: map[int]inlineImage{}}
	r.spans = []ui.Span{{Text: "\ufffc", ObjectWidth: min(tw, width) + 14, ObjectHeight: baseline, ObjectDescent: th - baseline}}
	r.objects[0] = inlineImage{decoration: &inlineDecoration{paint: func(painter *ui.Painter, box ui.Rect) {
		box.X++
		box.W -= 2
		painter.Fill(box, bg, a.radius(4))
		painter.Clip(box, a.radius(4), func() { painter.TextLayout(cache.layout, box.X+6, box.Y, ink) })
		if label.FocusVisible() {
			painter.Stroke(ui.Rect{X: box.X - 3, Y: box.Y - 3, W: box.W + 6, H: box.H + 6}, ink, a.radius(7), 2)
		}
	}}}
	a.collectInline(r)
	label.Children(func() { ui.RichText(c, r.spans...).Label(text).DrawObjects(r.draw) })
}

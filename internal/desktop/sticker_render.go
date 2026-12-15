package desktop

import (
	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
)

func stickerSize(src ui.ImageSource, single, library bool) (w, h float32) {
	iw, ih := ui.ImageSize(src)
	if iw <= 0 || ih <= 0 {
		if single {
			return 120, 120
		}
		return 60, 60
	}
	if single && !library {
		scale := min(float32(1), 120/iw, 120/ih)
		return iw * scale, ih * scale
	}
	h = 60
	if single {
		h = 120
	}
	w = h * iw / ih
	if library && w > 180 {
		w = 120
		h = w * ih / iw
	}
	return
}

// Main uses different responsive breakpoints for legacy library and SEKAI stamps.
func textStickerSize(c *ui.Context, src ui.ImageSource, single, library bool) (w, h float32) {
	width, _ := c.Size()
	limit := float32(600)
	if library {
		limit = 480
	}
	h = 60
	if width <= limit {
		h = 48
	}
	singleSize := float32(120)
	if width <= 480 {
		singleSize = 80
	}
	if single {
		h = singleSize
	}
	iw, ih := ui.ImageSize(src)
	if iw <= 0 || ih <= 0 {
		return h, h
	}
	w = h * iw / ih
	if library && w > 180 {
		w = singleSize
		h = w * ih / iw
	}
	return
}

func (a *desktop) stickerInline(c *ui.Context, p sekaiPart) renderedMessage {
	source := stampResource(p)
	preview := source
	if descBool(p, "custom") {
		preview = mediaurl.Preview(source, 480)
	}
	entry := a.loadImageMedia(c, preview, false)
	src, err := entry.poster, entry.err
	if source == "" || err != nil {
		return a.renderMessageSized(p.raw, messageFontSize(c), c)
	}
	w, h := textStickerSize(c, src, false, descBool(p, "library"))
	inset := float32(4)
	if descBool(p, "library") {
		inset = 0
	}
	return renderedMessage{
		spans:   []ui.Span{{Text: "\ufffc", ObjectWidth: w + inset*2, ObjectHeight: h/2 + 4, ObjectDescent: h/2 - 4}},
		objects: map[int]inlineImage{0: {url: preview, source: src, inset: inset, media: entry}}, originals: []string{p.raw},
	}
}

func (a *desktop) stickerBlock(c *ui.Context, p sekaiPart) {
	scope := a.messageScope
	source := stampResource(p)
	preview := source
	if descBool(p, "custom") {
		preview = mediaurl.Preview(source, 480)
	}
	entry := a.loadImageMedia(c, preview, false)
	src, err := entry.poster, entry.err
	if source == "" || err != nil {
		ui.Text(c, p.raw).FontSize(15).TextColor(a.theme.TextMuted).Italic().Selectable()
		return
	}
	w, h := stickerSize(src, true, descBool(p, "library"))
	box := ui.ButtonBase(c).Label(p.raw).Tooltip("查看贴纸 · "+p.text).Size(w, h).AlignSelf(ui.Start).Margin(0, 0, 4, 0).Radius(a.radius(4)).
		Transition(ui.ElementTransition{Duration: 200 * time.Millisecond})
	trigger := ui.Local(box, "viewer-focus", func() ui.Handle { return ui.Handle{} })
	if descBool(p, "custom") {
		box.Label("预览自定义表情").Tooltip("Custom Sticker")
	}
	box.Bind(trigger).OnClick(func() {
		a.openMessageImage(scope, source, *trigger)
		if descBool(p, "custom") && scope.valid(a) {
			a.imageView.media.filename = "自定义表情"
		}
	})
	if box.Hovered() {
		box.Scale(1.02, 1.02)
	}
	if descBool(p, "library") {
		box.Margin(0)
	}
	automatic := a.autoImageAnimation(c, box, preview, entry, false)
	box.Children(func() {
		if automatic != nil && automatic.animation.player != nil {
			ui.Video(c, automatic.animation.player).Label("消息中的动态贴纸").Fill().Fit(ui.Contain)
		} else if src == nil {
			ui.Box(c).Fill().Background(a.colors.navigation)
		} else {
			ui.Image(c, src).Fill().Fit(ui.Contain)
		}
	})
}

func (a *desktop) mediaParagraph(c *ui.Context, body string, parts []sekaiPart) bool {
	sticker := false
	for _, p := range parts {
		if p.kind == "stamp" {
			if descBool(p, "custom") {
				return false
			}
			sticker = true
			continue
		}
		if p.kind != "" || strings.ContainsAny(p.text, "*`~|") || strings.Contains(p.text, "http") || strings.Contains(p.text, "> ") {
			return false
		}
	}
	if !sticker {
		return false
	}
	r := renderedMessage{objects: map[int]inlineImage{}}
	for _, p := range parts {
		var piece renderedMessage
		if p.kind == "stamp" {
			piece = a.stickerInline(c, p)
		} else {
			piece = a.renderMessageSized(p.text, messageFontSize(c), c)
		}
		for at, obj := range piece.objects {
			r.objects[len(r.originals)+at] = obj
		}
		r.originals = append(r.originals, piece.originals...)
		r.spans = append(r.spans, piece.spans...)
	}
	ui.Column(c).Selectable().CopyData(func(parts []ui.SelectedText) transfer.Data {
		var texts []string
		for _, part := range parts {
			texts = append(texts, r.selectedText(part.Start, part.End))
		}
		return transfer.TextData(strings.Join(texts, "\n"))
	}).Children(func() {
		element := ui.RichText(c, r.spans...).Label(body).FontSize(messageFontSize(c)).LineHeight(1.6)
		a.animateTextStickers(c, element, &r)
		element.DrawObjects(r.draw)
	})
	return true
}

// Inline custom stamps participate in the same selectable text run while
// exposing a real keyboard action, rather than a separately laid-out button.
func (a *desktop) inlineStamp(c *ui.Context, p sekaiPart) {
	r := a.stickerInline(c, p)
	element := ui.RichText(c, r.spans...).Label(p.raw).Tooltip(p.text)
	a.animateTextStickers(c, element, &r)
	a.collectInline(r)
	element.DrawObjects(r.draw)
	if !descBool(p, "custom") || len(r.objects) == 0 {
		return
	}
	scope, source := a.messageScope, stampResource(p)
	trigger := ui.Local(element, "viewer-focus", func() ui.Handle { return ui.Handle{} })
	element.Bind(trigger).Label("预览自定义表情").Tooltip("Custom Sticker").Role(ui.RoleButton).TabStop(true).Cursor(ui.CursorPointer).OnClick(func() {
		a.openMessageImage(scope, source, *trigger)
		if scope.valid(a) {
			a.imageView.media.filename = "自定义表情"
		}
	})
}

package desktop

import (
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func privateStickerURL(text string) string {
	parts := strings.Split(text, "/")
	if len(parts) != 2 {
		return ""
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "\\") || strings.ContainsFunc(part, func(r rune) bool { return r < 32 }) {
			return ""
		}
	}
	return "https://sticker.nightcord.de5.net/stickers/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1]) + ".png"
}

func (a *desktop) privateMessageBody(c *ui.Context, m dmMessage, managed bool, tap ...func()) {
	previous := a.messageScope
	scope := &messageRenderScope{auth: a.dm.auth, dm: a.dm.selected, seq: m.Seq}
	if managed {
		scope = &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID, seq: m.Seq}
	}
	a.messageScope = scope
	defer func() { a.messageScope = previous }()
	if m.Kind == "sticker" {
		a.privateSticker(c, m.Text, scope, managed)
		return
	}
	if managed && !a.devFeatures {
		a.managedMessageBody(c, m)
		return
	}
	text := m.Text
	if managed {
		text = managedDisplayText(text)
	}
	rendered := a.renderPrivateText(text, c)
	textBlock := ui.Column(c).Selectable()
	if len(tap) > 0 && tap[0] != nil {
		observeMessageTextTap(c, textBlock, tap[0])
	}
	textBlock.CopyData(func(parts []ui.SelectedText) transfer.Data {
		var out []string
		for _, part := range parts {
			out = append(out, rendered.selectedText(part.Start, part.End))
		}
		return transfer.TextData(strings.Join(out, "\n"))
	}).Children(func() {
		font, line := float32(15), float32(1.5)
		if managed && !a.devFeatures {
			font, line = messageFontSize(c), 1.6
		}
		if !managed && !a.devFeatures {
			font = 15
			if a.dmCompact(c) {
				font = 16
			}
			line = 1.65
		}
		element := ui.RichText(c, rendered.spans...).Label(text).FontSize(font).LineHeight(line)
		a.animateTextStickers(c, element, &rendered)
		element.DrawObjects(rendered.draw)
	})
}

func (a *desktop) privateSticker(c *ui.Context, text string, scope *messageRenderScope, managed bool) {
	srcURL := privateStickerURL(text)
	if srcURL == "" {
		ui.Text(c, "[无法显示的贴纸]").FontSize(13)
		return
	}
	entry := a.loadImageMedia(c, srcURL, false)
	src, err := entry.poster, entry.err
	if err != nil {
		ui.Text(c, "[贴纸] "+text).Wrap().Selectable()
		ui.Button(c, "重试加载贴纸图片").OnClick(func() {
			if scope.valid(a) {
				a.forgetImageMedia(srcURL)
			}
		})
		return
	}
	w, h := stickerSize(src, true, true)
	if !managed && !a.devFeatures {
		// main's .dm-sticker fixes width, while the public sticker library
		// fixes height. Keep portrait images inside its 180px height cap.
		w, h = 120, 120
		if iw, ih := ui.ImageSize(src); iw > 0 && ih > 0 {
			h = min(float32(180), w*ih/iw)
		}
	}
	box := ui.ButtonBase(c).Label("贴纸 "+text).Tooltip("查看贴纸 · "+text).Size(w, h).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond})
	trigger := ui.Local(box, "viewer-focus", func() ui.Handle { return ui.Handle{} })
	box.Bind(trigger).OnClick(func() { a.openMessageImage(scope, srcURL, *trigger) })
	if box.Hovered() {
		box.Scale(1.02, 1.02)
	}
	automatic := a.autoImageAnimation(c, box, srcURL, entry, false)
	box.Children(func() {
		if automatic != nil && automatic.animation.player != nil {
			ui.Video(c, automatic.animation.player).Label("私信中的动态贴纸").Fill().Fit(ui.Contain)
		} else if src != nil {
			ui.Image(c, src).Fill().Fit(ui.Contain)
		} else {
			ui.Text(c, "加载贴纸…").FontSize(12)
		}
	})
}

var privateInlineSticker = regexp.MustCompile(`\[([A-Za-z0-9-]+)_([^\[\]\r\n]+)\]`)

func (a *desktop) renderPrivateText(text string, contexts ...*ui.Context) renderedMessage {
	out := renderedMessage{objects: map[int]inlineImage{}}
	appendText := func(text string) {
		piece := a.renderMessage(text, contexts...)
		for at, obj := range piece.objects {
			out.objects[len(out.originals)+at] = obj
		}
		out.spans = append(out.spans, piece.spans...)
		out.originals = append(out.originals, piece.originals...)
	}
	end := 0
	for _, match := range privateInlineSticker.FindAllStringSubmatchIndex(text, -1) {
		appendText(text[end:match[0]])
		raw := text[match[0]:match[1]]
		source := privateStickerURL(text[match[2]:match[3]] + "/" + text[match[4]:match[5]])
		var src ui.ImageSource
		var entry *imageMedia
		var err error
		if source != "" && len(contexts) > 0 {
			entry = a.loadImageMedia(contexts[0], source, false)
			src, err = entry.poster, entry.err
		}
		if source == "" || err != nil {
			appendText(raw)
		} else {
			w, h := stickerSize(src, strings.TrimSpace(text) == raw, true)
			if len(contexts) > 0 {
				w, h = textStickerSize(contexts[0], src, strings.TrimSpace(text) == raw, true)
			}
			out.objects[len(out.originals)] = inlineImage{url: source, source: src, media: entry}
			out.spans = append(out.spans, ui.Span{Text: "\ufffc", ObjectWidth: w, ObjectHeight: h/2 + 4, ObjectDescent: h/2 - 4})
			out.originals = append(out.originals, raw)
		}
		end = match[1]
	}
	appendText(text[end:])
	return out
}

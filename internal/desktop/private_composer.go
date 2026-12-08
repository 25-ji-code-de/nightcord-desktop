package desktop

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

type privatePickerState struct {
	open, focus, reveal  bool
	auth                 *passSession
	source, id, category string
	text                 string
	state                completionState
	list                 ui.ListState
}

func (a *desktop) preparePrivateDraft(d *dmDraft) {
	d.Kind, d.WireText = "text", d.Text
	code := strings.TrimSpace(d.Text)
	for _, s := range a.stickers {
		if code == "["+s.code+"]" {
			d.Kind, d.WireText = "sticker", s.category+"/"+s.label
			break
		}
	}
	d.ClientID = randomToken()
}
func (d *dmDraft) payload() map[string]any {
	kind, text := d.Kind, d.WireText
	if kind == "" {
		kind, text = "text", d.Text
	}
	body := map[string]any{"kind": kind, "text": text, "clientMessageId": d.ClientID}
	if d.ReplyTo > 0 {
		body["replyTo"] = d.ReplyTo
	}
	return body
}
func (d *dmDraft) matches(m dmMessage) bool {
	kind, text := d.Kind, d.WireText
	if kind == "" {
		kind, text = "text", d.Text
	}
	return (m.Kind == kind || m.Kind == "" && kind == "text") && m.Text == text && m.ReplyTo == d.ReplyTo
}
func (a *desktop) setPrivateReply(d *dmDraft, m dmMessage, name string) {
	if d.ClientID != "" {
		return
	}
	d.ReplyTo = m.Seq
	if a.panel == "room-chat" && m.Kind != "sticker" {
		m.Text = readableMessage(m.Text)
	}
	d.ReplyLabel = privateQuoteText(name, m)
}
func privateQuoteText(name string, m dmMessage) string {
	text := m.Text
	if m.Kind == "sticker" {
		text = "[贴纸]"
	}
	text = strings.Join(strings.Fields(text), " ")
	chars := []rune(text)
	if len(chars) > 70 {
		text = string(chars[:70]) + "…"
	}
	return name + "：" + text
}
func (a *desktop) privateReplyPreview(c *ui.Context, d *dmDraft, focus func()) {
	if d.ReplyTo == 0 {
		return
	}
	if !a.devFeatures && a.panel == "dm" {
		ui.Row(c).Label("正在回复").FillWidth().Gap(8).Margin(0, 0, 12, 0).Padding(0, 0, 8, 4).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons["message-reply"]).Size(16, 16).TextColor(a.theme.TextMuted)
			ui.Text(c, d.ReplyLabel).FontSize(12).SingleLine().Grow(1).MinWidth(0).TextColor(a.theme.TextMuted)
			a.dmIcon(c, "取消回复", "close").OnClick(func() { d.ReplyTo = 0; d.ReplyLabel = ""; focus() })
		})
		return
	}
	ui.Row(c).Label("正在回复").FillWidth().Gap(8).Padding(8, 12).Radius(a.radius(6)).Background(a.colors.sidebar).Transition(hoverMotion(150)).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "回复 · "+d.ReplyLabel).FontSize(12).MaxLines(2).Grow(1).MinWidth(0)
		ui.Button(c, "取消回复").Disabled(d.ClientID != "").OnClick(func() { d.ReplyTo = 0; d.ReplyLabel = ""; focus() })
	})
}
func (a *desktop) privateQuote(c *ui.Context, seq int64, messages []dmMessage, name func(string) string, list *ui.ListState, managed bool) {
	if managed && !a.devFeatures {
		scope := &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID}
		preview, _ := a.managedReplyPreview(seq)
		a.replyChip(c, fmt.Sprintf("引用消息 %d", seq), preview, func() {
			if scope.valid(a) {
				a.locatePrivateMessage(seq, true)
			}
		})
		return
	}

	label := fmt.Sprintf("回复较早的消息 #%d", seq)
	found := false
	for _, m := range messages {
		if m.Seq == seq {
			if managed {
				m.Text = readableMessage(m.Text)
			}
			label = privateQuoteText(name(m.SenderID), m)
			found = true
			break
		}
	}
	if !managed && !a.devFeatures {
		a.mainDMQuote(c, label, seq)
		return
	}
	b := ui.ButtonBase(c).Label(fmt.Sprintf("引用消息 %d", seq)).Tooltip(label).FillWidth().Padding(6, 10).BorderWidth(0, 0, 0, 2).BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .08)).Radius(a.radius(4))
	if !found {
		label += " · 点击查找"
	}
	var scope *messageRenderScope
	if managed {
		scope = &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID}
	}
	b.OnClick(func() {
		if scope.valid(a) {
			a.locatePrivateMessage(seq, managed)
		}
	})
	b.Children(func() { ui.Text(c, label).FontSize(12).MaxLines(2).TextColor(a.theme.TextMuted) })
}
func (a *desktop) privateDraftSelection(input ui.Element, d *dmDraft, focus *bool) {
	if *focus && d.ClientID == "" {
		input.Focus()
		*focus = false
	}
	if d.caret != nil {
		input.SetTextSelection(*d.caret, *d.caret)
		d.caret = nil
	}
	// TextSelection remains available when the toolbar has keyboard focus.
	d.start, d.end = input.TextSelection()
}
func (a *desktop) privatePickerButtons(c *ui.Context, source, id string, d *dmDraft, disabled bool) {
	for _, kind := range []string{"emoji", "sticker"} {
		label := map[string]string{"emoji": "选择表情", "sticker": "选择贴纸"}[kind]
		ui.Button(c, label).Disabled(disabled || d.ClientID != "").OnClick(func() {
			a.privatePicker = privatePickerState{open: true, focus: true, auth: a.pass, source: source, id: id, state: completionState{kind: kind}}
			if kind == "sticker" {
				a.loadStickers()
			}
		})
	}
}
func (a *desktop) pickerDraft() *dmDraft {
	p := &a.privatePicker
	if p.auth == nil || p.auth != a.pass || a.panel != p.source {
		return nil
	}
	if p.source == "dm" {
		cv := a.dmSelected()
		if !a.devFeatures && (a.dm.mode != "on" || !a.dm.ready || cv == nil || cv.State != "none" && cv.State != "accepted") {
			return nil
		}
		if cv != nil && !cv.Hidden && cv.ID == p.id && a.dm.auth == p.auth {
			return a.dmDraft()
		}
	}
	if p.source == "room-chat" && a.managedChat.auth == p.auth && a.managedChat.room.ID == p.id {
		return a.managedDraft()
	}
	return nil
}
func (a *desktop) closePrivatePicker() {
	a.clearThumbnails()
	source := a.privatePicker.source
	a.privatePicker = privatePickerState{}
	if source == "dm" {
		a.dm.focusDraft = true
	} else if source == "room-chat" {
		a.managedChat.focusDraft = true
	}
}
func (a *desktop) choosePrivateMedia(o completionOption) {
	a.cacheMediaOption(o)
	d := a.pickerDraft()
	if d == nil || d.ClientID != "" {
		a.closePrivatePicker()
		return
	}
	runes := []rune(d.Text)
	start := max(0, min(d.start, len(runes)))
	end := max(start, min(d.end, len(runes)))
	d.Text = string(runes[:start]) + o.insertion + string(runes[end:])
	caret := start + len([]rune(o.insertion))
	d.caret = &caret
	a.closePrivatePicker()
}
func (a *desktop) privateMediaDialog(c *ui.Context) {
	p := &a.privatePicker
	if p.open && (a.pickerDraft() == nil || a.pickerDraft().ClientID != "") {
		a.closePrivatePicker()
		return
	}
	if !a.devFeatures && p.source == "dm" {
		return // The main DM composer owns its inline popover.
	}
	open := p.open
	a.dialog(c, "private-media", &open, func(backdrop, panel ui.Element) {
		width, height := c.Size()
		backdrop.Background(ui.RGBA(10, 8, 18, .6))
		panel.Label("会话表情选择器").Width(min(float32(480), width-32)).MaxHeight(height - 80).Padding(12).Gap(8).Radius(a.radius(12)).Background(a.colors.navigation).Transition(profileMotion()).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				for _, kind := range []string{"emoji", "sticker"} {
					ui.Button(c, map[string]string{"emoji": "表情", "sticker": "贴纸"}[kind]).Selected(p.state.kind == kind).OnClick(func() {
						p.state = completionState{kind: kind}
						p.category = ""
						p.list.ScrollTo(0, ui.Start)
						p.focus = true
						if kind == "sticker" {
							a.loadStickers()
						}
					})
				}
				ui.Spacer(c)
				ui.Button(c, "关闭选择器").OnClick(a.closePrivatePicker)
			})
			prior := p.state.query
			input := ui.TextInput(c, &p.state.query).Label("搜索表情或贴纸").Placeholder("搜索名称、emoji 或贴纸拼音").FillWidth().OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 {
					return false
				}
				opts := a.pickerOptions(p.state.kind, p.state.query, p.category)
				switch k.Key {
				case ui.KeyDown, ui.KeyUp:
					if len(opts) > 0 {
						delta := 1
						if k.Key == ui.KeyUp {
							delta = -1
						}
						p.state.selected = (p.state.selected + delta + len(opts)) % len(opts)
						p.reveal = true
					}
					return true
				case ui.KeyEnter:
					if len(opts) > 0 {
						a.choosePrivateMedia(opts[p.state.selected%len(opts)])
					}
					return true
				}
				return false
			})
			if p.focus {
				input.Focus()
				p.focus = false
			}
			if prior != p.state.query {
				p.state.selected = 0
				p.list.ScrollTo(0, ui.Start)
			}
			ui.Column(c).FillWidth().MinHeight(0).Children(func() { a.mediaPickerContent(c, &p.state, &p.category, &p.list, &p.reveal, a.choosePrivateMedia) })
		})
	})
	if p.open && !open {
		a.closePrivatePicker()
	}
}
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
		srcURL := privateStickerURL(m.Text)
		if srcURL == "" {
			ui.Text(c, "[无法显示的贴纸]").FontSize(13)
			return
		}
		entry := a.loadImageMedia(c, srcURL, false)
		src, err := entry.poster, entry.err
		if err != nil {
			ui.Text(c, "[贴纸] "+m.Text).Wrap().Selectable()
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
		box := ui.ButtonBase(c).Label("贴纸 "+m.Text).Tooltip("查看贴纸 · "+m.Text).Size(w, h).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond})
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

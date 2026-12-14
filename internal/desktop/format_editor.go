package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// The selection is captured when opening the popover, before a form takes focus.
// Uploads and incoming own-message acknowledgements must not change its target.
type formatEditor struct {
	kind, draft, error, homeFocus, focusTarget                                   string
	start, end                                                                   int
	content, language, codeName, url, caption, description, source               string
	media, resource, alt, filename, track, artist, width, height, size, duration string
	ink, accent                                                                  ui.Color
	preserve, spoiler, collapse, hideImage, tint, options, colorOpen             bool
	focusPending                                                                 bool
}

func (a *desktop) toggleFormat() {
	if a.formatOpen {
		a.formatOpen = false
		return
	}
	draft, start, end := a.draft, a.completionStart, a.completionEnd
	if !a.devFeatures && a.panel == "room-chat" {
		d := a.managedDraft()
		draft, start, end = d.Text, d.start, d.end
	}
	r := []rune(draft)
	start = max(0, min(start, len(r)))
	end = max(start, min(end, len(r)))
	a.format = formatEditor{draft: draft, start: start, end: end, homeFocus: "加粗"}
	a.formatOpen, a.attachmentOpen = true, false
	a.completion = completionState{}
}

func (a *desktop) openFormatEditor(kind string) {
	f := a.format
	a.format = formatEditor{kind: kind, draft: f.draft, start: f.start, end: f.end, focusPending: true,
		media: "图片", ink: ui.Hex("#A78BFA"), accent: ui.Hex("#A78BFA")}
	selection := string([]rune(f.draft)[f.start:f.end])
	switch kind {
	case "link":
		if strings.HasPrefix(strings.ToLower(selection), "https://") || strings.HasPrefix(strings.ToLower(selection), "http://") {
			a.format.url = selection
			a.format.focusTarget = "标题（可选）"
		} else {
			a.format.caption = selection
		}
	case "media":
		a.format.resource = strings.TrimSpace(selection)
	default:
		a.format.content = selection
	}
}

func (a *desktop) insertFormat(value string, caret int, c *ui.Context) bool {
	f := &a.format
	draft := a.draft
	managed := !a.devFeatures && a.panel == "room-chat"
	if managed {
		draft = a.managedDraft().Text
	}
	if draft != f.draft {
		f.error = "草稿已更新，请重新选择插入位置。"
		return false
	}
	r := []rune(f.draft)
	next := string(r[:f.start]) + value + string(r[f.end:])
	if utf16Length(next) > 256 {
		f.error = "插入后会超过 256 字符，草稿未修改。"
		return false
	}
	pos := f.start + caret
	if managed {
		d := a.managedDraft()
		d.Text = next
		d.caret = &pos
		a.managedChat.focusDraft = true
		a.formatOpen = false
		a.managedChat.composer.Focus(c)
		return true
	}
	a.draft = next
	a.pendingCaret = &pos
	a.completionStart, a.completionEnd = pos, pos
	a.formatOpen = false
	a.composer.Focus(c)
	a.persist()
	return true
}

func (a *desktop) wrapDraft(mark string, c *ui.Context) {
	f := a.format
	r := []rune(f.draft)
	selection := string(r[f.start:f.end])
	var value string
	caret := 0
	if mark == "> " {
		if f.start > 0 && r[f.start-1] != '\n' {
			value = "\n"
		}
		value += "> " + strings.ReplaceAll(selection, "\n", "\n> ")
		caret = len([]rune(value))
		if f.end < len(r) && r[f.end] != '\n' {
			value += "\n"
		}
	} else if selection == "" {
		value, caret = mark+mark, len([]rune(mark))
	} else {
		lines := strings.Split(selection, "\n")
		for i, line := range lines {
			if line != "" {
				lines[i] = mark + line + mark
			}
		}
		value = strings.Join(lines, "\n")
		caret = len([]rune(value))
	}
	a.insertFormat(value, caret, c)
}

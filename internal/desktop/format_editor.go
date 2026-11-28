package desktop

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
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

var resourceKeyPattern = regexp.MustCompile(`^[\w-]+(?:/[\w.-]+)*$`)
var stampShorthandPattern = regexp.MustCompile(`(?i)\[stamp_?\d+\]`)

func webURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) && u.Hostname() != "" && u.User == nil
}

// Keep validation targets with their errors so wording changes do not affect focus.
type formatFieldError struct {
	field, message string
	options        bool
}

func (e *formatFieldError) Error() string { return e.message }
func formatInvalid(field, message string, options bool) error {
	return &formatFieldError{field: field, message: message, options: options}
}

func formatToken(f formatEditor) (string, error) {
	var kind, payload string
	var desc []string
	add := func(key, value string) {
		if value != "" {
			desc = append(desc, key+"="+strings.ReplaceAll(url.QueryEscape(value), "+", "%20"))
		}
	}
	flag := func(key string, on bool) {
		if on {
			add(key, "true")
		}
	}
	color := func(c ui.Color) string { return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B) }
	number := func(value, label, field string, positiveInteger bool) error {
		if value == "" {
			return nil
		}
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || n < 0 || n != n || n > 1e12 || positiveInteger && (n < 1 || n != float64(int64(n))) {
			return formatInvalid(field, fmt.Sprintf("%s需要填写有效的%s。", label, map[bool]string{true: "正整数", false: "非负数"}[positiveInteger]), true)
		}
		return nil
	}
	switch f.kind {
	case "link":
		kind, payload = "Embed", strings.TrimSpace(f.url)
		if !webURL(payload) {
			return "", formatInvalid("网址", "请输入 http 或 https 网址。", false)
		}
		add("title", f.caption)
		add("desc", f.description)
		add("domain", f.source)
		if f.tint {
			add("color", color(f.accent))
		}
	case "color":
		kind, payload = "Format", f.content
		if payload == "" {
			return "", formatInvalid("文字", "请填写文字。", false)
		}
		add("color", color(f.ink))
		flag("preserve", f.preserve)
		flag("spoiler", f.spoiler)
	case "code":
		kind, payload = "Code", f.content
		if payload == "" {
			return "", formatInvalid("代码", "请填写代码。", false)
		}
		if utf16Length(f.language) > 32 {
			return "", formatInvalid("语言（可选）", "语言名称不能超过 32 字符。", false)
		}
		add("lang", strings.TrimSpace(f.language))
		add("name", f.codeName)
		flag("collapse", f.collapse)
	case "media":
		payload = strings.TrimSpace(f.resource)
		if !webURL(payload) && (!resourceKeyPattern.MatchString(payload) || safeResource(payload, "files") == "") {
			return "", formatInvalid("资源网址或资源 ID", "请填写完整的 http、https 网址或已上传的资源 ID。", false)
		}
		switch f.media {
		case "图片":
			kind = "Image"
			if (f.width == "") != (f.height == "") {
				field := "高度（像素）"
				if f.width == "" {
					field = "宽度（像素）"
				}
				return "", formatInvalid(field, "图片宽度和高度需要一起填写。", true)
			}
			if err := number(f.width, "宽度", "宽度（像素）", true); err != nil {
				return "", err
			}
			if err := number(f.height, "高度", "高度（像素）", true); err != nil {
				return "", err
			}
			add("alt", f.alt)
			add("w", f.width)
			add("h", f.height)
			flag("spoiler", f.hideImage)
		case "自定义贴纸":
			kind = "Stamp"
			flag("custom", true)
		case "文件":
			kind = "Files"
			if err := number(f.size, "文件大小", "大小（kB）", false); err != nil {
				return "", err
			}
			add("name", f.filename)
			add("size", f.size)
		case "音频", "音乐":
			kind = "Files"
			if err := number(f.duration, "时长", "时长（秒）", false); err != nil {
				return "", err
			}
			u, _ := url.Parse(payload)
			ext := strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
			mime := map[string]string{"mp3": "mpeg", "m4a": "mp4", "oga": "ogg", "aac": "aac", "wav": "wav", "flac": "flac", "ogg": "ogg", "opus": "opus", "webm": "webm"}[ext]
			if mime == "" {
				mime = "mpeg"
			}
			add("type", "audio/"+mime)
			add("duration", f.duration)
			if f.media == "音乐" {
				if f.track == "" {
					return "", formatInvalid("曲名", "请填写曲名。", false)
				}
				add("title", f.track)
				add("artist", f.artist)
			}
		default:
			return "", errors.New("请选择媒体类型。")
		}
	default:
		return "", errors.New("请选择文本格式。")
	}
	if strings.ContainsAny(payload, ">\r\n") || stampShorthandPattern.MatchString(payload) {
		add("enc", "base64")
		payload = base64.StdEncoding.EncodeToString([]byte(payload))
	}
	return "<$SEKAI:" + kind + ":" + strings.Join(desc, ";") + ":" + payload + ">", nil
}

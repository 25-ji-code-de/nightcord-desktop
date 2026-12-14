package desktop

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/25-ji-code-de/nightcord-desktop/internal/sekai"
	"github.com/egoist/mygo/ui"
)

var resourceKeyPattern = regexp.MustCompile(`^[\w-]+(?:/[\w.-]+)*$`)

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

func formatNumber(value, label, field string, positiveInteger bool) error {
	if value == "" {
		return nil
	}
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || n < 0 || n != n || n > 1e12 || positiveInteger && (n < 1 || n != float64(int64(n))) {
		return formatInvalid(field, fmt.Sprintf("%s需要填写有效的%s。", label, map[bool]string{true: "正整数", false: "非负数"}[positiveInteger]), true)
	}
	return nil
}

func formatToken(f formatEditor) (string, error) {
	var kind, payload string
	var desc sekai.Fields
	color := func(c ui.Color) string { return fmt.Sprintf("%02x%02x%02x", c.R, c.G, c.B) }

	switch f.kind {
	case "link":
		kind, payload = "Embed", strings.TrimSpace(f.url)
		if !webURL(payload) {
			return "", formatInvalid("网址", "请输入 http 或 https 网址。", false)
		}
		desc.Add("title", f.caption)
		desc.Add("desc", f.description)
		desc.Add("domain", f.source)
		if f.tint {
			desc.Add("color", color(f.accent))
		}
	case "color":
		kind, payload = "Format", f.content
		if payload == "" {
			return "", formatInvalid("文字", "请填写文字。", false)
		}
		desc.Add("color", color(f.ink))
		desc.Flag("preserve", f.preserve)
		desc.Flag("spoiler", f.spoiler)
	case "code":
		kind, payload = "Code", f.content
		if payload == "" {
			return "", formatInvalid("代码", "请填写代码。", false)
		}
		if utf16Length(f.language) > 32 {
			return "", formatInvalid("语言（可选）", "语言名称不能超过 32 字符。", false)
		}
		desc.Add("lang", strings.TrimSpace(f.language))
		desc.Add("name", f.codeName)
		desc.Flag("collapse", f.collapse)
	case "media":
		return formatMediaToken(f)
	default:
		return "", errors.New("请选择文本格式。")
	}
	return desc.Inline(kind, payload), nil
}

func formatMediaToken(f formatEditor) (string, error) {
	var kind string
	var desc sekai.Fields
	payload := strings.TrimSpace(f.resource)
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
		if err := formatNumber(f.width, "宽度", "宽度（像素）", true); err != nil {
			return "", err
		}
		if err := formatNumber(f.height, "高度", "高度（像素）", true); err != nil {
			return "", err
		}
		desc.Add("alt", f.alt)
		desc.Add("w", f.width)
		desc.Add("h", f.height)
		desc.Flag("spoiler", f.hideImage)
	case "自定义贴纸":
		kind = "Stamp"
		desc.Flag("custom", true)
	case "文件":
		kind = "Files"
		if err := formatNumber(f.size, "文件大小", "大小（kB）", false); err != nil {
			return "", err
		}
		desc.Add("name", f.filename)
		desc.Add("size", f.size)
	case "音频", "音乐":
		kind = "Files"
		if err := formatNumber(f.duration, "时长", "时长（秒）", false); err != nil {
			return "", err
		}
		u, _ := url.Parse(payload)
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(u.Path), "."))
		mime := map[string]string{"mp3": "mpeg", "m4a": "mp4", "oga": "ogg", "aac": "aac", "wav": "wav", "flac": "flac", "ogg": "ogg", "opus": "opus", "webm": "webm"}[ext]
		if mime == "" {
			mime = "mpeg"
		}
		desc.Add("type", "audio/"+mime)
		desc.Add("duration", f.duration)
		if f.media == "音乐" {
			if f.track == "" {
				return "", formatInvalid("曲名", "请填写曲名。", false)
			}
			desc.Add("title", f.track)
			desc.Add("artist", f.artist)
		}
	default:
		return "", errors.New("请选择媒体类型。")
	}
	return desc.Inline(kind, payload), nil
}

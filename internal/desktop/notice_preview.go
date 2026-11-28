package desktop

import (
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var noticeSpoiler = regexp.MustCompile(`\|\|([^\r\n\x{2028}\x{2029}]*?)\|\|`)
var bannerSpoiler = regexp.MustCompile(`(?s)\|\|.*?(?:\|\||$)`)
var noticeHTML = regexp.MustCompile(`<[^>]*>`)
var noticeURL = regexp.MustCompile(`https?://[^` + messageJSSpace + `]+`)

// Reminder previews deliberately use main's tokenizer even inside code examples;
// ordinary message rendering has different literal-preservation rules.
func noticeParts(text string) []sekaiPart {
	var out []sekaiPart
	start, count := 0, 0
	for i := 0; i < len(text) && count < maxSEKAITokens; {
		p, n := sekaiAt(text[i:])
		if n == 0 && text[i] == '[' && legacyToken.MatchString(text[i:]) {
			p, n = legacySekaiAt(text[i:])
		}
		if n > 0 {
			if i > start {
				out = append(out, sekaiPart{raw: text[start:i], text: text[start:i]})
			}
			out = append(out, p)
			count++
			i += n
			start = i
		} else {
			_, n = utf8.DecodeRuneInString(text[i:])
			i += n
		}
	}
	if start < len(text) {
		out = append(out, sekaiPart{raw: text[start:], text: text[start:]})
	}
	return out
}
func truncateNotice(text string, limit int, ellipsis string) string {
	units := utf16.Encode([]rune(text))
	if len(units) > limit {
		return string(utf16.Decode(units[:limit])) + ellipsis
	}
	return text
}
func noticePreview(body string, specific bool) string {
	var out []string
	for _, p := range noticeParts(body) {
		if specific {
			if p.kind != "" && descBool(p, "spoiler") {
				out = append(out, "[剧透内容]")
			} else {
				out = append(out, p.raw)
			}
			continue
		}
		if p.kind == "" {
			out = append(out, bannerSpoiler.ReplaceAllString(p.raw, "[隐藏内容]"))
			continue
		}
		if v := strings.ToLower(p.desc["spoiler"]); v != "" && v != "false" && v != "0" {
			out = append(out, "[隐藏内容]")
			continue
		}
		switch p.kind {
		case "mention":
			out = append(out, mentionDisplay(p))
		case "reply", "re":
			out = append(out, "")
		case "image", "img":
			out = append(out, "[图片]")
		case "stamp", "sticker":
			out = append(out, "[贴纸]")
		case "audio", "music":
			out = append(out, "[音频]")
		case "file":
			out = append(out, "[文件]")
		case "files":
			if strings.HasPrefix(p.raw, "[file:") {
				out = append(out, "[文件]")
			} else if strings.HasPrefix(p.raw, "[audio:") || strings.HasPrefix(p.raw, "[music:") {
				out = append(out, "[音频]")
			} else {
				plain := replyPlainText(p.raw)
				if plain == "" {
					plain = "[消息]"
				}
				out = append(out, plain)
			}
		case "code":
			out = append(out, "[代码]")
		default:
			plain := replyPlainText(p.raw)
			if plain == "" {
				plain = "[消息]"
			}
			out = append(out, plain)
		}
	}
	if specific {
		plain := replyPlainText(noticeSpoiler.ReplaceAllString(strings.Join(out, ""), "[剧透内容]"))
		plain = replyTrim.ReplaceAllString(replySpace.ReplaceAllString(plain, " "), "")
		return truncateNotice(plain, 80, "…")
	}
	plain := noticeHTML.ReplaceAllString(strings.Join(out, " "), "")
	plain = noticeURL.ReplaceAllString(plain, "[链接]")
	plain = replyTrim.ReplaceAllString(replySpace.ReplaceAllString(plain, " "), "")
	if plain == "" {
		plain = "发来了一条消息"
	}
	return truncateNotice(plain, 150, "")
}

package desktop

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	textunicode "golang.org/x/text/encoding/unicode"
)

// ReplyView.extractPlainTextForReply on main intentionally drops attachments and
// code blocks. This differs from the richer copy/search summary and DM replies.
var replyFormat = regexp.MustCompile(`(?i)<\$SEKAI:Format:([^>]*):([^>]*)>`)
var replyMention = regexp.MustCompile(`(?i)<\$SEKAI:Mention:([^>:\r\n]*):([^>\r\n]*)>`)
var replyMentionAll = regexp.MustCompile(`(?i)(?:^|;)type=all(?:;|$)`)
var replyDisplay = regexp.MustCompile(`(?:^|;)display=([^;]*)`)
var replyEncoding = regexp.MustCompile(`(?i)enc=base64`)
var replySpace = regexp.MustCompile(`[` + messageJSSpace + `]+`)
var replyTrim = regexp.MustCompile(`^[` + messageJSSpace + `]+|[` + messageJSSpace + `]+$`)
var replyLegacy = []struct {
	re          *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`\[re:[^\]]+\]`), ""},
	{regexp.MustCompile(`\[(color|truecolor):([^|\]]+)\|([^\]]+)\]`), "$3"},
	{regexp.MustCompile(`\[img:[^|\]]+\|([^\]]+)\]`), "$1"},
	{regexp.MustCompile(`\[link:[^|\]]+\|([^\]]+)\]`), "$1"},
	{regexp.MustCompile(`\[(\w+):([^\]]+)\]`), ""},
}
var replyMarkdown = []*regexp.Regexp{
	regexp.MustCompile(`\*\*([^\r\n\x{2028}\x{2029}]+?)\*\*`),
	regexp.MustCompile(`\*([^\r\n\x{2028}\x{2029}]+?)\*`),
	regexp.MustCompile(`~~([^\r\n\x{2028}\x{2029}]+?)~~`),
	regexp.MustCompile(`\|\|([^\r\n\x{2028}\x{2029}]+?)\|\|`),
	regexp.MustCompile("`([^\\r\\n\\x{2028}\\x{2029}]+?)`"),
}
var replyQuotePrefix = regexp.MustCompile(`(?m)^>[` + messageJSSpace + `]+`)

func replyPlainText(body string) string {
	text := messageSpacingProtected[0].ReplaceAllString(body, "")
	text = replyFormat.ReplaceAllStringFunc(text, func(token string) string {
		m := replyFormat.FindStringSubmatch(token)
		if !replyEncoding.MatchString(m[1]) {
			return m[2]
		}
		source := replySpace.ReplaceAllString(m[2], "")
		decoded, err := base64.StdEncoding.DecodeString(source)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(source)
		}
		if err != nil {
			return m[2]
		}
		decoded, _ = textunicode.UTF8BOM.NewDecoder().Bytes(decoded)
		return string(decoded)
	})
	text = replyMention.ReplaceAllStringFunc(text, func(token string) string {
		m := replyMention.FindStringSubmatch(token)
		if replyMentionAll.MatchString(m[1]) {
			return "@everyone"
		}
		if display := replyDisplay.FindStringSubmatch(m[1]); display != nil {
			value, err := url.QueryUnescape(display[1])
			if err != nil || !utf8.ValidString(value) {
				value = display[1]
			}
			return "@" + value
		}
		if m[2] != "" {
			return "@" + m[2]
		}
		return ""
	})
	text = messageSpacingProtected[1].ReplaceAllString(text, "")
	for _, mark := range replyLegacy {
		text = mark.re.ReplaceAllString(text, mark.replacement)
	}
	for _, mark := range replyMarkdown {
		text = mark.ReplaceAllString(text, "$1")
	}
	return replyTrim.ReplaceAllString(replyQuotePrefix.ReplaceAllString(text, ""), "")
}

func replyTextPreview(body string) string {
	text := replyPlainText(body)
	units := utf16.Encode([]rune(text))
	if len(units) > 50 {
		text = string(utf16.Decode(units[:50])) + "..."
	}
	return strings.ReplaceAll(text, "\n", " ")
}

func replyCaption(name, body string) string {
	preview := replyTextPreview(body)
	if name != "" && preview != "" {
		return name + ": " + preview
	}
	if preview != "" {
		return preview
	}
	if name != "" {
		return name
	}
	return "回复消息"
}

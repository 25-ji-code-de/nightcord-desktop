package desktop

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mirrors sekai-renderer.js's v2 grammar. Unknown/malformed tokens stay visible.
type sekaiPart struct {
	kind, raw, text string
	desc            map[string]string
}

var legacyToken = regexp.MustCompile(`^\[(\w+):([^\]]+)\]`)
var legacyStamp = regexp.MustCompile(`(?i)^\[stamp_?(\d+)\]`)
var outgoingStamp = regexp.MustCompile(`(?i)\[stamp_?(\d+)\]`)
var librarySticker = regexp.MustCompile(`^\[([A-Za-z0-9-]+_[^\[\]:\r\n]+)\]`)

const maxSEKAITokens = 50
const maxSEKAIPayload = 64 * 1024 // JavaScript String.length, in UTF-16 units.

func legacySekaiAt(text string) (sekaiPart, int) {
	if m := legacyStamp.FindStringSubmatch(text); m != nil {
		return sekaiPart{kind: "stamp", raw: m[0], text: m[1]}, len(m[0])
	}
	if m := librarySticker.FindStringSubmatch(text); m != nil {
		return sekaiPart{kind: "stamp", raw: m[0], text: m[1], desc: map[string]string{"library": "true"}}, len(m[0])
	}
	m := legacyToken.FindStringSubmatch(text)
	if m == nil {
		return sekaiPart{}, 0
	}
	fields := strings.Split(m[2], "|")
	meta := func(i int) string {
		if i+1 < len(fields) {
			return fields[i+1]
		}
		return ""
	}
	p := sekaiPart{kind: strings.ToLower(m[1]), raw: m[0], text: fields[0], desc: map[string]string{}}
	switch p.kind {
	case "img":
		p.kind = "image"
		p.desc["alt"] = meta(0)
	case "sticker":
		p.kind = "stamp"
		p.desc["custom"] = "true"
	case "stamp":
	case "file":
		p.kind = "files"
		p.desc["name"] = meta(0)
		p.desc["size"] = meta(1)
	case "audio", "music":
		kind := p.kind
		p.kind = "files"
		p.desc["type"] = "audio/*"
		if kind == "music" {
			p.desc["title"] = meta(0)
			p.desc["artist"] = meta(1)
			p.desc["duration"] = meta(2)
		} else {
			p.desc["duration"] = meta(0)
		}
	case "link":
		p.kind = "embed"
		p.desc["title"] = meta(0)
		p.desc["desc"] = meta(1)
	case "color", "truecolor":
		preserve := p.kind == "truecolor"
		p.kind = "format"
		p.desc["color"] = p.text
		p.text = meta(0)
		if preserve {
			p.desc["preserve"] = "true"
		}
	case "re":
		p.kind = "reply"
		p.desc["preview"] = meta(0)
	case "code":
		p.desc["lang"] = p.text
		p.text = meta(0)
		if p.text == "" {
			p.text, p.desc["lang"] = fields[0], "plain"
		}
	default:
		// Preserve unknown tokens as a single literal unit, including any @names.
		p.kind = "unknown"
	}
	return p, len(m[0])
}

func sekaiAt(text string) (sekaiPart, int) {
	const open = "<$SEKAI:"
	if !strings.HasPrefix(text, open) {
		return sekaiPart{}, 0
	}
	cursor := len(open)
	start := cursor
	for cursor < len(text) {
		c := text[cursor]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || cursor > start && (c >= '0' && c <= '9' || c == '-')) {
			break
		}
		cursor++
	}
	if cursor == start || cursor >= len(text) || text[cursor] != ':' {
		return sekaiPart{}, 0
	}
	kind := strings.ToLower(text[start:cursor])
	cursor++
	start = cursor
	for cursor < len(text) && text[cursor] != ':' && text[cursor] != '>' {
		if text[cursor] == '\r' || text[cursor] == '\n' {
			return sekaiPart{}, 0
		}
		cursor++
	}
	if cursor >= len(text) {
		return sekaiPart{}, 0
	}
	desc := make(map[string]string)
	for _, pair := range strings.Split(text[start:cursor], ";") {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if ok && key != "" {
			decoded, err := url.QueryUnescape(value)
			if err != nil {
				decoded = strings.ReplaceAll(value, "+", " ")
			}
			desc[key] = decoded
		}
	}
	var payload string
	end := 0
	if text[cursor] == ':' {
		start = cursor + 1
		close := strings.IndexByte(text[start:], '>')
		if close < 0 {
			return sekaiPart{}, 0
		}
		end = start + close + 1
		payload = text[start : end-1]
		if strings.ContainsAny(payload, "\r\n") {
			return sekaiPart{}, 0
		}
	} else {
		nl := strings.IndexByte(text[cursor+1:], '\n')
		if nl < 0 {
			return sekaiPart{}, 0
		}
		start = cursor + 1 + nl + 1
		if strings.TrimSpace(text[cursor+1:start]) != "" {
			return sekaiPart{}, 0
		}
		for line := start; line <= len(text); {
			next := strings.IndexByte(text[line:], '\n')
			lineEnd := len(text)
			if next >= 0 {
				lineEnd = line + next
			}
			if strings.TrimSpace(text[line:lineEnd]) == "<&SEKAI>" {
				payload = strings.TrimSuffix(strings.TrimSuffix(text[start:line], "\n"), "\r")
				end = lineEnd
				if next >= 0 {
					end++
				}
				break
			}
			if next < 0 {
				break
			}
			line = lineEnd + 1
		}
		if end == 0 {
			return sekaiPart{}, 0
		}
	}
	if utf16Length(payload) > maxSEKAIPayload {
		return sekaiPart{}, 0
	}
	if strings.EqualFold(desc["enc"], "base64") {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil || !utf8.Valid(decoded) {
			return sekaiPart{}, 0
		}
		payload = string(decoded)
	}
	return sekaiPart{kind: kind, raw: text[:end], text: payload, desc: desc}, end
}

// Code and URLs are literal: they must never generate notifications or AI calls.
func literalLength(text string) int {
	if strings.HasPrefix(text, "```") {
		if end := strings.Index(text[3:], "```"); end >= 0 {
			return end + 6
		}
		return len(text)
	}
	if strings.HasPrefix(text, "`") {
		if end := strings.IndexByte(text[1:], '`'); end >= 0 && !strings.ContainsAny(text[1:end+1], "\r\n") {
			return end + 2
		}
	}
	if strings.HasPrefix(text, "https://") || strings.HasPrefix(text, "http://") {
		for i, r := range text {
			if unicode.IsSpace(r) || r == '<' || r == '>' {
				return i
			}
		}
		return len(text)
	}
	return 0
}
func sekaiParts(text string) []sekaiPart {
	var parts []sekaiPart
	start := 0
	count := 0
	for i := 0; i < len(text); {
		if count >= maxSEKAITokens {
			break
		}
		if n := literalLength(text[i:]); n > 0 {
			i += n
			continue
		}
		p, n := sekaiAt(text[i:])
		if n == 0 && text[i] == '[' {
			p, n = legacySekaiAt(text[i:])
		}
		if n > 0 {
			if i > start {
				parts = append(parts, sekaiPart{raw: text[start:i], text: text[start:i]})
			}
			parts = append(parts, p)
			count++
			i += n
			start = i
		} else {
			_, n = utf8.DecodeRuneInString(text[i:])
			i += n
		}
	}
	if start < len(text) {
		parts = append(parts, sekaiPart{raw: text[start:], text: text[start:]})
	}
	return parts
}
func mentionDisplay(p sekaiPart) string {
	if strings.EqualFold(p.desc["type"], "all") {
		return "@everyone"
	}
	name := p.desc["display"]
	if name == "" {
		name = p.text
	}
	if name == "" {
		name = mentionKind(p)
	}
	return "@" + name
}
func encodeDescription(value string) string {
	var b strings.Builder
	for _, r := range value {
		if strings.ContainsRune("%:;=<>+", r) || unicode.IsSpace(r) {
			b.WriteString(strings.ReplaceAll(url.QueryEscape(string(r)), "+", "%20"))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
func mentionToken(m member) string {
	if m.id == "" || strings.ContainsAny(m.id, "<>\r\n") {
		return "@" + m.name
	}
	kind := "user"
	if m.id == "everyone" {
		return "<$SEKAI:Mention:type=all:everyone>"
	}
	if aiName(m.id) != "" {
		kind = "ai"
	}
	return "<$SEKAI:Mention:type=" + kind + ";display=" + encodeDescription(m.name) + ":" + m.id + ">"
}
func (a *desktop) serializeMentions(text string) string {
	options := a.mentionOptions()
	// A selected ID remains valid when its member leaves or changes nickname.
	for name, id := range a.draftMentions {
		options = append([]member{{id: id, name: name}}, options...)
	}
	sort.SliceStable(options, func(i, j int) bool { return len(options[i].name) > len(options[j].name) })
	var out strings.Builder
	for i := 0; i < len(text); {
		if p, n := sekaiAt(text[i:]); n > 0 {
			out.WriteString(p.raw)
			i += n
			continue
		}
		if n := literalLength(text[i:]); n > 0 {
			out.WriteString(text[i : i+n])
			i += n
			continue
		}
		if text[i] == '[' {
			if p, n := legacySekaiAt(text[i:]); n > 0 {
				out.WriteString(p.raw)
				i += n
				continue
			}
		}
		matched := false
		if text[i] == '@' {
			for _, m := range options {
				token := "@" + m.name
				if !strings.HasPrefix(text[i:], token) {
					continue
				}
				prev, _ := utf8.DecodeLastRuneInString(text[:i])
				next, _ := utf8.DecodeRuneInString(text[i+len(token):])
				if mentionWord(prev) || mentionWord(next) {
					continue
				}
				if id := a.draftMentions[m.name]; id != "" {
					m.id = id
				}
				out.WriteString(mentionToken(m))
				i += len(token)
				matched = true
				break
			}
		}
		if !matched {
			_, n := utf8.DecodeRuneInString(text[i:])
			out.WriteString(text[i : i+n])
			i += n
		}
	}
	return out.String()
}
func readableMessage(text string) string {
	var b strings.Builder
	for _, p := range sekaiParts(text) {
		switch p.kind {
		case "mention":
			b.WriteString(mentionDisplay(p))
		case "format", "code":
			b.WriteString(p.text)
		case "reply":
			b.WriteString("[回复]")
		case "image", "stamp":
			b.WriteString("[图片]")
		case "files":
			if p.desc["name"] != "" {
				b.WriteString(p.desc["name"])
			} else {
				b.WriteString("[文件]")
			}
		case "embed":
			if p.desc["title"] != "" {
				b.WriteString(p.desc["title"] + " ")
			}
			b.WriteString(p.text)
		default:
			b.WriteString(p.raw)
		}
	}
	return b.String()
}

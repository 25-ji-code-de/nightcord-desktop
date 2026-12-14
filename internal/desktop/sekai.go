package desktop

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/25-ji-code-de/nightcord-desktop/internal/sekai"
)

// Mirrors sekai-renderer.js's v2 grammar. Unknown/malformed tokens stay visible.
type sekaiPart struct {
	kind, raw, text string
	desc            map[string]string
}

const maxSEKAITokens = 50

func utf16Length(text string) int { return sekai.UTF16Length(text) }

func sekaiAt(text string) (sekaiPart, int) {
	token, n := sekai.Decode(text)
	if n == 0 {
		return sekaiPart{}, 0
	}
	return sekaiPart{kind: token.Kind, raw: text[:n], text: token.Payload, desc: token.Description}, n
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

// A nonzero length with an empty kind protects a literal without splitting
// the surrounding plain text. Mention detection and serialization skip it too.
func messageUnit(text string) (sekaiPart, int) {
	if n := literalLength(text); n > 0 {
		return sekaiPart{}, n
	}
	if text[0] == '[' {
		return legacySekaiAt(text)
	}
	return sekaiAt(text)
}

func sekaiParts(text string) []sekaiPart {
	return scanParts(text, messageUnit)
}

func scanParts(text string, unit func(string) (sekaiPart, int)) []sekaiPart {
	var parts []sekaiPart
	start, count := 0, 0
	for i := 0; i < len(text) && count < maxSEKAITokens; {
		p, n := unit(text[i:])
		if n == 0 {
			_, n = utf8.DecodeRuneInString(text[i:])
		} else if p.kind != "" {
			if i > start {
				parts = append(parts, sekaiPart{raw: text[start:i], text: text[start:i]})
			}
			parts = append(parts, p)
			count++
			start = i + n
		}
		i += n
	}
	if start < len(text) {
		parts = append(parts, sekaiPart{raw: text[start:], text: text[start:]})
	}
	return parts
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

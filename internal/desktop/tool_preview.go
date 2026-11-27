package desktop

import (
	"regexp"
	"strings"
)

// Match the web reply/search preview's inline Markdown cleanup. Keep the
// original message, clipboard representation and code payloads untouched.
var toolMarkdownMarks = []*regexp.Regexp{
	regexp.MustCompile(`\*\*(.+?)\*\*`), regexp.MustCompile(`\*(.+?)\*`),
	regexp.MustCompile(`~~(.+?)~~`), regexp.MustCompile(`\|\|(.+?)\|\|`),
	regexp.MustCompile("`(.+?)`"),
}
var toolQuotePrefix = regexp.MustCompile(`(?m)^>[\t ]+`)

func toolMessagePreview(body string) string {
	var out, prose strings.Builder
	flush := func() {
		text := prose.String()
		for _, mark := range toolMarkdownMarks {
			text = mark.ReplaceAllString(text, "$1")
		}
		out.WriteString(toolQuotePrefix.ReplaceAllString(text, ""))
		prose.Reset()
	}
	for _, p := range sekaiParts(body) {
		switch p.kind {
		case "reply":
			continue
		case "", "format":
			prose.WriteString(p.text)
		case "mention":
			prose.WriteString(mentionDisplay(p))
		default:
			// Literal code/unknown syntax and attachment names keep their contents.
			// Do not strip punctuation inside them or fetch media for a result card.
			flush()
			out.WriteString(readableMessage(p.raw))
		}
	}
	flush()
	preview := strings.TrimSpace(out.String())
	if preview == "" {
		return strings.TrimSpace(readableMessage(body))
	}
	return preview
}

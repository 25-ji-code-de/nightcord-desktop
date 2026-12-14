package desktop

import (
	"net/url"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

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
		if _, n := messageUnit(text[i:]); n > 0 {
			out.WriteString(text[i : i+n])
			i += n
			continue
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

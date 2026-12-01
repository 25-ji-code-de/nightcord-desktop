package desktop

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
)

type completionOption struct {
	label, detail, insertion string
	person                   *member
	emoji                    *emoji
	sticker                  *sticker
	candidate                *mentionCandidate
}

func (a *desktop) mentionOptions() []member {
	frame := a.frameMessages()
	if frame != nil && frame.optionsReady {
		return frame.options
	}
	var options []member
	for _, candidate := range a.mentionCandidates() {
		options = append(options, candidate.member)
	}
	if frame != nil {
		frame.options, frame.optionsReady = options, true
	}
	return options
}

func (a *desktop) completionOptions() []completionOption {
	return a.pickerOptions(a.completion.kind, a.completion.query, a.pickerCategory)
}
func (a *desktop) pickerOptions(kind, query, category string) []completionOption {
	var out []completionOption
	q := strings.ToLower(query)
	if kind == "emoji" {
		for i := range emojis {
			e := &emojis[i]
			if q == "" && category != "" && e.Category != category {
				continue
			}
			if strings.Contains(e.name, q) || strings.Contains(mediaCategoryName(e.Category), q) || strings.Contains(e.unicode, q) {
				out = append(out, completionOption{label: ":" + e.name + ":", detail: e.description, insertion: ":" + e.name + ": ", emoji: e})
			}
		}
	} else if kind == "sticker" {
		for i := range a.stickers {
			s := &a.stickers[i]
			if q == "" && category != "" && s.category != category {
				continue
			}
			if category, term, ok := strings.Cut(q, "_"); ok {
				if strings.ToLower(s.category) != category || !strings.Contains(s.search, term) {
					continue
				}
			} else if !strings.Contains(s.search, q) {
				continue
			}
			out = append(out, completionOption{label: s.label, detail: s.category, insertion: "[" + s.code + "] ", sticker: s})
		}
	} else if kind == "mention" {
		for _, group := range a.mentionGroups(q) {
			for _, candidate := range group.members {
				m := candidate.member
				if !strings.HasPrefix(strings.ToLower(m.name), q) {
					continue
				}
				out = append(out, completionOption{label: m.name, detail: candidate.detail, insertion: "@" + m.name + " ", person: &m, candidate: &candidate})
			}
		}
	}
	// Emoji search uses the same prefix-first order as the web picker.
	sort.SliceStable(out, func(i, j int) bool {
		left := strings.TrimPrefix(strings.ToLower(out[i].label), ":")
		right := strings.TrimPrefix(strings.ToLower(out[j].label), ":")
		lp, rp := strings.HasPrefix(left, q), strings.HasPrefix(right, q)
		if lp != rp {
			return lp
		}
		if kind == "emoji" && q != "" {
			return left < right
		}
		return false
	})
	limit := 100
	if kind == "sticker" && strings.Contains(q, "_") {
		limit = 500
	}
	if q != "" && kind != "mention" && len(out) > limit {
		out = out[:limit]
	}
	return out
}

func completionAt(text string, start, end int) completionState {
	r := []rune(text)
	if start != end || end < 0 || end > len(r) {
		return completionState{}
	}
	// Match the web shortcode boundary: a URL scheme, clock time or a
	// completed :name: must not start another picker. Explicit :: also works.
	for i := end - 1; i >= 0; i-- {
		if r[i] == ':' {
			if i > 0 && r[i-1] == ':' {
				return completionState{kind: "emoji", query: string(r[i+1 : end]), start: i - 1, end: end}
			}
			if i == 0 || unicode.IsSpace(r[i-1]) || strings.ContainsRune("([{\"':", r[i-1]) {
				return completionState{kind: "emoji", query: string(r[i+1 : end]), start: i, end: end}
			}
			break
		}
		if !unicode.IsLetter(r[i]) && !unicode.IsNumber(r[i]) && !strings.ContainsRune("_+-", r[i]) {
			break
		}
	}
	for i := end - 1; i >= 0; i-- {
		if unicode.IsSpace(r[i]) {
			break
		}
		if r[i] == '@' && (i == 0 || !mentionWord(r[i-1])) {
			return completionState{kind: "mention", query: string(r[i+1 : end]), start: i, end: end}
		}
		if r[i] == '[' {
			return completionState{kind: "sticker", query: string(r[i+1 : end]), start: i, end: end}
		}
		if r[i] == ']' {
			break
		}
	}
	return completionState{}
}

func (a *desktop) syncCompletion(start, end int) bool {
	if a.completionText == a.draft && a.completionStart == start && a.completionEnd == end {
		return false
	}
	a.completionText, a.completionStart, a.completionEnd = a.draft, start, end
	a.completion = completionAt(a.draft, start, end)
	if a.completion.kind == "sticker" {
		a.loadStickers()
	}
	return true
}

func (a *desktop) openCompletion(kind string, c *ui.Context) {
	if a.completion.kind == kind {
		a.completion = completionState{}
		return
	}
	a.completion = completionState{kind: kind, start: a.completionStart, end: a.completionEnd}
	a.pickerCategory = ""
	if kind == "sticker" {
		a.loadStickers()
		r := []rune(a.draft)
		start := max(0, min(a.completionStart, len(r)))
		end := max(start, min(a.completionEnd, len(r)))
		if token := completionAt(a.draft, start, end); token.kind == "sticker" {
			a.completion = token
		} else {
			a.draft = string(r[:start]) + "[]" + string(r[end:])
			caret := start + 1
			a.pendingCaret = &caret
			a.completion = completionState{kind: "sticker", start: start, end: caret}
			a.completionText, a.completionStart, a.completionEnd = a.draft, caret, caret
		}
	}
	a.composer.Focus(c)
}

func (a *desktop) chooseCompletion(option completionOption, c *ui.Context) {
	a.cacheMediaOption(option)
	r := []rune(a.draft)
	start := max(0, min(a.completion.start, len(r)))
	end := max(start, min(a.completion.end, len(r)))
	if a.completion.kind == "sticker" && end < len(r) && r[end] == ']' {
		end++
	}
	a.draft = string(r[:start]) + option.insertion + string(r[end:])
	caret := start + len([]rune(option.insertion))
	a.pendingCaret = &caret
	a.completionText, a.completionStart, a.completionEnd = a.draft, caret, caret
	if option.person != nil {
		a.draftMentions[option.person.name] = option.person.id
	}
	a.completion = completionState{}
	a.mentionPicker = false
	a.drawerOpen = false
	a.panel = "chat"
	a.composer.Focus(c)
}

func (a *desktop) insertMention(m member, c *ui.Context) {
	start, end := a.completionStart, a.completionEnd
	// Sidebar/profile actions share the typed @ token's replacement range,
	// even after focus has moved away from the composer.
	if token := completionAt(a.draft, start, end); token.kind == "mention" {
		start, end = token.start, token.end
	}
	a.completion = completionState{kind: "mention", start: start, end: end}
	prefix := ""
	r := []rune(a.draft)
	if start > 0 && start <= len(r) && !unicode.IsSpace(r[start-1]) {
		prefix = " "
	}
	a.chooseCompletion(completionOption{insertion: prefix + "@" + m.name + " ", person: &m}, c)
}

func mentionWord(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-'
}

func (a *desktop) mentionAt(body string, i int) (member, int) {
	if body[i] != '@' {
		return member{}, 0
	}
	if i > 0 {
		prev, _ := utf8.DecodeLastRuneInString(body[:i])
		if mentionWord(prev) {
			return member{}, 0
		}
	}
	for _, m := range a.mentionOptions() {
		token := "@" + m.name
		if !strings.HasPrefix(body[i:], token) {
			continue
		}
		next, _ := utf8.DecodeRuneInString(body[i+len(token):])
		if mentionWord(next) {
			continue
		}
		return m, len(token)
	}
	return member{}, 0
}

func (a *desktop) messageMentions(body string) ([]string, bool) {
	body = alertLiterals.ReplaceAllString(body, "")
	var ids []string
	everyone := false
	seen := map[string]bool{}
	for i := 0; i < len(body); {
		if p, n := sekaiAt(body[i:]); n > 0 {
			if p.kind == "mention" {
				kind := strings.ToLower(p.desc["type"])
				if kind == "all" {
					everyone = true
				} else if (kind == "user" || kind == "ai" || kind == "") && p.text != "" && !seen[p.text] {
					ids = append(ids, p.text)
					seen[p.text] = true
				}
			}
			i += n
			continue
		}
		if n := literalLength(body[i:]); n > 0 {
			i += n
			continue
		}
		if body[i] == '[' {
			if _, n := legacySekaiAt(body[i:]); n > 0 {
				i += n
				continue
			}
		}
		m, n := a.mentionAt(body, i)
		if n > 0 {
			if m.id == "everyone" {
				everyone = true
			} else if !seen[m.id] {
				ids = append(ids, m.id)
				seen[m.id] = true
			}
			i += n
		} else {
			_, n = utf8.DecodeRuneInString(body[i:])
			i += n
		}
	}
	return ids, everyone
}

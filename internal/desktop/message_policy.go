package desktop

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/text/unicode/norm"
)

func policyBody(text string) string {
	var b strings.Builder
	for _, p := range sekaiParts(text) {
		switch p.kind {
		case "", "text", "format", "code":
			b.WriteString(p.text)
		case "reply", "mention", "stamp", "image", "files", "embed":
		default:
			b.WriteString(p.raw)
		}
	}
	return strings.TrimSpace(strings.NewReplacer(`\n`, "\n", `\r`, " ", `\t`, " ").Replace(b.String()))
}

func policyGraphemes(text string) []string {
	var s segmenter.Segmenter
	_ = s.InitWithString(text)
	out := []string{}
	for it := s.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		part := text[g.OffsetInBytes : g.OffsetInBytes+g.LengthInBytes]
		if len(out) > 0 && strings.HasSuffix(out[len(out)-1], "\u200d") && policyEmoji(part) {
			out[len(out)-1] += part
		} else {
			out = append(out, part)
		}
	}
	return out
}

func policyEmoji(text string) bool {
	if strings.ContainsRune(text, '\u20e3') {
		return true
	}
	for _, r := range text {
		for _, span := range policyEmojiRanges {
			if r >= span[0] && r <= span[1] {
				return true
			}
		}
	}
	return false
}

func analyzeMessage(text string) (length, emojis, lines int, reason string) {
	body := policyBody(text)
	braille := 0
	lines = strings.Count(body, "\n") + 1
	for _, g := range policyGraphemes(body) {
		if strings.TrimSpace(g) == "" {
			continue
		}
		length++
		if policyEmoji(g) {
			emojis++
		}
		all := true
		for _, r := range g {
			if r < 0x2800 || r > 0x28ff {
				all = false
			}
		}
		if all {
			braille++
		}
	}
	switch {
	case length >= 80 && (emojis*10 >= length || emojis >= 15):
		reason = "表情较多的长消息"
	case braille >= 20 && braille*10 >= length*4:
		reason = "字符画"
	case lines > 6 || length >= 180:
		reason = "较长的消息"
	}
	return
}

func messageFingerprint(text string) string {
	var b strings.Builder
	for _, p := range sekaiParts(text) {
		switch p.kind {
		case "reply", "mention":
		case "", "text", "format", "code":
			b.WriteString(p.text)
		default:
			if p.desc["library"] == "true" {
				b.WriteString(p.raw)
				continue
			}
			kind := p.kind
			if kind == "stamp" && p.desc["custom"] == "true" {
				kind = "sticker"
			}
			b.WriteString(kind + ":" + p.text)
		}
	}
	value := strings.ToLower(norm.NFKC.String(strings.NewReplacer(`\n`, " ", `\r`, " ", `\t`, " ").Replace(b.String())))
	prose := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return r
		}
		return -1
	}, value)
	if prose != "" {
		value = prose
	} else {
		value = ""
		for _, g := range policyGraphemes(b.String()) {
			if policyEmoji(g) {
				value += g
			}
		}
	}
	return shortestRepeat(value)
}

func shortestRepeat(value string) string {
	units := utf16.Encode([]rune(value))
	for size := 1; size <= min(16, len(units)/2); size++ {
		if len(units)%size != 0 {
			continue
		}
		same := true
		for i, u := range units {
			if u != units[i%size] {
				same = false
				break
			}
		}
		if same {
			return string(utf16.Decode(units[:size]))
		}
	}
	return value
}

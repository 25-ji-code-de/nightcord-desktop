// Text spacing adapted from pangu.js 7.2.0 (Vinta, MIT).
// See licenses/pangu.txt and the fixed main@336554a oracle fixtures.
package desktop

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Keep the reference's ordered substitutions; a single CJK/Latin boundary
// pass would change paths, quoted text and mathematical operators differently.
type panguRule struct {
	pattern     *regexp.Regexp
	replacement string
	accept      func(string, []int) bool
}

func (r panguRule) apply(text string) string {
	if r.accept == nil {
		return r.pattern.ReplaceAllString(text, r.replacement)
	}
	return panguReplace(text, r.pattern, func(text string, m []int) string {
		if !r.accept(text, m) {
			return text[m[0]:m[1]]
		}
		return string(r.pattern.ExpandString(nil, r.replacement, text, m))
	})
}
func panguReplace(text string, re *regexp.Regexp, replace func(string, []int) string) string {
	matches := re.FindAllStringSubmatchIndex(text, -1)
	if len(matches) == 0 {
		return text
	}
	var out strings.Builder
	last := 0
	for _, m := range matches {
		out.WriteString(text[last:m[0]])
		out.WriteString(replace(text, m))
		last = m[1]
	}
	out.WriteString(text[last:])
	return out.String()
}
func panguIsCJK(r rune) bool { return panguCJKPattern.MatchString(string(r)) }
func panguIsANS(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
func panguNextCJKOrANS(s string, m []int) bool {
	r, _ := utf8.DecodeRuneInString(s[m[1]:])
	return panguIsCJK(r) || panguIsANS(r)
}
func panguNextCJK(s string, m []int) bool {
	r, _ := utf8.DecodeRuneInString(s[m[1]:])
	return panguIsCJK(r)
}
func panguNotMemberCall(s string, m []int) bool {
	before := s[:m[3]]
	for len(before) > 0 && panguIsANS(rune(before[len(before)-1])) {
		before = before[:len(before)-1]
	}
	return !strings.HasSuffix(before, ".")
}

type panguPlaceholders struct {
	prefix, suffix string
	items          []string
}

func (p *panguPlaceholders) store(value string) string {
	p.items = append(p.items, value)
	return p.prefix + strconv.Itoa(len(p.items)-1) + p.suffix
}
func (p *panguPlaceholders) restore(text string) string {
	pattern := regexp.MustCompile(regexp.QuoteMeta(p.prefix) + `([0-9]+)` + regexp.QuoteMeta(p.suffix))
	return panguReplace(text, pattern, func(s string, m []int) string {
		n, _ := strconv.Atoi(s[m[2]:m[3]])
		if n < len(p.items) {
			return p.items[n]
		}
		return ""
	})
}

var (
	panguCJKPattern         = regexp.MustCompile(`[` + panguCJK + `]`)
	panguBacktickPattern    = regexp.MustCompile("`([^`]+)`")
	panguHTMLPattern        = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9]*(?:[` + messageJSSpace + `]+[^>]*)?>`)
	panguHTMLAttribute      = regexp.MustCompile(`(\w+)="([^"]*)"`)
	panguSingleQuotePattern = regexp.MustCompile(`'[` + panguCJK + `]+'`)
	panguCompoundPattern    = regexp.MustCompile(`\b(?:[A-Za-z0-9]*[a-z][A-Za-z0-9]*-[A-Za-z0-9]+|[A-Za-z0-9]+-[A-Za-z0-9]*[a-z][A-Za-z0-9]*|[A-Za-z]+-[0-9]+|[A-Za-z]+[0-9]+-[A-Za-z0-9]+)(?:-[A-Za-z0-9]+)*\b`)
	panguHyphenPattern      = regexp.MustCompile(`([A-Za-z])(-)([A-Za-z0-9])|([A-Za-z]+[0-9]+)(-)([0-9])|([0-9])(-)([A-Za-z])`)
	panguPathHash           = regexp.MustCompile(`([^/])([` + panguCJK + `])(#[A-Za-z0-9]+)$`)
	panguBracketPatterns    = []*regexp.Regexp{regexp.MustCompile(`<([^<>]*)>`), regexp.MustCompile(`\(([^()]*)\)`), regexp.MustCompile(`\[([^\[\]]*)\]`), regexp.MustCompile(`\{([^{}]*)\}`)}
)

func panguText(text string) string {
	if utf16Length(text) <= 1 || !panguCJKPattern.MatchString(text) {
		return text
	}
	backticks := panguPlaceholders{prefix: "\uE004BACKTICK_CONTENT_", suffix: "\uE005"}
	text = panguReplace(text, panguBacktickPattern, func(s string, m []int) string { return "`" + backticks.store(s[m[2]:m[3]]) + "`" })
	hasHTML := strings.Contains(text, "<")
	html := panguPlaceholders{prefix: "\uE000HTML_TAG_PLACEHOLDER_", suffix: "\uE001"}
	text = panguHTMLPattern.ReplaceAllStringFunc(text, func(tag string) string {
		tag = panguReplace(tag, panguHTMLAttribute, func(s string, m []int) string { return s[m[2]:m[3]] + `="` + panguText(s[m[4]:m[5]]) + `"` })
		return html.store(tag)
	})
	for _, rule := range []panguRule{panguEllipsis, panguCJKPunctuation, panguANSPunctuation, panguCJKTilde, panguTildeEquals, panguCJKPeriod, panguANSPeriod, panguANSColon, panguWideColon, panguCJKQuote, panguQuoteCJK, panguQuoteSpaces, panguClosingQuoteANS, panguCJKQuoteANS, panguPossessive} {
		text = rule.apply(text)
	}
	singleQuotes := panguPlaceholders{prefix: "\uE030SINGLE_QUOTE_CJK_PLACEHOLDER_", suffix: "\uE031"}
	text = panguSingleQuotePattern.ReplaceAllStringFunc(text, singleQuotes.store)
	text = panguCJKSingleQuote.apply(text)
	text = panguSingleQuoteCJK.apply(text)
	text = singleQuotes.restore(text)
	slashes := strings.Count(text, "/")
	if utf16Length(text) >= 5 {
		text = panguPairedHash.apply(text)
	}
	if slashes <= 1 {
		text = panguCJKHash.apply(text)
		text = panguHashCJK.apply(text)
	} else {
		text = panguPathHash.ReplaceAllString(text, "$1$2 $3")
	}
	compounds := panguPlaceholders{prefix: "\uE010COMPOUND_WORD_PLACEHOLDER_", suffix: "\uE011"}
	text = panguCompoundPattern.ReplaceAllStringFunc(text, compounds.store)
	for _, rule := range []panguRule{panguLetterOperatorCJK, panguCJKOperator, panguOperatorCJK, panguANSOperator} {
		text = rule.apply(text)
	}
	text = panguReplace(text, panguHyphenPattern, func(s string, m []int) string {
		for group := 1; group <= 7; group += 3 {
			if m[group*2] < 0 {
				continue
			}
			next := s[m[(group+2)*2]:m[(group+2)*2+1]]
			if next[0] >= 'a' && next[0] <= 'z' {
				return s[m[0]:m[1]]
			}
			return s[m[group*2]:m[group*2+1]] + " - " + next
		}
		return s[m[0]:m[1]]
	})
	for _, rule := range []panguRule{panguCJKLessANS, panguANSLessCJK, panguANSLessANS, panguCJKGreaterANS, panguANSGreaterCJK, panguANSGreaterANS, panguAbsolutePath, panguRelativePath, panguWindowsPath, panguAbsolutePathCJK, panguRelativePathCJK} {
		text = rule.apply(text)
	}
	if slashes == 1 {
		paths := panguPlaceholders{prefix: "\uE020FILE_PATH_PLACEHOLDER_", suffix: "\uE021"}
		text = panguFilePathPattern.ReplaceAllStringFunc(text, paths.store)
		for _, rule := range []panguRule{panguCJKSlash, panguCJKANSSlash, panguANSCJKSlash, panguANSSlash} {
			text = rule.apply(text)
		}
		text = paths.restore(text)
	}
	text = compounds.restore(text)
	for _, rule := range []panguRule{panguCJKOpening, panguClosingCJK, panguCurlyQuoteLeft, panguCurlyQuoteRight, panguANSOpening, panguClosingANS, panguCJKANS, panguANSCJK, panguPercentLetter, panguMiddleDot} {
		text = rule.apply(text)
	}
	for _, pattern := range panguBracketPatterns {
		text = panguReplace(text, pattern, func(s string, m []int) string {
			return s[m[0]:m[0]+1] + strings.Trim(s[m[2]:m[3]], " ") + s[m[1]-1:m[1]]
		})
	}
	if hasHTML {
		text = html.restore(text)
	}
	return backticks.restore(text)
}

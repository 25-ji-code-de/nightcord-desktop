package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
	"golang.org/x/text/unicode/norm"
	"hash/fnv"
	"strings"
	"unicode"
	"unicode/utf16"
)

type messageFolds struct {
	signature uint64

	scope       string
	open        map[string]bool
	groups      map[int]*repeatFold
	visibleRows map[int]ui.Handle
}
type repeatFold struct {
	key, content string
	first, units int
	last         int64
	ids          []int
	actors       map[string]bool
	active       bool
	rows         []message
}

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
func similarMessages(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	left, right := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	if min(len(left), len(right)) < 40 || float64(min(len(left), len(right)))/float64(max(len(left), len(right))) < .9 {
		return false
	}
	grams := func(s []uint16) map[[3]uint16]bool {
		m := map[[3]uint16]bool{}
		for i := 0; i+2 < len(s); i++ {
			m[[3]uint16{s[i], s[i+1], s[i+2]}] = true
		}
		return m
	}
	x, y := grams(left), grams(right)
	overlap := 0
	for g := range x {
		if y[g] {
			overlap++
		}
	}
	return float64(2*overlap)/float64(len(x)+len(y)) >= .92
}
func (a *desktop) prepareFolds(scope string, rows []message) {
	f := &a.folds
	if f.scope != scope {
		*f = messageFolds{scope: scope, open: map[string]bool{}}
	}
	var timestamps map[int]int64
	if strings.HasPrefix(scope, "managed:") {
		timestamps = make(map[int]int64, len(a.managedChat.messages))
		for _, m := range a.managedChat.messages {
			timestamps[int(m.Seq)] = m.Timestamp
		}
	}
	hash := fnv.New64a()
	for _, m := range rows {
		fmt.Fprintf(hash, "%d:%s:%s:%v:%v:%d;", m.id, m.author.id, m.body, m.sender != nil, m.system, timestamps[m.id])
	}
	signature := hash.Sum64()
	if f.signature == signature {
		return
	}
	f.signature = signature
	f.groups = map[int]*repeatFold{}
	groups := []*repeatFold{}
	for _, m := range rows {
		if m.system || m.id <= 0 || m.sender != nil || m.author.id == "" || f.groups[m.id] != nil {
			continue
		}
		content := messageFingerprint(m.body)
		if content == "" {
			continue
		}
		timestamp := int64(m.id)
		if value, ok := timestamps[m.id]; ok {
			timestamp = value
		}
		units := utf16Length(content)
		var g *repeatFold
		for i := len(groups) - 1; i >= 0; i-- {
			v := groups[i]
			if v.last > timestamp-60000 && v.last <= timestamp && (v.content == content || units >= 40 && v.units >= 40 && similarMessages(v.content, content)) {
				g = v
				break
			}
		}
		if g == nil {
			g = &repeatFold{key: fmt.Sprint("group:", m.id), content: content, first: m.id, units: units, actors: map[string]bool{}}
			groups = append(groups, g)
		}
		g.last = timestamp
		g.ids = append(g.ids, m.id)
		g.actors[m.author.id] = true
		// Main keeps an activated group active. Once the threshold has been
		// crossed, further arrivals need only update its visible count/actors.
		if !g.active {
			g.rows = append(g.rows, message{id: int(timestamp), author: m.author})
			actors := map[string]bool{}
			count := 0
			for _, v := range g.rows {
				if int64(v.id) > timestamp-60000 {
					count++
					actors[v.author.id] = true
				}
			}
			g.active = count >= 8 && len(actors) >= 4
			if g.active {
				g.rows = nil
			}
		}
		f.groups[m.id] = g
	}
}

// Main leaves a newly active repeat cluster open while the reader is using
// a control or selecting text in one of its messages. Query last frame's
// stable row handles before hidden rows disappear from the native list.
func (a *desktop) preserveFoldInteraction(c *ui.Context) {
	for id, handle := range a.folds.visibleRows {
		if g := a.folds.groups[id]; g != nil && g.active && handle.FocusWithin(c) {
			a.folds.open[g.key] = true
		}
	}
	clear(a.folds.visibleRows)
}
func (a *desktop) trackFoldInteraction(row ui.Element, id int) {
	handle := ui.Local(row, "fold-focus", func() ui.Handle { return ui.Handle{} })
	row.Bind(handle)
	if a.folds.visibleRows == nil {
		a.folds.visibleRows = map[int]ui.Handle{}
	}
	a.folds.visibleRows[id] = *handle
}

func (a *desktop) foldRow(c *ui.Context, id int, render func()) {
	g := a.folds.groups[id]
	if a.devFeatures || g == nil || !g.active {
		render()
		return
	}
	if a.highlightID == id || a.managedChat.jump.highlight == int64(id) {
		a.folds.open[g.key] = true
	}
	if g.first == id {
		label := fmt.Sprintf("%d 条相似消息 · %d 人 · ", len(g.ids), len(g.actors))
		if a.folds.open[g.key] {
			label += "收起"
		} else {
			label += "展开"
		}
		ui.Column(c.Key("repeat-summary")).FillWidth().MinWidth(0).Margin(6, 12, 6, 56).Padding(0, 0, 0, 10).BorderWidth(0, 0, 0, 2).BorderColor(alpha(a.theme.Accent, .5)).Children(func() {
			ui.Button(c, label).Expanded(a.folds.open[g.key]).AlignSelf(ui.Start).MaxWidthPercent(100).MinHeight(44).Padding(8, 4).Background(ui.Transparent).Border(0, ui.Transparent).Radius(a.radius(4)).FontSize(13).TextAlign(ui.Start).FocusRingColor(a.theme.Accent).FocusRingOffset(2).OnClick(func() { a.folds.open[g.key] = !a.folds.open[g.key] })
		})
	}
	if a.folds.open[g.key] {
		render()
	}
}
func (a *desktop) foldedBody(c *ui.Context, id int, text string, render func()) {
	_, _, _, reason := analyzeMessage(text)
	if a.devFeatures || reason == "" {
		render()
		return
	}
	key := fmt.Sprint("message:", id)
	if a.folds.open == nil {
		a.folds.open = map[string]bool{}
	}
	if a.highlightID == id || a.managedChat.jump.highlight == int64(id) {
		a.folds.open[key] = true
	}
	open := a.folds.open[key]
	label := reason + " · 展开"
	if open {
		label = reason + " · 收起"
	}
	ui.Column(c.Key(key)).FillWidth().MinWidth(0).Padding(0, 0, 0, 10).BorderWidth(0, 0, 0, 2).BorderColor(alpha(a.theme.Accent, .5)).Children(func() {
		ui.ButtonBase(c).Label(label).Expanded(open).MinHeight(44).FillWidth().Padding(8, 4).Radius(a.radius(4)).FocusRingColor(a.theme.Accent).OnClick(func() { a.folds.open[key] = !a.folds.open[key] }).Children(func() {
			prefix := "▸ "
			if open {
				prefix = "▾ "
			}
			ui.Text(c, prefix+label).FontSize(13)
		})
		if open {
			render()
		} else {
			g := policyGraphemes(strings.Join(strings.Fields(policyBody(text)), " "))
			ui.Text(c, strings.Join(g[:min(60, len(g))], "")).FontSize(13).TextColor(alpha(a.theme.Text, .75)).MaxLines(2).Margin(4, 0, 0, 0).FillWidth()
		}
	})
}

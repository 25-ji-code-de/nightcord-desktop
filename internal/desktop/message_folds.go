package desktop

import (
	"fmt"
	"hash/fnv"
	"strings"

	"github.com/egoist/mygo/ui"
)

type messageFolds struct {
	signature uint64

	scope       string
	open        map[string]bool
	groups      map[int]*repeatFold
	visibleRows map[int]ui.Handle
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
	f.groups = buildFoldGroups(rows, timestamps)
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
		ui.ButtonBase(c).Label(label).Expanded(open).MinHeight(44).FillWidth().Padding(8, 4).Justify(ui.Start).AlignItems(ui.Start).Radius(a.radius(4)).FocusRingColor(a.theme.Accent).FocusRingOffset(2).OnClick(func() { a.folds.open[key] = !a.folds.open[key] }).Children(func() {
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

package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/go-text/typesetting/segmenter"
)

// Inline objects give the masking tape its own height and texture without
// painting over neighboring lines or making the hidden glyphs visible. One
// grapheme per object retains wrapping, selection mapping and keyboard links.
func (a *desktop) spoilerText(c *ui.Context, text, key string) ui.Element {
	revealed := a.revealed[key]
	label := "显示剧透"
	if revealed {
		label = "隐藏剧透"
	}
	link := ui.Text(c, "").Label(label).Role(ui.RoleButton).TabStop(true).Cursor(ui.CursorPointer).OnClick(func() { a.revealed[key] = !a.revealed[key] })
	state := ui.Local(link, "reveal", func() spoilerReveal { return spoilerReveal{shown: revealed} })
	if state.shown != revealed {
		state.shown, state.started = revealed, c.Now()
	}
	if revealed {
		if !state.started.IsZero() && !c.Preferences().ReduceMotion {
			progress := min(float32(1), max(float32(0), float32(c.Now().Sub(state.started))/float32(300*time.Millisecond)))
			link.Opacity(.5 + .5*ui.CubicBezier(0, 0, .58, 1)(progress))
			if progress < 1 {
				c.AnimationFrame()
			}
		}
		a.collectText(text)
		link.TextBackground(alpha(a.theme.Accent, .15)).FontWeight(500).Children(func() { ui.Text(c, text) })
		return link
	}
	size := messageFontSize(c)
	r := renderedMessage{objects: map[int]inlineImage{}}
	var seg segmenter.Segmenter
	_ = seg.InitWithString(text)
	var pieces []string
	for it := seg.GraphemeIterator(); it.Next(); {
		g := it.Grapheme()
		pieces = append(pieces, text[g.OffsetInBytes:g.OffsetInBytes+g.LengthInBytes])
	}
	for i, piece := range pieces {
		if piece == "\n" {
			r.spans = append(r.spans, ui.Span{Text: "\n"})
			r.originals = append(r.originals, piece)
			continue
		}
		width, _ := c.MeasureText(0, ui.Span{Text: piece, Size: size, Weight: 500})
		first, last := i == 0 || pieces[i-1] == "\n", i == len(pieces)-1 || pieces[i+1] == "\n"
		if first {
			width += 5
		}
		if last {
			width += 5
		}
		index := len(r.originals)
		r.originals = append(r.originals, piece)
		r.spans = append(r.spans, ui.Span{Text: "\ufffc", ObjectWidth: width, ObjectHeight: size * .95, ObjectDescent: size * .25})
		r.objects[index] = inlineImage{decoration: &inlineDecoration{paint: func(p *ui.Painter, box ui.Rect) {
			base, stripe := ui.Hex("#2A2635"), ui.Hex("#332E42")
			border := alpha(a.theme.Accent, .2)
			if link.Hovered() {
				base, stripe, border = ui.Hex("#322D40"), ui.Hex("#3E3750"), alpha(a.theme.Accent, .6)
			}
			radius := a.radius(4)
			corners := [4]float32{}
			if first {
				corners[0], corners[3] = radius, radius
			}
			if last {
				corners[1], corners[2] = radius, radius
			}
			p.FillRadii(box, corners, base)
			p.Clip(box, 0, func() {
				// A common canvas phase keeps stripes continuous between graphemes.
				period := float32(12 * math.Sqrt2)
				start := float32(math.Floor(float64((box.X+box.Y)/period)))*period - box.Y - box.H
				for x := start; x < box.X+box.W+box.H; x += period {
					p.StrokePolyline([][2]float32{{x, box.Y + box.H}, {x + box.H, box.Y}}, 6, stripe)
				}
			})
			p.Line(box.X, box.Y+.5, box.X+box.W, box.Y+.5, 1, border)
			p.Line(box.X, box.Y+box.H-.5, box.X+box.W, box.Y+box.H-.5, 1, border)
			if first {
				p.Line(box.X+.5, box.Y+radius, box.X+.5, box.Y+box.H-radius, 1, border)
			}
			if last {
				p.Line(box.X+box.W-.5, box.Y+radius, box.X+box.W-.5, box.Y+box.H-radius, 1, border)
			}
		}}}
	}
	a.collectInline(r)
	link.Children(func() { ui.RichText(c, r.spans...).DrawObjects(r.draw) })
	return link
}

type spoilerReveal struct {
	shown   bool
	started time.Time
}

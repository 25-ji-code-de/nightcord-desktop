package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
)

// Only residual text reaches this function; a Code token or fenced code never
// becomes a quote. Each quoted line follows renderer.css's blockquote rule.
func (a *desktop) quotedText(c *ui.Context, text, key string) {
	ui.Column(c).MinWidth(0).Children(func() {
		fence := false
		var plain strings.Builder
		flush := func() {
			if plain.Len() == 0 {
				return
			}
			value := strings.TrimSuffix(plain.String(), "\n")
			ui.RichText(c).FontSize(messageFontSize(c)).LineHeight(1.6).Selectable().Children(func() { a.inlineMarkdown(c, value, key, 0) })
			plain.Reset()
		}
		for i, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "```") {
				fence = !fence
			}
			if !fence && strings.HasPrefix(line, "> ") {
				flush()
				quote := strings.TrimPrefix(line, "> ")
				ui.Column(c.Key(i)).Label("引用块").Margin(10, 0).Padding(8, 16).BorderWidth(0, 0, 0, 4).BorderColor(a.theme.Accent).Background(alpha(a.theme.Accent, .08)).Radius(0, a.radius(8), a.radius(8), 0).TextColor(ui.Hex("#EEEFF1")).Children(func() {
					ui.RichText(c).FontSize(messageFontSize(c)).LineHeight(1.6).Selectable().Children(func() { a.inlineMarkdown(c, quote, key, 0) })
				})
			} else {
				plain.WriteString(line)
				plain.WriteByte('\n')
			}
		}
		flush()
	})
}

package desktop

import "github.com/egoist/mygo/ui"

func alpha(color ui.Color, opacity float32) ui.Color { color.A = uint8(opacity * 255); return color }

func (a *desktop) filterTab(c *ui.Context, label string, selected bool, click func()) ui.Element {
	b := a.toolFocus(ui.Button(c, label)).Height(40).Padding(8, 0).FontSize(13).Radius(0).Background(ui.Transparent).Border(0, ui.Transparent).TextColor(a.theme.TextMuted).Transition(hoverMotion(120)).OnClick(click)
	if selected || b.Hovered() {
		b.TextColor(a.theme.Text)
	}
	if selected {
		b.TextColor(a.theme.Text).BorderWidth(0, 0, 2, 0).BorderColor(a.theme.Accent)
	}
	return b
}

func (a *desktop) iconButton(c *ui.Context, key, icon, label string, size, glyph float32) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(size, size).Shrink(0).Center().Radius(a.radius(size / 2)).TextColor(a.theme.TextMuted).Transition(hoverMotion(200))
	if b.Hovered() {
		b.Background(a.theme.SurfaceHover).TextColor(a.theme.Text)
	}
	return b.Children(func() { ui.Icon(c, icons[icon]).Size(glyph, glyph) })
}

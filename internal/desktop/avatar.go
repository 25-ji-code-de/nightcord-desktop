package desktop

import (
	"github.com/egoist/mygo/ui"
)

func (a *desktop) avatar(c *ui.Context, m member, size float32) {
	fontSize := size * .45
	if size <= 36 {
		fontSize = 14
	}
	if a.mobile && size == 28 {
		fontSize = 12
	}
	a.avatarText(c, m, size, fontSize)
}

func (a *desktop) avatarText(c *ui.Context, m member, size, fontSize float32) {
	if source := safeAvatarURL(m.profile.AvatarURL); source != "" {
		src, err := a.localOrNetworkImage(c, source, 256)
		if src != nil {
			ui.Image(c, src).Label("图片头像 "+m.name).Role(ui.RoleImage).Fit(ui.Cover).Size(size, size).Shrink(0).Radius(a.radius(size / 2))
			return
		}
		if err == nil {
			ui.Box(c).Label("加载头像 "+m.name).Role(ui.RoleImage).Size(size, size).Shrink(0).Radius(a.radius(size / 2)).Background(m.color)
			return
		}
		// Main restores the text avatar on failure. Loading a new URL cannot
		// apply an earlier URL's failure to that new profile.
	}
	ui.Box(c).Label("文字头像 "+m.name).Role(ui.RoleImage).Size(size, size).Shrink(0).Radius(a.radius(size / 2)).Background(m.color).Center().Children(func() {
		ui.Text(c, m.initial).FontSize(fontSize).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
	})
}

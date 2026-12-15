package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Mouse dragging stays continuous; main uses 5% arrows and 10% page keys.
// SliderBase.Step would also quantize mouse input, unlike the web control.
func audioSliderKeys(slider ui.Element, adjust func(float64)) {
	for _, item := range []struct {
		key   ui.Key
		delta float64
	}{
		{ui.KeyLeft, -.05}, {ui.KeyDown, -.05}, {ui.KeyRight, .05}, {ui.KeyUp, .05}, {ui.KeyPageUp, .1}, {ui.KeyPageDown, -.1},
	} {
		slider.OnShortcut(0, item.key, func() { adjust(item.delta) })
	}
}

func (a *desktop) audioToggle(c *ui.Context, v audioCardView, music bool) ui.Element {
	b := ui.ButtonBase(c.Key("audio-toggle")).Bind(&v.local.toggle).Label(v.label() + "音频 " + v.title).Tooltip(v.label() + "音频").Disabled(!v.supported).OnClick(v.toggle).Padding(0).FocusRingColor(ui.Hex("#D1C1F2")).Transition(hoverMotion(100))
	if v.local.restore {
		v.local.restore = false
		v.local.toggle.Focus(c)
	}
	icon := "audio-play"
	if v.state.playing {
		icon = "audio-pause"
	} else if v.state.loading || v.state.opening {
		icon = "audio-stop"
	}
	if music {
		b.MinHeight(24).Grow(1).FillWidth().Radius(2).Background(ui.Hex("#333333")).TextColor(ui.Hex("#888888"))
		if v.state.playing {
			b.Background(ui.Hex("#FF5500")).TextColor(ui.Hex("#000000"))
		} else if b.Hovered() {
			b.Background(ui.Hex("#444444")).TextColor(ui.Hex("#FFFFFF"))
		}
		b.Children(func() { ui.Icon(c, icons[icon]).Size(14, 14) })
	} else {
		b.Width(52).FillHeight().Shrink(0).Radius(8, 0, 0, 8).BorderWidth(0, 1, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .05)).Gradient(ui.RGBA(255, 255, 255, .03), ui.Transparent, 180).TextColor(ui.Hex("#BBBBBB"))
		if v.state.playing {
			b.TextColor(ui.Hex("#A78BFA"))
		} else if b.Hovered() {
			b.TextColor(ui.Hex("#FFFFFF")).Background(ui.RGBA(255, 255, 255, .05))
		}
		b.Children(func() {
			ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons[icon]).Size(16, 16)
				color := ui.RGBA(255, 255, 255, .2)
				if v.state.playing {
					color = ui.Hex("#FF5500")
				}
				indicator := ui.Box(c).Size(4, 4).Radius(2).Background(color)
				if v.state.playing && v.state.visual.valid && !c.Preferences().ReduceMotion {
					rms := v.state.visual.rms
					if rms > .005 {
						scale := min(float32(1.5), 1+rms*1.5)
						indicator.Scale(scale, scale).Opacity(min(float32(1), .6+rms*2)).Shadow(0, 0, 2+rms*15, 0, color)
					}
				}
			})
		})
	}
	return b
}

func (a *desktop) audioProgress(c *ui.Context, v audioCardView, music bool) {
	ratio := float64(0)
	if v.state.duration > 0 {
		ratio = float64(v.state.position) / float64(v.state.duration)
	}
	s := ui.SliderBase(c.Key("audio-progress"), &ratio, 0, 1).Label("音频进度 " + v.title).Tooltip("拖动或使用方向键调整播放位置").FillWidth().MinWidth(0).Height(12).FocusRing(true).FocusRingColor(ui.Hex("#D1C1F2")).Disabled(!v.active || v.state.duration <= 0).OnChange(func() {
		if v.active && v.state.duration > 0 {
			v.playback.action("seek", time.Duration(ratio*float64(v.state.duration)))
		}
	})
	if music {
		s.Height(17).Background(ui.Hex("#151515")).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#222222"))
	}
	audioSliderKeys(s, func(delta float64) {
		if v.active && v.state.duration > 0 {
			v.playback.action("seek", time.Duration(max(float64(0), min(float64(1), ratio+delta))*float64(v.state.duration)))
		}
	})
	hover := s.Hovered()
	s.Draw(func(painter *ui.Painter, r ui.Rect) {
		if music {
			painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(ratio), H: r.H}, ui.RGBA(255, 255, 255, .05), 0)
			painter.Fill(ui.Rect{X: r.X + r.W*float32(ratio), Y: r.Y, W: 1, H: r.H}, ui.Hex("#FF5500"), 0)
			for y := float32(0); y < 3; y++ {
				painter.Fill(ui.Rect{X: r.X + r.W*float32(ratio) - 3 + y, Y: r.Y + y, W: 6 - 2*y, H: 1}, ui.Hex("#FF5500"), 0)
			}
		} else {
			h := float32(4)
			if hover {
				h = 6
			}
			track := ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}
			painter.Fill(track, ui.RGBA(0, 0, 0, .2), 2)
			track.W *= float32(ratio)
			painter.Fill(track, ui.Hex("#A78BFA"), 2)
		}
	})
}

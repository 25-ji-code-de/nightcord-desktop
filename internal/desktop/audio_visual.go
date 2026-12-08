package desktop

import "github.com/egoist/mygo/ui"

func drawAudioWave(p *ui.Painter, r ui.Rect, v audioVisual, playing bool) {
	var path ui.Path
	path.MoveTo(r.X, r.Y+r.H/2)
	if playing && v.valid {
		for i, sample := range v.wave {
			x := r.X + r.W*float32(i)/float32(len(v.wave))
			y := r.Y + (1+sample)*r.H/2
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
	}
	path.LineTo(r.X+r.W, r.Y+r.H/2)
	p.StrokePathGradient(&path, 1.5, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(167, 139, 250, 0), At: 0},
		{Color: ui.Hex("#A78BFA"), At: .1},
		{Color: ui.Hex("#A78BFA"), At: .9},
		{Color: ui.RGBA(167, 139, 250, 0), At: 1},
	}})
}

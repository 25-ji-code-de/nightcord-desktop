package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// main paints a 25% background over each previous oscilloscope frame.
// Replaying 24 frames bounds storage and leaves less than one 8-bit color
// level of omitted history (0.75^24). No PCM is retained after pause/unmount.
const audioWaveHistoryLimit = 24

type audioWaveHistory struct {
	waves       [audioWaveHistoryLimit]audioVisual
	next, count int
	at          time.Time
	full        bool
	path        ui.Path // reusable geometry scratch; never retained by the painter
}

func (h *audioWaveHistory) update(now time.Time, v audioVisual) {
	if !h.at.IsZero() && now.Sub(h.at) < time.Second/60 {
		return
	}
	h.at = now
	h.waves[h.next] = v
	h.next = (h.next + 1) % len(h.waves)
	if h.count == len(h.waves) {
		h.full = true
	} else {
		h.count++
	}
}

func (h *audioWaveHistory) draw(p *ui.Painter, r ui.Rect) {
	p.Clip(r, 0, func() {
		if h.full {
			p.Fill(r, ui.Hex("#352E46"), 0)
		} else {
			p.Fill(r, ui.Hex("#2F273F"), 0)
			drawAudioWave(p, r, audioVisual{}, false)
		}
		for i := 0; i < h.count; i++ {
			v := h.waves[(h.next-h.count+i+len(h.waves))%len(h.waves)]
			p.Fill(r, ui.RGBA(53, 46, 70, .25), 0)
			drawAudioWavePath(p, r, v, true, &h.path)
		}
	})
}

type audioWaveState struct {
	playback   *attachmentAudio
	history    *audioWaveHistory
	generation uint64
}

func audioWave(c *ui.Context, v audioCardView) {
	box := ui.Box(c).Grow(1).MinWidth(0).Height(20).Margin(0, 8, 0, 0).Label("音频波形 " + v.title)
	local := ui.Local(box, "afterglow", func() audioWaveState { return audioWaveState{} })
	generation := uint64(0)
	if v.playback != nil {
		generation = v.playback.visualGeneration
	}
	if local.playback != v.playback || local.generation != generation || !v.state.playing || !v.state.visual.valid || c.Preferences().ReduceMotion {
		local.history = nil
	}
	local.playback = v.playback
	local.generation = generation
	if v.state.playing && v.state.visual.valid && !c.Preferences().ReduceMotion {
		if local.history == nil {
			local.history = &audioWaveHistory{}
		}
		local.history.update(c.Now(), v.state.visual)
		c.After(time.Second / 60)
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if local.history != nil {
			local.history.draw(p, r)
		} else {
			p.Fill(r, ui.Hex("#2F273F"), 0)
			drawAudioWave(p, r, audioVisual{}, false)
		}
	})
}

func drawAudioWave(p *ui.Painter, r ui.Rect, v audioVisual, playing bool) {
	var path ui.Path
	drawAudioWavePath(p, r, v, playing, &path)
}

func drawAudioWavePath(p *ui.Painter, r ui.Rect, v audioVisual, playing bool, path *ui.Path) {
	path.Reset()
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
	p.StrokePathGradient(path, 1.5, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(167, 139, 250, 0), At: 0},
		{Color: ui.Hex("#A78BFA"), At: .1},
		{Color: ui.Hex("#A78BFA"), At: .9},
		{Color: ui.RGBA(167, 139, 250, 0), At: 1},
	}})
}

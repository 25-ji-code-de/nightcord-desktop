package desktop

import (
	"math"
	"sync"
	"time"
)

const audioVisualInterval = time.Second / 60

type audioVisual struct {
	wave  [1024]float32
	bars  [32]float32
	rms   float32
	valid bool
}

// Keep a bounded mono history of decoded PCM. MyGo decodes ahead, so taking
// the latest decoded block would show sound roughly a second before it plays.
// Readers instead sample around the player's audible position. Nothing here
// opens a device, decodes again, or retains the whole attachment.
type audioAnalysis struct {
	mu         sync.Mutex
	rate       int
	ring       []float32
	start, end int64
	pending    bool
	target     int64
	smoothed   [32]float64
	lastAt     time.Duration
	lastVolume float64
	last       audioVisual
}

func (a *audioAnalysis) seek(frame int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.pending, a.target = true, frame
	a.last, a.smoothed = audioVisual{}, [32]float64{}
}

func (a *audioAnalysis) positioned(frame int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending && a.target != frame {
		return
	}
	a.pending = false
	a.start, a.end = frame, frame
	a.last, a.smoothed = audioVisual{}, [32]float64{}
}

func (a *audioAnalysis) write(frame int64, pcm []float32, channels int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pending {
		return
	}
	if a.ring == nil {
		a.ring = make([]float32, a.rate*2+4096)
	}
	if frame != a.end {
		a.start, a.end = frame, frame
	}
	for i := 0; i < len(pcm); i += channels {
		v := float64(pcm[i])
		if channels == 2 {
			v = (v + float64(pcm[i+1])) / 2
		}
		if math.IsNaN(v) || math.IsInf(v, 0) {
			v = 0
		}
		a.ring[a.end%int64(len(a.ring))] = float32(max(-1.0, min(1.0, v)))
		a.end++
	}
	a.start = max(a.start, a.end-int64(len(a.ring)))
}

// Web Audio's Blackman window and normalized DFT, N=64 for main's music
// renderer. Precompute coefficients; no trigonometry in the playback loop.
var audioSpectrumKernel = func() (kernel [32][64][2]float64) {
	for k := range kernel {
		for n := range kernel[k] {
			phase := 2 * math.Pi * float64(n) / 64
			window := (.42 - .5*math.Cos(phase) + .08*math.Cos(2*phase)) / 64
			kernel[k][n] = [2]float64{window * math.Cos(float64(k)*phase), -window * math.Sin(float64(k)*phase)}
		}
	}
	return
}()

func (a *audioAnalysis) snapshot(at time.Duration, volume float64, playing bool) audioVisual {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !playing {
		return a.last
	} // music freezes on pause; simple UI resets its trace
	if a.pending || a.ring == nil {
		return audioVisual{}
	}
	end := at.Seconds() * float64(a.rate)
	if end < float64(a.start) || end > float64(a.end)+1 {
		return audioVisual{}
	}
	if a.last.valid && at == a.lastAt && volume == a.lastVolume {
		return a.last
	}
	volume = audioVolume(volume)
	sample := func(offset int) float64 {
		// MyGo outputs 48 kHz. Linear interpolation provides a bounded display
		// resampler; output audio continues through MyGo's own resampler.
		frame := end - float64(offset)*float64(a.rate)/48000
		i := int64(math.Floor(frame))
		if i < a.start || i >= a.end {
			return 0
		}
		x := float64(a.ring[i%int64(len(a.ring))])
		y := x
		if i+1 < a.end {
			y = float64(a.ring[(i+1)%int64(len(a.ring))])
		}
		return (x + (y-x)*(frame-float64(i))) * volume
	}
	v := audioVisual{valid: true}
	var energy float64
	for i := range v.wave {
		// main requests the first 1024 bytes of a 2048-sample time window.
		x := sample(2048 - i)
		b := max(0.0, min(255.0, math.Floor(128*(1+x))))
		v.wave[i] = float32((b - 128) / 128)
		if i%4 == 0 {
			energy += float64(v.wave[i] * v.wave[i])
		}
	}
	v.rms = float32(math.Sqrt(energy / 256))
	var input [64]float64
	for i := range input {
		input[i] = sample(64 - i)
	}
	for k := range v.bars {
		var re, im float64
		for n, x := range input {
			re += x * audioSpectrumKernel[k][n][0]
			im += x * audioSpectrumKernel[k][n][1]
		}
		a.smoothed[k] = .8*a.smoothed[k] + .2*math.Hypot(re, im)
		// AnalyserNode defaults: -100..-30 dB, byte frequency data.
		b := math.Floor(255 * (20*math.Log10(a.smoothed[k]) + 100) / 70)
		v.bars[k] = float32(max(0.0, min(255.0, b)) / 255)
	}
	a.last, a.lastAt, a.lastVolume = v, at, volume
	return v
}

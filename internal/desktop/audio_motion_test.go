package desktop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAudioAfterglowBrowserOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/audio-motion.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Name    string
			Values  []int
			Samples []struct {
				X, Y int
				RGBA []int
			}
		}
	}
	if err = json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 5 {
		t.Fatal("missing browser states")
	}
	for _, test := range oracle.Cases {
		t.Run(test.Name, func(t *testing.T) {
			var h audioWaveHistory
			now := time.Unix(1, 0)
			for _, value := range test.Values {
				v := audioVisual{valid: true}
				for i := range v.wave {
					v.wave[i] = float32(value-128) / 128
				}
				h.update(now, v)
				now = now.Add(20 * time.Millisecond)
			}
			img := ui.Render(func(c *ui.Context) { ui.Box(c).Size(200, 20).Draw(func(p *ui.Painter, r ui.Rect) { h.draw(p, r) }) }, 200, 20, 1)
			for _, sample := range test.Samples {
				got := img.RGBAAt(sample.X, sample.Y)
				channels := []uint8{got.R, got.G, got.B, got.A}
				for i, want := range sample.RGBA {
					if math.Abs(float64(int(channels[i])-want)) > 5 {
						t.Fatalf("pixel %d,%d channel %d: %d, browser %d", sample.X, sample.Y, i, channels[i], want)
					}
				}
			}
		})
	}
}

func TestAudioAfterglowLifecycle(t *testing.T) {
	for _, scale := range []float32{1, 2} {
		t.Run(fmt.Sprint(scale), func(t *testing.T) {
			v := audioCardView{title: "余辉", playback: &attachmentAudio{}}
			v.state.playing = true
			v.state.visual.valid = true
			for i := range v.state.visual.wave {
				v.state.visual.wave[i] = .5
			}
			tt := ui.NewTester(func(c *ui.Context) { ui.Row(c).Size(200, 20).Children(func() { audioWave(c, v) }) }, 200, 20)
			tt.SetScale(scale)
			tt.Frame()
			first := append([]byte(nil), tt.Image().Pix...)
			for i := range v.state.visual.wave {
				v.state.visual.wave[i] = -.5
			}
			tt.Frame()
			if !bytes.Equal(first, tt.Image().Pix) {
				t.Fatal("advanced without frame interval")
			}
			tt.Advance(20 * time.Millisecond)
			second := append([]byte(nil), tt.Image().Pix...)
			if bytes.Equal(first, second) {
				t.Fatal("wave did not advance")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("audio-afterglow-%g", scale))
			v.state.playing = false
			tt.Frame()
			idle := append([]byte(nil), tt.Image().Pix...)
			tt.Advance(time.Second)
			if !bytes.Equal(idle, tt.Image().Pix) {
				t.Fatal("paused history animated")
			}
			v.state.playing = true
			tt.Frame()
			fresh := append([]byte(nil), tt.Image().Pix...)
			if bytes.Equal(second, fresh) {
				t.Fatal("pause retained previous waveform")
			}
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			if !bytes.Equal(idle, tt.Image().Pix) {
				t.Fatal("reduce motion retained history")
			}
			tt.SetPreferences(ui.Preferences{})
			tt.Frame()
			tt.Advance(20 * time.Millisecond)
			v.playback.seeks = make(chan audioSeek, 1)
			v.playback.action("seek", time.Second)
			tt.Frame()
			if !bytes.Equal(fresh, tt.Image().Pix) {
				t.Fatal("completed seek inherited history")
			}
			tt.Advance(20 * time.Millisecond)
			v.playback = &attachmentAudio{}
			tt.Frame()
			if !bytes.Equal(fresh, tt.Image().Pix) {
				t.Fatal("replacement inherited history")
			}
			v.state.visual.valid = false
			tt.Frame()
			if !bytes.Equal(idle, tt.Image().Pix) {
				t.Fatal("invalid/seek snapshot retained history")
			}
		})
	}
}

func TestAudioReelPlaybackClock(t *testing.T) {
	var s audioCardFocus
	p := &attachmentAudio{}
	now := time.Unix(1, 0)
	if s.reelAngle(now, p, true) != 0 || s.reelAngle(now.Add(time.Second), p, true) != 90 {
		t.Fatal("reel speed")
	}
	p.state.position = 50 * time.Second
	if s.reelAngle(now.Add(2*time.Second), p, true) != 180 {
		t.Fatal("seek changed reel")
	}
	if s.reelAngle(now.Add(3*time.Second), p, false) != 0 {
		t.Fatal("pause did not reset reel")
	}
	if s.reelAngle(now.Add(4*time.Second), p, true) != 0 {
		t.Fatal("resume did not restart reel")
	}
	if s.reelAngle(now.Add(5*time.Second), &attachmentAudio{}, true) != 0 {
		t.Fatal("new playback inherited reel")
	}
}

func BenchmarkAudioAfterglow(b *testing.B) {
	var h audioWaveHistory
	now := time.Unix(1, 0)
	for frame := 0; frame < 30; frame++ {
		v := audioVisual{valid: true}
		for i := range v.wave {
			v.wave[i] = float32(.5 * math.Sin(float64(i+frame)/8))
		}
		h.update(now, v)
		now = now.Add(20 * time.Millisecond)
	}
	tt := ui.NewTester(func(c *ui.Context) { ui.Box(c).Size(200, 20).Draw(func(p *ui.Painter, r ui.Rect) { h.draw(p, r) }) }, 200, 20)
	b.ResetTimer()
	for b.Loop() {
		tt.Frame()
	}
}

func TestAudioTransportFeedback(t *testing.T) {
	for _, width := range []int{320, 760} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			p := &attachmentAudio{seeks: make(chan audioSeek, 1)}
			v := audioCardView{title: "配乐", active: true, supported: true, playback: p, local: &audioCardFocus{}, toggle: func() {}, stop: func() {}}
			v.state.duration = time.Minute
			v.state.position = 20 * time.Second
			tt := ui.NewTester(func(c *ui.Context) { a.musicCard(c, sekaiPart{}, v) }, width, 240)
			tt.Frame()
			for _, direction := range []struct {
				label string
				want  time.Duration
			}{{"音频快退 5 秒 配乐", 15 * time.Second}, {"音频快进 10 秒 配乐", 30 * time.Second}} {
				click(t, tt, direction.label)
				select {
				case got := <-p.seeks:
					if got.at != direction.want {
						t.Fatal("wrong seek", got)
					}
				default:
					t.Fatal("missing seek")
				}
				tt.Advance(110 * time.Millisecond)
				r, ok := tt.Find(direction.label)
				if !ok {
					t.Fatal("missing transport")
				}
				active := tt.Image().RGBAAt(int(r.X+3), int(r.Y+3))
				if active.R < 240 || active.G > 110 || active.B > 20 {
					t.Fatal("missing orange feedback", active)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("audio-transport-%d-%d", width, direction.want/time.Second))
				tt.Advance(50 * time.Millisecond)
				tt.Advance(110 * time.Millisecond)
				inactive := tt.Image().RGBAAt(int(r.X+3), int(r.Y+3))
				if inactive.R > 120 {
					t.Fatal("feedback did not expire", inactive)
				}
			}
		})
	}
}

func TestAudioSeekRejectsLateVisualization(t *testing.T) {
	a := newDesktop()
	p := &attachmentAudio{seeks: make(chan audioSeek, 1), updates: make(chan audioSnapshot, 1)}
	a.attachmentAudio = p
	visual := audioVisual{valid: true, rms: .5}
	p.state.visual = visual
	p.action("seek", time.Second)
	if p.state.visual.valid {
		t.Fatal("seek retained displayed PCM")
	}
	p.action("seek", 2*time.Second)
	seek := <-p.seeks
	if seek.at != 2*time.Second {
		t.Fatal("seek was not coalesced")
	}
	tt := ui.NewTester(func(c *ui.Context) { a.pollAttachmentAudio(c) }, 200, 100)
	for _, generation := range []uint64{0, seek.generation - 1, seek.generation} {
		p.emit(audioSnapshot{audioPosition: audioPosition{visual: visual}, visualGeneration: generation})
		tt.Frame()
		if p.state.visual.valid != (generation == seek.generation) {
			t.Fatal("late seek PCM leaked", generation)
		}
	}
}

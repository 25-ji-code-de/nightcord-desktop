package desktop

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAudioAnalysisBrowserOracle(t *testing.T) {
	data, err := os.ReadFile("testdata/audio-analysis.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Name                string
			Bin, Channels       int
			Amplitude, Gain, At float64
			Bars, Wave          []int
		}
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	if len(oracle.Cases) != 6 {
		t.Fatal("incomplete oracle")
	}
	for _, c := range oracle.Cases {
		t.Run(c.Name, func(t *testing.T) {
			a := audioAnalysis{rate: 48000}
			pcm := make([]float32, 48000*c.Channels)
			for i := 0; i < 48000; i++ {
				v := float32(math.Sin(2*math.Pi*float64(c.Bin*i)/64) * c.Amplitude)
				pcm[i*c.Channels] = v
				if c.Channels == 2 {
					pcm[i*2+1] = -v
				}
			}
			a.write(0, pcm, c.Channels)
			v := a.snapshot(time.Duration(c.At*float64(time.Second)), c.Gain, true)
			if !v.valid {
				t.Fatal("missing PCM")
			}
			for i, want := range c.Bars {
				got := int(math.Round(float64(v.bars[i]) * 255))
				if math.Abs(float64(got-want)) > 1 {
					t.Fatalf("bin %d: %d, browser %d", i, got, want)
				}
			}
			for i, want := range c.Wave {
				got := int(math.Round(float64(v.wave[i])*128 + 128))
				if math.Abs(float64(got-want)) > 1 {
					t.Fatalf("wave %d: %d, browser %d", i, got, want)
				}
			}
		})
	}
}

func TestAudioVisualCardStates(t *testing.T) {
	for _, width := range []int{320, 760} {
		for _, music := range []bool{false, true} {
			t.Run(fmt.Sprint(width, music), func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
				defer server.Close()
				a := newDesktop()
				defer a.clearAttachmentAudio()
				part := sekaiPart{desc: map[string]string{}}
				if music {
					part.desc["title"] = "合成音频"
				}
				tt := ui.NewTester(func(c *ui.Context) { a.audioCard(c, part, server.URL, "合成音频") }, width, 240)
				tt.Frame()
				var owner uint64
				// A fake device supplies measured PCM snapshots using local HTTP
				// without opening audio hardware. The card's actual click creates its owner.
				a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) { return nil, fmt.Errorf("unused") }
				tt.Frame()
				click(t, tt, "播放音频 合成音频")
				owner = a.attachmentAudio.owner
				initial := a.attachmentAudio
				a.clearAttachmentAudio()
				<-initial.done
				analysis := audioAnalysis{rate: 48000}
				pcm := make([]float32, 48000)
				for i := range pcm {
					pcm[i] = float32(.7 * math.Sin(2*math.Pi*750*float64(i)/48000))
				}
				analysis.write(0, pcm, 1)
				v := analysis.snapshot(time.Second/2, 1, true)
				p := &attachmentAudio{owner: owner, source: server.URL, cancel: func() {}, state: audioSnapshot{audioPosition: audioPosition{playing: true, visual: v, duration: time.Second}}}
				a.attachmentAudio = p
				tt.Frame()
				playing := append([]byte(nil), tt.Image().Pix...)
				capturePrivateRound(t, tt, fmt.Sprintf("audio-measured-%t-%d", music, width))
				p.state.visual = audioVisual{valid: true}
				tt.Advance(time.Second / 60)
				if bytes.Equal(playing, tt.Image().Pix) {
					t.Fatal("PCM did not change rendered card")
				}
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				reduced := append([]byte(nil), tt.Image().Pix...)
				p.state.visual = v
				tt.Frame()
				if !bytes.Equal(reduced, tt.Image().Pix) {
					t.Fatal("reduced motion animated PCM")
				}
				tt.SetPreferences(ui.Preferences{})
				p.state.playing = false
				tt.Frame()
				tt.Advance(time.Second)
				paused := append([]byte(nil), tt.Image().Pix...)
				tt.Advance(time.Second)
				if !bytes.Equal(paused, tt.Image().Pix) {
					t.Fatal("paused visual changed")
				}
			})
		}
	}
}

func TestAudioAnalysisAudiblePositionAndSeek(t *testing.T) {
	for _, rate := range []int{8000, 44100, 48000, 192000} {
		t.Run(time.Duration(rate).String(), func(t *testing.T) {
			a := audioAnalysis{rate: rate}
			pcm := make([]float32, rate*2)
			for i := range pcm {
				if i < rate {
					pcm[i] = .25
				} else {
					pcm[i] = -.5
				}
			}
			a.write(0, pcm, 1) // decode ahead of the audible position
			v := a.snapshot(time.Second/2, 1, true)
			if !v.valid || v.wave[500] != .25 || v.rms != .25 {
				t.Fatal("used decode head", v.rms, v.wave[500])
			}
			if paused := a.snapshot(time.Second, 1, false); paused != v {
				t.Fatal("pause changed analysis")
			}
			if muted := a.snapshot(time.Second/2, 0, true); muted.rms != 0 || muted.wave[500] != 0 {
				t.Fatal("mute ignored")
			}
			a.seek(int64(rate))
			a.write(int64(rate*2), pcm, 1) // read started before seek; must be ignored
			if a.snapshot(time.Second, 1, true).valid {
				t.Fatal("stale seek data")
			}
			a.seek(int64(rate * 3))
			a.positioned(int64(rate)) // superseded seek completion
			if !a.pending {
				t.Fatal("stale seek acknowledged")
			}
			a.positioned(int64(rate * 3))
			a.write(int64(rate*3), pcm[rate:], 1)
			v = a.snapshot(3500*time.Millisecond, .5, true)
			if !v.valid || v.wave[500] != -.25 {
				t.Fatal("seek/volume wrong", v.wave[500])
			}
			for i := 4; i < 12; i++ {
				a.write(int64(i*rate), pcm[:rate], 1)
			}
			if len(a.ring) > 2*rate+4096 || a.snapshot(time.Second, 1, true).valid {
				t.Fatal("unbounded/stale history")
			}
		})
	}
}

func TestAudioAnalysisConcurrentDecode(t *testing.T) {
	a := audioAnalysis{rate: 48000}
	var wg sync.WaitGroup
	wg.Go(func() {
		for i := 0; i < 100; i++ {
			a.write(int64(i*1024), make([]float32, 1024), 1)
		}
	})
	for i := 0; i < 100; i++ {
		a.snapshot(time.Duration(i)*time.Millisecond, 1, true)
	}
	wg.Wait()
}

//go:build linux

package desktop

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// MyGo's output is process-wide and remains open briefly while idle. Isolate
// every probe, route PulseAudio to our private null sink, and disable ALSA's
// default device so a failed PulseAudio connection can never reach host audio.
func TestLinuxAttachmentAudio(t *testing.T) {
	if scenario := os.Getenv("NIGHTCORD_TEST_ATTACHMENT_CHILD"); scenario != "" {
		switch scenario {
		case "controls":
			linuxAttachmentControls(t)
		case "failure-retry":
			linuxAttachmentFailureRetry(t)
		case "worker-cleanup":
			linuxAttachmentWorkerCleanup(t)
		case "disconnect":
			linuxAttachmentDisconnect(t)
		default:
			t.Fatal("unknown child scenario")
		}
		return
	}
	for _, scenario := range []string{"controls", "failure-retry", "worker-cleanup", "disconnect"} {
		t.Run(scenario, func(t *testing.T) {
			_, pactl := linuxVoiceServer(t)
			config := filepath.Join(t.TempDir(), "alsa.conf")
			if err := os.WriteFile(config, []byte("pcm.!default { type nightcord_missing_test_device }\n"), 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestLinuxAttachmentAudio$", "-test.v", "-test.timeout=25s")
			cmd.Env = append(os.Environ(), "NIGHTCORD_TEST_ATTACHMENT_CHILD="+scenario, "ALSA_CONFIG_PATH="+config)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", scenario, err, out)
			}
			t.Log(string(out))
			if scenario == "disconnect" {
				return
			} // The child deliberately stopped this private server.
			if streams := pactl("list", "short", "sink-inputs"); streams != "" {
				t.Fatalf("output survived child: %s", streams)
			}
		})
	}
}

func linuxAttachmentFixture(rate, channels int) []byte {
	data := make([]byte, 44+rate*channels*2*12)
	copy(data, attachmentWAVFixture()[:44])
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	binary.LittleEndian.PutUint16(data[22:], uint16(channels))
	binary.LittleEndian.PutUint32(data[24:], uint32(rate))
	binary.LittleEndian.PutUint32(data[28:], uint32(rate*channels*2))
	binary.LittleEndian.PutUint16(data[32:], uint16(channels*2))
	binary.LittleEndian.PutUint32(data[40:], uint32(len(data)-44))
	for frame := 0; frame < rate*12; frame++ {
		value := int16(12000)
		if frame >= rate*6 {
			value = -12000
		}
		for ch := 0; ch < channels; ch++ {
			binary.LittleEndian.PutUint16(data[44+(frame*channels+ch)*2:], uint16(value))
		}
	}
	return data
}

func linuxAttachmentOpen(t *testing.T, data []byte, format string) attachmentAudioDevice {
	t.Helper()
	path := filepath.Join(t.TempDir(), "音频 夹具."+format)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	d, err := openAttachmentAudio(path, format)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func linuxAudioAwait(t *testing.T, d attachmentAudioDevice, ready func(audioPosition) bool) audioPosition {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		state, err := d.Status()
		if err != nil {
			t.Fatal(err)
		}
		if ready(state) {
			return state
		}
		if time.Now().After(deadline) {
			t.Fatalf("audio state timed out: %+v", state)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func linuxAttachmentControls(t *testing.T) {
	if !attachmentAudioSupported() {
		t.Fatal("native playback disabled")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	captured, ready, done := make(chan []int16, 64), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- capturePCM(ctx, "nc_mic", func(pcm []int16) error {
			select {
			case captured <- append([]int16(nil), pcm...):
			default:
			}
			return nil
		}, func() { close(ready) })
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(3 * time.Second):
		t.Fatal("monitor did not open")
	}
	defer func() { cancel(); voiceResult(t, done) }()
	expect := func(value int16) {
		t.Helper()
		// Discard earlier monitor frames before observing a new control's PCM.
		for len(captured) > 0 {
			<-captured
		}
		deadline := time.After(3 * time.Second)
		consecutive := 0
		for {
			select {
			case pcm := <-captured:
				matches := 0
				for _, sample := range pcm {
					if math.Abs(float64(sample)-float64(value)) <= 4 {
						matches++
					}
				}
				if matches > 900 {
					consecutive++
				} else {
					consecutive = 0
				}
				if consecutive >= 4 {
					return
				}
			case <-deadline:
				t.Fatalf("PCM never settled at %d", value)
			}
		}
	}
	for _, spec := range [][2]int{{8000, 1}, {44100, 2}} {
		t.Run(fmt.Sprint(spec), func(t *testing.T) {
			d := linuxAttachmentOpen(t, linuxAttachmentFixture(spec[0], spec[1]), "wav")
			if err := d.Play(); err != nil {
				t.Fatal(err)
			}
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.playing && s.position > 0 })
			expect(12000)
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.visual.valid && s.visual.wave[500] > .35 && s.visual.rms > .35 })
			d.(interface{ SetVolume(float64) }).SetVolume(.5)
			expect(6000)
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.visual.valid && s.visual.rms > .17 && s.visual.rms < .19 })
			d.(interface{ SetVolume(float64) }).SetVolume(0)
			expect(0)
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.visual.valid && s.visual.rms == 0 })
			d.(interface{ SetVolume(float64) }).SetVolume(1)
			expect(12000)
			if err := d.Pause(); err != nil {
				t.Fatal(err)
			}
			expect(0)
			paused := linuxAudioAwait(t, d, func(s audioPosition) bool { return !s.playing })
			time.Sleep(100 * time.Millisecond)
			stable, err := d.Status()
			if err != nil || stable.position != paused.position || stable.visual != paused.visual {
				t.Fatal("paused position advanced", paused, stable, err)
			}
			if err := d.Seek(8 * time.Second); err != nil {
				t.Fatal(err)
			}
			state, err := d.Status()
			if err != nil || state.playing || state.position != 8*time.Second {
				t.Fatal("paused seek", state, err)
			}
			if err := d.Play(); err != nil {
				t.Fatal(err)
			}
			expect(-12000) // Seek changed the decoded signal, not just the UI clock.
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.visual.valid && s.visual.wave[500] < -.35 })
			if err := d.Seek(11800 * time.Millisecond); err != nil {
				t.Fatal(err)
			}
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.ended && s.position == s.duration })
			if err := d.Play(); err != nil {
				t.Fatal(err)
			}
			linuxAudioAwait(t, d, func(s audioPosition) bool { return s.playing && s.position < time.Second && s.visual.wave[500] > .35 })
			expect(12000)
			d.Close()
			expect(0)
		})
	}
	mp3, err := base64.StdEncoding.DecodeString(audioTestMP3)
	if err != nil {
		t.Fatal(err)
	}
	d := linuxAttachmentOpen(t, mp3, "mp3")
	if err = d.Play(); err != nil {
		t.Fatal(err)
	}
	linuxAudioAwait(t, d, func(s audioPosition) bool { return s.ended && s.duration > 0 })
	d.Close()
	// MyGo counts five seconds of submitted silent PCM, not wall time.
	// Scheduling/device stalls can stretch this under concurrent build load;
	// keep a bounded deadline without assuming a two-second scheduling margin.
	idleStarted := time.Now()
	deadline := idleStarted.Add(15 * time.Second)
	for {
		cmd := exec.Command("pactl", "list", "short", "sink-inputs")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err, string(out))
		}
		if strings.TrimSpace(string(out)) == "" {
			t.Logf("output closed after %s wall time", time.Since(idleStarted))
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("idle output leaked: %s", out)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func linuxAttachmentFailureRetry(t *testing.T) {
	server := os.Getenv("PULSE_SERVER")
	t.Setenv("PULSE_SERVER", "unix:"+filepath.Join(t.TempDir(), "absent"))
	d := linuxAttachmentOpen(t, attachmentWAVFixture(), "wav")
	if err := d.Play(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, err := d.Status(); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("missing output reported success")
		}
		time.Sleep(10 * time.Millisecond)
	}
	d.Close()
	if audio.Err() == nil {
		t.Fatal("probe did not exercise native output failure")
	}
	t.Setenv("PULSE_SERVER", server)
	retry := linuxAttachmentOpen(t, linuxAttachmentFixture(48000, 2), "wav")
	if err := retry.Play(); err != nil {
		t.Fatal(err)
	}
	linuxAudioAwait(t, retry, func(s audioPosition) bool { return !s.opening && s.playing && s.position > 0 })
	retry.Close()
}

func linuxAttachmentWorkerCleanup(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(linuxAttachmentFixture(48000, 2)) }))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &attachmentAudio{source: server.URL, done: make(chan struct{}), updates: make(chan audioSnapshot, 1), actions: make(chan audioAction, 16), seeks: make(chan time.Duration, 1), volumes: make(chan float64, 1), initialVolume: 1}
	opened := make(chan string, 1)
	go p.run(ctx, server.Client(), func(path, format string) (attachmentAudioDevice, error) {
		opened <- path
		return openAttachmentAudio(path, format)
	})
	var path string
	select {
	case path = <-opened:
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not open")
	}
	for {
		select {
		case s := <-p.updates:
			if s.problem != "" {
				t.Fatal(s.problem)
			}
			if s.playing && s.position > 0 {
				cancel()
				goto stopped
			}
		case <-time.After(5 * time.Second):
			t.Fatal("worker did not play")
		}
	}
stopped:
	select {
	case <-p.done:
	case <-time.After(2 * time.Second):
		t.Fatal("cancel retained worker")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("cancel retained temporary audio", err)
	}
	// Real card, default platform factory: no fake device or support override.
	a := newDesktop()
	tt := ui.NewTester(func(c *ui.Context) {
		a.pollAttachmentAudio(c)
		a.fileCard(c, sekaiPart{text: server.URL, desc: map[string]string{"type": "audio/wav", "name": "本地音频.wav"}})
	}, 360, 180)
	defer a.clearAttachmentAudio()
	tt.Frame()
	if a.attachmentAudio != nil {
		t.Fatal("card auto-played")
	}
	click(t, tt, "播放音频 本地音频.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
	click(t, tt, "暂停音频 本地音频.wav")
	awaitPrivateUI(t, tt, func() bool { return !a.attachmentAudio.state.playing })
	active := a.attachmentAudio
	card, ok := tt.Find("音频附件 本地音频.wav")
	if !ok {
		t.Fatal("missing audio card")
	}
	tt.RightClickAt(card.X+3, card.Y+3)
	if err := tt.ChooseMenuItem("停止音频 本地音频.wav"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case <-active.done:
	case <-time.After(2 * time.Second):
		t.Fatal("card stop retained worker")
	}
	if !tt.Focused("播放音频 本地音频.wav") {
		t.Fatal("stop lost focus")
	}
}

func linuxAttachmentDisconnect(t *testing.T) {
	d := linuxAttachmentOpen(t, linuxAttachmentFixture(48000, 2), "wav")
	if err := d.Play(); err != nil {
		t.Fatal(err)
	}
	linuxAudioAwait(t, d, func(s audioPosition) bool { return s.playing && s.position > 0 })
	if out, err := exec.Command("pactl", "exit").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	deadline := time.Now().Add(4 * time.Second)
	for {
		if _, err := d.Status(); err != nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("disconnected output reported success")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

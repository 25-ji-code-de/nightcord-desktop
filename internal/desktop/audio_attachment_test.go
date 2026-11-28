package desktop

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func attachmentWAVFixture() []byte {
	// One second of silence; Windows opt-in probes can play this without
	// producing test tones. The normal suite never opens a real device.
	data := make([]byte, 44+16000)
	copy(data, "RIFF")
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	copy(data[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(data[16:], 16)
	binary.LittleEndian.PutUint16(data[20:], 1)
	binary.LittleEndian.PutUint16(data[22:], 1)
	binary.LittleEndian.PutUint32(data[24:], 8000)
	binary.LittleEndian.PutUint32(data[28:], 16000)
	binary.LittleEndian.PutUint16(data[32:], 2)
	binary.LittleEndian.PutUint16(data[34:], 16)
	copy(data[36:], "data")
	binary.LittleEndian.PutUint32(data[40:], 16000)
	return data
}

type testAudioDevice struct {
	mu      sync.Mutex
	state   audioPosition
	closed  bool
	volume  float64
	failure error
}

func (d *testAudioDevice) SetVolume(value float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.volume = value
}
func (d *testAudioDevice) currentVolume() float64 { d.mu.Lock(); defer d.mu.Unlock(); return d.volume }

func (d *testAudioDevice) Play() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.state.ended {
		d.state.position = 0
		d.state.ended = false
	}
	d.state.playing = true
	return d.failure
}
func (d *testAudioDevice) Pause() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.playing = false
	return d.failure
}
func (d *testAudioDevice) Seek(at time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.position = at
	d.state.ended = false
	return d.failure
}
func (d *testAudioDevice) Status() (audioPosition, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.state, d.failure
}
func (d *testAudioDevice) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.closed = true
	d.state.playing = false
}
func (d *testAudioDevice) end() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.state.position = d.state.duration
	d.state.ended = true
	d.state.playing = false
}

func TestAudioCardControlsAndCleanup(t *testing.T) {
	data := attachmentWAVFixture()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(data) }))
	defer server.Close()
	for _, width := range []int{360, 760} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			defer a.clearAttachmentAudio()
			device := &testAudioDevice{state: audioPosition{duration: 120 * time.Second}}
			paths := make(chan string, 1)
			a.audioDeviceFactory = func(path, format string) (attachmentAudioDevice, error) {
				b, err := os.ReadFile(path)
				if err != nil || !bytes.Equal(b, data) || format != "wav" {
					return nil, errors.New("bad download")
				}
				paths <- path
				return device, nil
			}
			title := "深夜作业配乐 · " + strings.Repeat("很长的音乐标题", 5)
			p := sekaiPart{kind: "files", text: server.URL, desc: map[string]string{"name": "record.wav", "title": title, "artist": "25 时的录音", "type": "audio/wav", "duration": "9999"}}
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				a.pollAttachmentAudio(c)
				ui.Column(c).Fill().Padding(12).Children(func() { a.fileCard(c, p) })
			}, width, 300)
			if a.attachmentAudio != nil {
				t.Fatal("autoplay before click")
			}
			click(t, tt, "播放音频 "+title)
			awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
			path := <-paths
			playback := a.attachmentAudio
			if playback.state.duration != 120*time.Second {
				t.Fatal("trusted metadata duration")
			}
			if device.currentVolume() != .8 {
				t.Fatal("music initial volume", device.currentVolume())
			}
			volume, ok := tt.Find("音频音量 " + title)
			if !ok || volume.X < 0 || volume.X+volume.W > float32(width) {
				t.Fatal("volume overflow", volume)
			}
			tt.ClickAt(volume.X+volume.W/2, volume.Y+volume.H/2)
			tt.Key(0, ui.KeyHome)
			awaitPrivateUI(t, tt, func() bool { return device.currentVolume() == 0 })
			tt.Key(0, ui.KeyEnd)
			awaitPrivateUI(t, tt, func() bool { return device.currentVolume() == 1 })
			tt.Key(0, ui.KeyPageDown)
			awaitPrivateUI(t, tt, func() bool { return device.currentVolume() == .9 })
			click(t, tt, "暂停音频 "+title)
			awaitPrivateUI(t, tt, func() bool { return !playback.state.playing })
			if !tt.Focused("继续音频 " + title) {
				t.Fatal("toggle lost keyboard focus")
			}
			r, ok := tt.Find("音频进度 " + title)
			if !ok || r.X+r.W > float32(width) {
				t.Fatal("progress overflow", r)
			}
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position > 50*time.Second })
			if playback.state.playing {
				t.Fatal("seek resumed paused audio")
			}
			tt.Key(0, ui.KeyEnd)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position == playback.state.duration })
			tt.Key(0, ui.KeyHome)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position == 0 })
			tt.Key(0, ui.KeyPageUp)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position == 12*time.Second })
			click(t, tt, "音频快退 5 秒 "+title)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position == 7*time.Second })
			click(t, tt, "音频快进 10 秒 "+title)
			awaitPrivateUI(t, tt, func() bool { return playback.state.position == 17*time.Second })
			if playback.state.playing {
				t.Fatal("transport seek resumed paused audio")
			}
			click(t, tt, "继续音频 "+title)
			awaitPrivateUI(t, tt, func() bool { return playback.state.playing })
			device.end()
			awaitPrivateUI(t, tt, func() bool { return playback.state.ended })
			capturePrivateRound(t, tt, fmt.Sprintf("audio-card-%d", width))
			click(t, tt, "重播音频 "+title)
			awaitPrivateUI(t, tt, func() bool { return playback.state.playing && playback.state.position == 0 })
			card, _ := tt.Find("音频附件 " + title)
			tt.RightClickAt(card.X+3, card.Y+3)
			if err := tt.ChooseMenuItem("复制音频链接 " + title); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if tt.Clipboard() != server.URL {
				t.Fatal("copy")
			}
			click(t, tt, "停止音频 "+title)
			select {
			case <-playback.done:
			case <-time.After(5 * time.Second):
				t.Fatal("stop worker retained")
			}
			if a.attachmentAudio != nil || !tt.Focused("播放音频 "+title) {
				t.Fatal("stop lost focus")
			}
			if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
				t.Fatal("temp file retained")
			}
		})
	}
}

func TestAudioMainCardLayouts(t *testing.T) {
	for _, size := range [][2]int{{320, 640}, {360, 640}, {760, 640}, {1200, 640}, {760, 320}} {
		for _, kind := range []string{"simple", "music"} {
			t.Run(fmt.Sprint(size, kind), func(t *testing.T) {
				a := newDesktop()
				a.messages = nil
				a.roomName = "nightcord-default"
				a.members = []member{memberFor(serverUser{ID: "guest:fixture", Name: "K"})}
				a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) {
					t.Error("idle card opened device")
					return nil, errors.New("unexpected")
				}
				extra := ""
				if kind == "music" {
					extra = ";title=深夜作业配乐;artist=25时的录音"
				}
				a.receive(serverEvent{User: serverUser{ID: "guest:fixture", Name: "K"}, Message: "<$SEKAI:Files:name=record.wav;type=audio/wav;duration=120" + extra + ":https://fixture.invalid/record.wav>", Timestamp: 1795003200000})
				tt := ui.NewTester(a.view, size[0], size[1])
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				title := "record.wav"
				if kind == "music" {
					title = "深夜作业配乐"
				}
				bounds, ok := tt.Find("音频附件 " + title)
				if !ok || bounds.X < 0 || bounds.X+bounds.W > float32(size[0])+1 {
					t.Fatal("audio card overflow", bounds)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("audio-%s-%dx%d", kind, size[0], size[1]))
			})
		}
	}
}

func TestAudioLegacyDurationAndPreplayVolume(t *testing.T) {
	for _, item := range []struct {
		token string
		want  time.Duration
	}{
		{"[audio:https://fixture.invalid/a.wav|2:03]", 123 * time.Second},
		{"[music:https://fixture.invalid/a.wav|曲名|作者|120:05]", 7205 * time.Second},
		{"[audio:https://fixture.invalid/a.wav|1:75]", 0},
		{"[audio:https://fixture.invalid/a.wav|-1:05]", 0},
		{"[audio:https://fixture.invalid/a.wav|999999999999999:05]", 0},
	} {
		part, n := legacySekaiAt(item.token)
		if n != len(item.token) || audioPartDuration(part) != item.want {
			t.Fatal(item.token, audioPartDuration(part))
		}
	}
	part, _ := sekaiAt("<$SEKAI:Files:type=audio/wav;duration=2%3A03:https://fixture.invalid/a.wav>")
	if audioPartDuration(part) != 0 {
		t.Fatal("v2 duration accepted display text")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearAttachmentAudio()
	device := &testAudioDevice{state: audioPosition{duration: 120 * time.Second}}
	a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) { return device, nil }
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.pollAttachmentAudio(c)
		ui.Column(c).Fill().Padding(12).Children(func() {
			a.fileCard(c, sekaiPart{text: server.URL, desc: map[string]string{"type": "audio/wav", "title": "曲名"}})
		})
	}, 500, 240)
	click(t, tt, "音频音量 曲名")
	tt.Key(0, ui.KeyHome)
	if a.attachmentAudio != nil {
		t.Fatal("volume started playback")
	}
	click(t, tt, "播放音频 曲名")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
	if device.currentVolume() != 0 {
		t.Fatal("preplay mute was lost")
	}
}

func TestAudioDownloadBoundsAndFormats(t *testing.T) {
	for _, test := range []struct {
		body   []byte
		format string
		length int64
	}{
		{attachmentWAVFixture(), "wav", 0},
		{append([]byte("ID3"), make([]byte, 30)...), "mp3", 0},
		{append([]byte{0xff, 0xfb, 0x90}, make([]byte, 30)...), "mp3", 0},
		{[]byte("<html>untrusted</html>"), "", 0},
		{[]byte("fLaC123456789"), "", 0},
		{attachmentWAVFixture(), "", attachmentAudioLimit + 1},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if test.length > 0 {
				w.Header().Set("Content-Length", fmt.Sprint(test.length))
			}
			w.Write(test.body)
		}))
		path, format, cleanup, err := downloadAttachmentAudio(context.Background(), server.Client(), server.URL, func(int64, int64) {})
		if (err == nil) != (test.format != "") || format != test.format {
			t.Fatal("format outcome", format, err)
		}
		if err == nil {
			if raw, _ := os.ReadFile(path); !bytes.Equal(raw, test.body) {
				t.Fatal("download changed file")
			}
		}
		cleanup()
		server.Close()
	}
	for _, s := range []string{"NaN", "Inf", "-1", "99999999999999"} {
		if audioDurationHint(s) != 0 {
			t.Fatal("invalid duration")
		}
	}
}

func TestAudioCancellationAndLateOpen(t *testing.T) {
	arrived, cancelled := make(chan struct{}, 1), make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		<-r.Context().Done()
		cancelled <- struct{}{}
	}))
	a := newDesktop()
	a.startAttachmentAudio(server.URL, 42)
	playback := a.attachmentAudio
	<-arrived
	a.activateIdentity("other")
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("request not cancelled")
	}
	<-playback.done
	server.Close()
	if a.attachmentAudio != nil {
		t.Fatal("identity retained playback")
	}
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
	defer server.Close()
	opened, release := make(chan string, 1), make(chan struct{})
	device := &testAudioDevice{state: audioPosition{duration: time.Second}}
	a.audioDeviceFactory = func(path, format string) (attachmentAudioDevice, error) {
		opened <- path
		<-release
		return device, nil
	}
	a.startAttachmentAudio(server.URL, 43)
	playback = a.attachmentAudio
	path := <-opened
	a.clearAttachmentAudio()
	close(release)
	select {
	case <-playback.done:
	case <-time.After(5 * time.Second):
		t.Fatal("late open leaked")
	}
	if device.state.playing || !device.closed {
		t.Fatal("cancelled open played audio")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cancelled temp retained")
	}
}

func TestAudioFailureRetryAndUnmount(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearAttachmentAudio()
	attempts := make(chan string, 2)
	device := &testAudioDevice{state: audioPosition{duration: time.Second}}
	fail := true
	a.audioDeviceFactory = func(path, format string) (attachmentAudioDevice, error) {
		attempts <- path
		if fail {
			return nil, errors.New("设备暂不可用")
		}
		return device, nil
	}
	show := true
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		a.pollAttachmentAudio(c)
		if show {
			a.fileCard(c, sekaiPart{text: server.URL, desc: map[string]string{"type": "audio/wav", "name": "test.wav"}})
		}
	}, 360, 240)
	click(t, tt, "播放音频 test.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio.state.problem != "" })
	first := a.attachmentAudio
	<-first.done
	path := <-attempts
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("failed device retained temp file")
	}
	fail = false
	click(t, tt, "重试音频 test.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio.state.playing })
	second := a.attachmentAudio
	path = <-attempts
	if first == second {
		t.Fatal("retry reused cancelled task")
	}
	show = false
	tt.Frame()
	select {
	case <-second.done:
	case <-time.After(5 * time.Second):
		t.Fatal("unmounted audio retained")
	}
	if a.attachmentAudio != nil || !device.closed {
		t.Fatal("unmount retained player")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unmount retained temp file")
	}
}

func TestAudioVirtualListAndNavigation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(attachmentWAVFixture()) }))
	defer server.Close()
	a := newDesktop()
	defer a.clearAttachmentAudio()
	a.audioDeviceFactory = func(string, string) (attachmentAudioDevice, error) {
		return &testAudioDevice{state: audioPosition{duration: time.Second}}, nil
	}
	a.messages = nil
	for i := 0; i < 40; i++ {
		body := "普通消息"
		if i == 0 || i == 39 {
			body = "<$SEKAI:Files:type=audio/wav;name=clip.wav:" + server.URL + ">"
		}
		a.messages = append(a.messages, message{id: i + 1, body: body, author: member{name: "雪"}})
	}
	tt := ui.NewTester(a.view, 760, 540)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.list.ScrollTo(0, ui.Start)
	tt.Frame()
	click(t, tt, "播放音频 clip.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
	first := a.attachmentAudio
	a.list.ScrollToEnd()
	tt.Frame()
	tt.Frame()
	select {
	case <-first.done:
	case <-time.After(5 * time.Second):
		t.Fatal("scrolled audio retained")
	}
	if a.attachmentAudio != nil {
		t.Fatal("virtual list retained player")
	}
	click(t, tt, "播放音频 clip.wav")
	awaitPrivateUI(t, tt, func() bool { return a.attachmentAudio != nil && a.attachmentAudio.state.playing })
	second := a.attachmentAudio
	a.panel = "tasks"
	tt.Frame()
	select {
	case <-second.done:
	case <-time.After(5 * time.Second):
		t.Fatal("navigation retained audio")
	}
	if a.attachmentAudio != nil {
		t.Fatal("hidden chat retained player")
	}
}

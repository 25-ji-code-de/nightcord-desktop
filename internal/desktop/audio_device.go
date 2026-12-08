package desktop

import (
	"errors"
	"io"
	"math"
	"os"
	"sync"
	"time"

	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/mp3"
)

// The worker serializes controls; MyGo streams PCM to WASAPI on Windows
// and PulseAudio / ALSA on Linux.
// Position is the player's audible position, not an application timer.
type attachmentAudioDevice interface {
	Play() error
	Pause() error
	Seek(time.Duration) error
	Status() (audioPosition, error)
	Close()
}
type audioPosition struct {
	position, duration time.Duration
	playing, ended     bool
	opening            bool
	visual             audioVisual
}
type audioDeviceFactory func(path, format string) (attachmentAudioDevice, error)

func (d *streamAudioDevice) SetVolume(volume float64) {
	d.volume = audioVolume(volume)
	d.player.SetVolume(d.volume)
}

type streamAudioDevice struct {
	player           *audio.Player
	decoder          *checkedAudioDecoder
	played           bool
	volume           float64
	retryOutputUntil time.Time
}

// The toolkit treats decoder errors as end-of-stream. Keep those errors so a
// truncated/unsupported stream reports failure rather than "播放完毕".
type checkedAudioDecoder struct {
	audio.Decoder
	file     *os.File
	mu       sync.Mutex
	err      error
	closed   chan struct{}
	frame    int64
	analysis audioAnalysis
}

func (d *checkedAudioDecoder) record(err error) {
	if err != nil && err != io.EOF {
		d.mu.Lock()
		d.err = err
		d.mu.Unlock()
	}
}
func (d *checkedAudioDecoder) Read(dst []float32) (n int, err error) {
	defer func() {
		if recover() != nil {
			n, err = 0, errors.New("音频解码失败")
		}
		d.record(err)
	}()
	n, err = d.Decoder.Read(dst)
	if n < 0 || n > len(dst) || n%d.Channels() != 0 {
		return 0, errors.New("音频数据无效")
	}
	d.analysis.write(d.frame, dst[:n], d.Channels())
	d.frame += int64(n / d.Channels())
	if err == io.EOF && d.frame < d.Len() {
		err = io.ErrUnexpectedEOF
	}
	if n == 0 && err == nil {
		err = io.ErrNoProgress
	}
	return n, err
}
func (d *checkedAudioDecoder) SetPosition(frame int64) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("音频定位失败")
		}
		d.record(err)
	}()
	err = d.Decoder.SetPosition(frame)
	if err == nil {
		d.frame = frame
		d.analysis.positioned(frame)
	}
	return err
}
func (d *checkedAudioDecoder) Close() error { defer close(d.closed); return d.file.Close() }

func newStreamAudioDevice(path, format string) (device attachmentAudioDevice, err error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("无法打开音频临时文件")
	}
	defer func() {
		if recover() != nil {
			device, err = nil, errors.New("音频解码失败，可打开原文件")
		}
		if device == nil {
			file.Close()
		}
	}()
	decoder, actual, err := audio.NewDecoder(file)
	if err != nil || actual != format {
		return nil, errors.New("音频损坏或编码不支持，可打开原文件")
	}
	rate, channels, length := decoder.SampleRate(), decoder.Channels(), decoder.Len()
	if rate < 8000 || rate > 192000 || channels < 1 || channels > 2 || length <= 0 || length > int64(rate)*24*3600 {
		return nil, errors.New("音频采样率、声道或时长不支持，可打开原文件")
	}
	checked := &checkedAudioDecoder{Decoder: decoder, file: file, closed: make(chan struct{}), analysis: audioAnalysis{rate: rate}}
	return &streamAudioDevice{player: audio.NewPlayer(checked), decoder: checked, volume: 1}, nil
}
func (d *streamAudioDevice) Play() error {
	d.played = true
	if audio.Err() != nil {
		d.retryOutputUntil = time.Now().Add(2500 * time.Millisecond)
	}
	d.player.Play()
	return nil
}
func (d *streamAudioDevice) Pause() error {
	d.played = false
	d.retryOutputUntil = time.Time{}
	d.player.Pause()
	return nil
}
func (d *streamAudioDevice) Seek(at time.Duration) error {
	at = max(time.Duration(0), min(d.player.Duration(), at))
	d.decoder.analysis.seek(int64(math.Round(at.Seconds() * float64(d.decoder.SampleRate()))))
	d.player.Seek(at)
	return nil
}
func (d *streamAudioDevice) Status() (audioPosition, error) {
	d.decoder.mu.Lock()
	err := d.decoder.err
	d.decoder.mu.Unlock()
	if err != nil {
		return audioPosition{}, errors.New("音频解码或定位失败，可停止后重试")
	}
	if d.played && audio.Err() != nil {
		if time.Now().Before(d.retryOutputUntil) {
			return audioPosition{opening: true, duration: d.player.Duration()}, nil
		}
		return audioPosition{}, errors.New("音频输出设备不可用，请检查设备后重试")
	}
	if !d.retryOutputUntil.IsZero() {
		d.retryOutputUntil = time.Time{}
		d.Seek(0)
		d.player.Play()
	}
	at, duration, playing := d.player.Position(), d.player.Duration(), d.player.Playing()
	ended := !playing && (d.played || at >= duration)
	if ended {
		at = duration
	}
	return audioPosition{position: at, duration: duration, playing: playing, ended: ended, visual: d.decoder.analysis.snapshot(at, d.volume, playing)}, nil
}
func (d *streamAudioDevice) Close() {
	d.player.Close()
	// Close is asynchronous in MyGo. Wait off the UI thread until the file
	// handle is released before deleting it (required on Windows).
	<-d.decoder.closed
}

package desktop

import (
	"bufio"
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

const attachmentAudioLimit = 64 << 20

var attachmentAudioGate = make(chan struct{}, 1)

type audioSnapshot struct {
	audioPosition
	loading          bool
	problem          string
	received, total  int64
	visualGeneration uint64
}
type audioAction struct{ kind string }
type audioSeek struct {
	at         time.Duration
	generation uint64
}
type attachmentAudio struct {
	scope            *messageRenderScope
	source           string
	owner            uint64
	cancel           context.CancelFunc
	done             chan struct{}
	updates          chan audioSnapshot
	actions          chan audioAction
	seeks            chan audioSeek
	volumes          chan float64
	initialVolume    float64
	state            audioSnapshot
	visualGeneration uint64 // UI-owned: discard the old trail even if seek completes between frames.
}

func (a *desktop) clearAttachmentAudio() {
	if a.attachmentAudio != nil {
		a.attachmentAudio.cancel()
		a.attachmentAudio = nil
	}
}
func (a *desktop) startAttachmentAudio(source string, owner uint64) {
	a.startAttachmentAudioVolume(source, owner, 1)
}
func (a *desktop) startAttachmentAudioVolume(source string, owner uint64, volume float64) {
	a.startScopedAttachmentAudio(source, owner, volume, a.messageScope)
}
func (a *desktop) startScopedAttachmentAudio(source string, owner uint64, volume float64, scope *messageRenderScope) {
	if !scope.valid(a) {
		return
	}
	a.clearAttachmentAudio()
	ctx, cancel := context.WithCancel(context.Background())
	playback := &attachmentAudio{scope: scope, source: source, owner: owner, cancel: cancel, done: make(chan struct{}), updates: make(chan audioSnapshot, 1), actions: make(chan audioAction, 16), seeks: make(chan audioSeek, 1), volumes: make(chan float64, 1), initialVolume: audioVolume(volume), state: audioSnapshot{loading: true}}
	a.attachmentAudio = playback
	factory := a.audioDeviceFactory
	if factory == nil {
		factory = openAttachmentAudio
	}
	client := *mediaClient
	client.Timeout = 60 * time.Second
	go playback.run(ctx, &client, factory)
}

func audioVolume(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	return max(float64(0), min(float64(1), value))
}

func (p *attachmentAudio) volume(value float64) {
	select {
	case <-p.volumes:
	default:
	}
	select {
	case p.volumes <- audioVolume(value):
	default:
	}
}
func (p *attachmentAudio) emit(s audioSnapshot) {
	select {
	case <-p.updates:
	default:
	}
	p.updates <- s
}
func (p *attachmentAudio) action(kind string, at time.Duration) {
	if kind == "seek" {
		p.visualGeneration++
		p.state.visual = audioVisual{}
		select {
		case <-p.seeks:
		default:
		}
		p.seeks <- audioSeek{at: at, generation: p.visualGeneration}
		return
	}
	select {
	case p.actions <- audioAction{kind: kind}:
	default:
	}
}
func (a *desktop) pollAttachmentAudio(c *ui.Context) {
	p := a.attachmentAudio
	if p == nil {
		return
	}
	if p.scope != nil && !p.scope.valid(a) || p.scope == nil && a.panel != "chat" {
		a.clearAttachmentAudio()
		return
	}
	for {
		select {
		case s := <-p.updates:
			if s.visualGeneration != p.visualGeneration {
				s.visual = audioVisual{}
			}
			p.state = s
		default:
			if p.state.problem == "" {
				interval := 200 * time.Millisecond
				if p.state.playing && !c.Preferences().ReduceMotion {
					interval = audioVisualInterval
				}
				c.After(interval)
			}
			return
		}
	}
}

func downloadAttachmentAudio(ctx context.Context, client *http.Client, source string, progress func(int64, int64)) (path, format string, cleanup func(), err error) {
	cleanup = func() {}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return "", "", cleanup, errors.New("音频地址无效")
	}
	res, err := client.Do(req)
	if err != nil {
		return "", "", cleanup, errors.New("音频下载失败，请重试")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", cleanup, errors.New("音频下载失败，请重试")
	}
	if res.ContentLength > attachmentAudioLimit {
		return "", "", cleanup, errors.New("音频超过 64 MiB，可打开原文件")
	}
	reader := bufio.NewReader(res.Body)
	header, _ := reader.Peek(12)
	if len(header) >= 12 && string(header[:4]) == "RIFF" && string(header[8:12]) == "WAVE" {
		format = "wav"
	} else if len(header) >= 3 && (string(header[:3]) == "ID3" || header[0] == 0xff && header[1]&0xe6 == 0xe2) {
		format = "mp3"
	} else {
		return "", "", cleanup, errors.New("当前支持 WAV 与 MP3，其他格式请打开原文件")
	}
	dir, err := os.MkdirTemp("", "nightcord-audio-")
	if err != nil {
		return "", "", cleanup, errors.New("无法创建音频临时文件")
	}
	cleanup = func() { os.RemoveAll(dir) }
	path = filepath.Join(dir, "audio."+format)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		cleanup()
		return "", "", cleanup, errors.New("无法写入音频临时文件")
	}
	var count int64
	last := time.Time{}
	buffer := make([]byte, 32<<10)
	limited := io.LimitReader(reader, attachmentAudioLimit+1)
	for {
		var n int
		n, err = limited.Read(buffer)
		if n > 0 {
			count += int64(n)
			if count > attachmentAudioLimit {
				err = errors.New("音频超过 64 MiB，可打开原文件")
				break
			}
			if _, e := f.Write(buffer[:n]); e != nil {
				err = e
				break
			}
			if time.Since(last) >= 100*time.Millisecond {
				progress(count, res.ContentLength)
				last = time.Now()
			}
		}
		if err != nil {
			break
		}
		if ctx.Err() != nil {
			err = ctx.Err()
			break
		}
	}
	closeErr := f.Close()
	if err == io.EOF {
		err = closeErr
	}
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		cleanup()
		return "", "", cleanup, errors.New("音频读取失败或已取消，请重试")
	}
	progress(count, count)
	return path, format, cleanup, nil
}
func (p *attachmentAudio) run(ctx context.Context, client *http.Client, factory audioDeviceFactory) {
	defer close(p.done)
	downloadCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	path, format, cleanup, err := downloadAttachmentAudio(downloadCtx, client, p.source, func(received, total int64) { p.emit(audioSnapshot{loading: true, received: received, total: total}) })
	cancel()
	defer cleanup()
	fail := func(err error) { p.emit(audioSnapshot{problem: err.Error()}) }
	if err != nil {
		fail(err)
		return
	}
	select {
	case attachmentAudioGate <- struct{}{}:
		defer func() { <-attachmentAudioGate }()
	case <-ctx.Done():
		return
	}
	device, err := factory(path, format)
	if err != nil {
		fail(err)
		return
	}
	defer device.Close()
	if ctx.Err() != nil {
		return
	}
	if volume, ok := device.(interface{ SetVolume(float64) }); ok {
		initial := p.initialVolume
		select {
		case initial = <-p.volumes:
		default:
		}
		volume.SetVolume(initial)
	}
	if err = device.Play(); err != nil {
		fail(err)
		return
	}
	ticker := time.NewTicker(audioVisualInterval)
	defer ticker.Stop()
	generation := uint64(0)
	for {
		if ctx.Err() != nil {
			return
		}
		state, e := device.Status()
		if e != nil {
			fail(e)
			return
		}
		p.emit(audioSnapshot{audioPosition: state, visualGeneration: generation})
		select {
		case <-ctx.Done():
			return
		case action := <-p.actions:
			if ctx.Err() != nil {
				return
			}
			switch action.kind {
			case "play":
				err = device.Play()
			case "pause":
				err = device.Pause()
			}
			if err != nil {
				fail(err)
				return
			}
		case seek := <-p.seeks:
			if ctx.Err() != nil {
				return
			}
			if err := device.Seek(seek.at); err != nil {
				fail(err)
				return
			}
			generation = seek.generation
		case value := <-p.volumes:
			if ctx.Err() != nil {
				return
			}
			if volume, ok := device.(interface{ SetVolume(float64) }); ok {
				volume.SetVolume(value)
			}
		case <-ticker.C:
		}
	}
}

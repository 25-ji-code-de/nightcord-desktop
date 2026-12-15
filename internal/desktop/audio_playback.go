package desktop

import (
	"context"
	"net/http"
	"time"
)

var attachmentAudioGate = make(chan struct{}, 1)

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
	if err := p.controlDevice(ctx, device); err != nil {
		fail(err)
	}
}

func (p *attachmentAudio) controlDevice(ctx context.Context, device attachmentAudioDevice) error {
	ticker := time.NewTicker(audioVisualInterval)
	defer ticker.Stop()
	generation := uint64(0)
	for {
		if ctx.Err() != nil {
			return nil
		}
		state, err := device.Status()
		if err != nil {
			return err
		}
		p.emit(audioSnapshot{audioPosition: state, visualGeneration: generation})
		select {
		case <-ctx.Done():
			return nil
		case action := <-p.actions:
			if ctx.Err() != nil {
				return nil
			}
			switch action.kind {
			case "play":
				err = device.Play()
			case "pause":
				err = device.Pause()
			}
			if err != nil {
				return err
			}
		case seek := <-p.seeks:
			if ctx.Err() != nil {
				return nil
			}
			if err := device.Seek(seek.at); err != nil {
				return err
			}
			generation = seek.generation
		case value := <-p.volumes:
			if ctx.Err() != nil {
				return nil
			}
			if volume, ok := device.(interface{ SetVolume(float64) }); ok {
				volume.SetVolume(value)
			}
		case <-ticker.C:
		}
	}
}

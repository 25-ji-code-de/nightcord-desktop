package desktop

import (
	"context"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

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
	playback := &attachmentAudio{
		scope: scope, source: source, owner: owner, cancel: cancel,
		done: make(chan struct{}), updates: make(chan audioSnapshot, 1),
		actions: make(chan audioAction, 16), seeks: make(chan audioSeek, 1), volumes: make(chan float64, 1),
		initialVolume: audioVolume(volume), state: audioSnapshot{loading: true},
	}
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

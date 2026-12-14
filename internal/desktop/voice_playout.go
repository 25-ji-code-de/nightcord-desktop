package desktop

import (
	"context"
	"time"
)

// read and interrupt refer to one remote track. Cancellation interrupts even an
// idle ReadRTP; both the reader and decoder finish before this call returns.
func receiveVoiceAudio(ctx context.Context, read func() (voicePacket, error), interrupt func(), output chan []int16, meter *voiceMeter) error {
	decoder, err := newOpusDecoder()
	if err != nil {
		return err
	}
	defer func() {
		if decoder != nil {
			decoder.close()
		}
	}()
	ctx, cancel := context.WithCancel(ctx)
	incoming := make(chan voicePacket, voiceJitterPackets)
	done := make(chan struct{})
	interrupted := make(chan struct{})
	context.AfterFunc(ctx, func() { defer close(interrupted); interrupt() })
	defer func() { cancel(); <-done; <-interrupted }()

	go func() {
		defer close(done)
		defer close(incoming)
		readVoicePackets(ctx, read, incoming)
	}()

	var input <-chan voicePacket = incoming
	var jitter voiceJitter
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		input = jitter.drain(input)
		if input == nil && len(jitter.queue) == 0 {
			return nil
		}
		now := time.Now()
		if f, ok := jitter.pop(now); ok {
			if f.reset {
				decoder.close()
				decoder, err = newOpusDecoder()
				if err != nil {
					return err
				}
			}
			pcm, err := decoder.play(f, meter, now)
			if err != nil {
				return err
			}
			if ctx.Err() != nil || !queueVoiceFrame(ctx, output, pcm) {
				return nil
			}
			continue
		}
		var tick <-chan time.Time
		if jitter.active {
			timer.Reset(max(0, time.Until(jitter.nextAt)))
			tick = timer.C
		}
		select {
		case <-ctx.Done():
			return nil
		case p, ok := <-input:
			if !ok {
				input = nil
			} else {
				jitter.push(p, time.Now())
			}
		case <-tick:
		}
	}
}

func readVoicePackets(ctx context.Context, read func() (voicePacket, error), incoming chan voicePacket) {
	for {
		p, err := read()
		if err != nil || ctx.Err() != nil {
			return
		}
		p.samples = opusPacketSamples(p.payload)
		if p.samples == 0 {
			continue
		}

		if !queueVoiceFrame(ctx, incoming, p) {
			return
		}
	}
}

// Both queues favor live audio: drop the oldest frame when the consumer stalls.
func queueVoiceFrame[T any](ctx context.Context, queue chan T, frame T) bool {
	select {
	case queue <- frame:
		return true
	default:
	}
	select {
	case <-queue:
	default:
	}
	select {
	case queue <- frame:
		return true
	case <-ctx.Done():
		return false
	}
}

// Admit already-read packets (including the next packet's FEC) before
// playout. Bound the drain so a busy sender cannot starve cancellation.
func (j *voiceJitter) drain(input <-chan voicePacket) <-chan voicePacket {
	for range voiceJitterPackets {
		select {
		case p, ok := <-input:
			if !ok {
				return nil
			}
			j.push(p, time.Now())
		default:
			return input
		}
	}
	return input
}

func (d *opusDecoder) play(f voicePlayout, meter *voiceMeter, now time.Time) ([]int16, error) {
	if f.payload != nil {
		if pcm, err := d.decode(f.payload); err == nil {
			// Concealment must not revive the speaking indicator after mute.
			meter.observe(pcm, now)
			return pcm, nil
		}
	}
	pcm, err := d.recover(f.fec, f.samples)
	if err != nil && f.fec != nil {
		return d.conceal(f.samples)
	}
	return pcm, err
}

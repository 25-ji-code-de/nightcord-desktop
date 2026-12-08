package desktop

import (
	"context"
	"time"
)

const (
	voiceJitterDelay   = 40 * time.Millisecond
	voiceJitterHorizon = 240 * time.Millisecond
	voiceConcealLimit  = 120 * time.Millisecond
	voiceJitterPackets = 96 // 240 ms at Opus's minimum 2.5 ms packet duration.
)

type voicePacket struct {
	sequence  uint16
	timestamp uint32
	payload   []byte
	samples   int // per channel, at 48 kHz
}

type voicePlayout struct {
	payload []byte // nil asks the decoder for packet loss concealment (PLC)
	fec     []byte // following packet, retained for its own later playout
	samples int
	reset   bool
}

// Owned by the playout goroutine. RTP timestamps, including wraparound, define
// media order; wall time defines deadlines. No packet is decoded on arrival.
type voiceJitter struct {
	queue                             map[uint32]voicePacket
	active, priming, haveFloor, reset bool
	nextTimestamp                     uint32
	nextAt                            time.Time
	lastSamples, concealed            int
	lastSequence                      uint16
	haveSequence                      bool
}

func voiceSampleTime(samples int) time.Duration {
	return time.Duration(samples) * time.Second / 48000
}

func (j *voiceJitter) start(p voicePacket, now time.Time) {
	clear(j.queue)
	if j.queue == nil {
		j.queue = make(map[uint32]voicePacket)
	}
	j.active, j.priming, j.reset = true, true, true
	j.nextTimestamp, j.nextAt = p.timestamp, now.Add(voiceJitterDelay)
	j.lastSamples, j.concealed = p.samples, 0
	j.haveSequence = false
	j.queue[p.timestamp] = p
}

func (j *voiceJitter) push(p voicePacket, now time.Time) {
	if p.samples < 120 || p.samples > 5760 || p.samples%120 != 0 || len(p.payload) == 0 || len(p.payload) > 8192 {
		return
	}
	delta := int32(p.timestamp - j.nextTimestamp)
	if !j.active {
		if j.haveFloor && delta < 0 {
			return
		}
		j.start(p, now)
		return
	}
	horizon := int32(voiceJitterHorizon * 48000 / time.Second)
	if delta < 0 && (!j.priming || j.haveFloor || delta < -horizon || !now.Before(j.nextAt)) {
		return
	}
	for _, queued := range j.queue {
		if queued.sequence == p.sequence || queued.timestamp == p.timestamp {
			return
		}
	}
	if delta >= horizon || len(j.queue) >= voiceJitterPackets {
		// DTX, a discontinuity, or a stalled consumer: re-prime near live audio.
		j.start(p, now)
		return
	}
	if delta%120 != 0 {
		return
	}
	if delta < 0 {
		for timestamp := range j.queue {
			if int32(timestamp-p.timestamp) >= horizon {
				return
			}
		}
		j.nextTimestamp, j.lastSamples = p.timestamp, p.samples
	}
	j.queue[p.timestamp] = p
}

func (j *voiceJitter) pop(now time.Time) (voicePlayout, bool) {
	if !j.active || now.Before(j.nextAt) {
		return voicePlayout{}, false
	}
	if now.Sub(j.nextAt) > voiceConcealLimit {
		// Never rapidly replay a backlog after suspend or a slow system frame.
		var newest voicePacket
		found := false
		for _, p := range j.queue {
			if !found || int32(p.timestamp-newest.timestamp) > 0 {
				newest, found = p, true
			}
		}
		if found {
			j.start(newest, now)
		} else {
			j.active = false
		}
		return voicePlayout{}, false
	}
	f := voicePlayout{samples: j.lastSamples, reset: j.reset}
	if p, ok := j.queue[j.nextTimestamp]; ok {
		f.payload, f.samples = p.payload, p.samples
		delete(j.queue, j.nextTimestamp)
		j.lastSamples, j.concealed = p.samples, 0
		j.lastSequence, j.haveSequence = p.sequence, true
	} else {
		// A sender may change packet duration. Do not conceal past the next
		// known timestamp, and do not synthesize unlimited audio during DTX.
		var next voicePacket
		for _, p := range j.queue {
			if int32(p.timestamp-j.nextTimestamp) > 0 && (next.payload == nil || int32(p.timestamp-next.timestamp) < 0) {
				next = p
			}
		}
		if next.payload != nil {
			gap := int(int32(next.timestamp - j.nextTimestamp))
			f.samples = min(f.samples, gap)
			// Exactly one missing RTP sequence identifies the entire missing
			// packet duration, even across sequence/timestamp wrap or a change
			// in packet length. A continuous sequence with a timestamp gap is
			// DTX; multiple losses have ambiguous durations. Use PLC for both.
			// Never re-use FEC after part of this gap has already been played.
			if j.haveSequence && j.concealed == 0 && uint16(next.sequence-j.lastSequence) == 2 && gap <= 5760 {
				f.fec, f.samples = next.payload, gap
			}
		}
		f.samples = min(f.samples, 5760-j.concealed)
		if f.samples < 120 || f.samples%120 != 0 {
			j.active = false
			// Keep the next talkspurt if it arrived during a long DTX gap.
			var first voicePacket
			for _, p := range j.queue {
				if first.payload == nil || int32(p.timestamp-first.timestamp) < 0 {
					first = p
				}
			}
			if first.payload != nil {
				// Retain later packets too; start() intentionally clears its queue.
				j.active, j.priming, j.reset = true, true, true
				j.nextTimestamp, j.nextAt = first.timestamp, now.Add(voiceJitterDelay)
				j.lastSamples, j.concealed = first.samples, 0
				j.haveSequence = false
			}
			return voicePlayout{}, false
		}
		j.concealed += f.samples
	}
	j.priming, j.reset, j.haveFloor = false, false, true
	j.nextTimestamp += uint32(f.samples)
	j.nextAt = j.nextAt.Add(voiceSampleTime(f.samples))
	for timestamp := range j.queue {
		if int32(timestamp-j.nextTimestamp) < 0 {
			delete(j.queue, timestamp)
		}
	}
	return f, true
}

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
	var input <-chan voicePacket = incoming
	done := make(chan struct{})
	interrupted := make(chan struct{})
	context.AfterFunc(ctx, func() { defer close(interrupted); interrupt() })
	defer func() { cancel(); <-done; <-interrupted }()
	go func() {
		defer close(done)
		defer close(incoming)
		for {
			p, err := read()
			if err != nil || ctx.Err() != nil {
				return
			}
			p.samples = opusPacketSamples(p.payload)
			if p.samples == 0 {
				continue
			}
			select {
			case incoming <- p:
			default:
				select {
				case <-incoming:
				default:
				}
				select {
				case incoming <- p:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	var jitter voiceJitter
	timer := time.NewTimer(time.Hour)
	defer timer.Stop()
	for {
		if ctx.Err() != nil {
			return nil
		}
		// Admit packets already read before a due playout. In particular the
		// following packet's FEC must be available before concealing a loss.
		// Bound the drain so a busy sender cannot starve playback/cancellation.
	drain:
		for range voiceJitterPackets {
			select {
			case p, ok := <-input:
				if !ok {
					input = nil
					break drain
				}
				jitter.push(p, time.Now())
			default:
				break drain
			}
		}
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
			var pcm []int16
			decoded := false
			if f.payload != nil {
				pcm, err = decoder.decode(f.payload)
				decoded = err == nil
			}
			if f.payload == nil || err != nil {
				pcm, err = decoder.recover(f.fec, f.samples)
				if err != nil && f.fec != nil {
					pcm, err = decoder.conceal(f.samples)
				}
			}
			if err != nil {
				return err
			}
			// Concealment must not revive the speaking indicator after mute.
			if decoded {
				meter.observe(pcm, now)
			}
			if ctx.Err() != nil {
				return nil
			}
			select {
			case output <- pcm:
			default:
				select {
				case <-output:
				default:
				}
				select {
				case output <- pcm:
				case <-ctx.Done():
					return nil
				}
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

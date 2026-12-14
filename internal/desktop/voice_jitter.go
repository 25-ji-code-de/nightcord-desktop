package desktop

import "time"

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
	j.prime(p, now)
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
		f = j.lossFrame()
		if f.samples < 120 || f.samples%120 != 0 {
			j.resumeTalkspurt(now)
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

func (j *voiceJitter) prime(p voicePacket, now time.Time) {
	j.active, j.priming, j.reset = true, true, true
	j.nextTimestamp, j.nextAt = p.timestamp, now.Add(voiceJitterDelay)
	j.lastSamples, j.concealed = p.samples, 0
	j.haveSequence = false
}

func (j *voiceJitter) lossFrame() voicePlayout {
	f := voicePlayout{samples: j.lastSamples, reset: j.reset}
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
	return f
}

func (j *voiceJitter) resumeTalkspurt(now time.Time) {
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

		j.prime(first, now)
	}
}

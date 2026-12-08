package desktop

import (
	"context"
	"errors"
	"io"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

func jitterPacket(seq uint16, timestamp uint32, samples int) voicePacket {
	return voicePacket{sequence: seq, timestamp: timestamp, samples: samples, payload: []byte{byte(seq)}}
}

func TestVoiceJitterReordersWrapDuplicatesAndLatePackets(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	start := uint32(math.MaxUint32 - 959)
	// Both the 16-bit sequence and 32-bit timestamp wrap during startup.
	for _, n := range []int{1, 3, 2, 0, 2} {
		j.push(jitterPacket(uint16(65534+n), start+uint32(n*960), 960), now)
	}
	if _, ok := j.pop(now.Add(39 * time.Millisecond)); ok {
		t.Fatal("played before prebuffer deadline")
	}
	for i := 0; i < 4; i++ {
		at := now.Add(time.Duration(40+i*20) * time.Millisecond)
		f, ok := j.pop(at)
		if !ok || !slices.Equal(f.payload, []byte{byte(65534 + i)}) || f.samples != 960 || f.reset != (i == 0) {
			t.Fatalf("frame %d: %+v / %v", i, f, ok)
		}
		j.push(jitterPacket(uint16(65534+i), start+uint32(i*960), 960), at)
	}
	if len(j.queue) != 0 {
		t.Fatal("duplicate/late audio was retained")
	}
}

func TestVoiceJitterLossVariableDurationAndSilence(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	j.push(jitterPacket(10, 0, 960), now)
	j.push(jitterPacket(12, 1440, 2880), now) // lost 10 ms before a 60 ms packet
	for i, want := range []struct {
		at      time.Duration
		samples int
		payload bool
	}{
		{40 * time.Millisecond, 960, true}, {60 * time.Millisecond, 480, false},
		{70 * time.Millisecond, 2880, true}, {130 * time.Millisecond, 2880, false},
		{190 * time.Millisecond, 2880, false},
	} {
		f, ok := j.pop(now.Add(want.at))
		if !ok || f.samples != want.samples || (f.payload != nil) != want.payload {
			t.Fatalf("step %d: %+v", i, f)
		}
	}
	if _, ok := j.pop(now.Add(250 * time.Millisecond)); ok || j.active {
		t.Fatal("PLC continued beyond 120 ms")
	}
	j.push(jitterPacket(11, 960, 480), now.Add(time.Second))
	if j.active {
		t.Fatal("late lost packet restarted audio")
	}
	j.push(jitterPacket(13, 48000, 960), now.Add(time.Second))
	f, ok := j.pop(now.Add(time.Second + voiceJitterDelay))
	if !ok || !f.reset || !slices.Equal(f.payload, []byte{13}) {
		t.Fatal("talkspurt did not re-prime")
	}
}

func TestVoiceJitterRetainsTalkspurtAfterConcealLimit(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	j.push(jitterPacket(1, 0, 960), now)
	j.push(jitterPacket(2, 9600, 960), now)
	for at := 40; at <= 160; at += 20 {
		j.pop(now.Add(time.Duration(at) * time.Millisecond))
	}
	if _, ok := j.pop(now.Add(180 * time.Millisecond)); ok {
		t.Fatal("unbounded concealment")
	}
	f, ok := j.pop(now.Add(220 * time.Millisecond))
	if !ok || !f.reset || !slices.Equal(f.payload, []byte{2}) {
		t.Fatalf("lost queued talkspurt: %+v", f)
	}
}

func TestVoiceJitterBoundsAndSuspend(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	for i := 0; i < 10000; i++ {
		j.push(jitterPacket(uint16(i), uint32(i*120), 120), now)
		if len(j.queue) > voiceJitterPackets {
			t.Fatal("unbounded jitter queue")
		}
		for ts := range j.queue {
			if delta := int32(ts - j.nextTimestamp); delta < 0 || delta >= 11520 {
				t.Fatal("unbounded timestamp window")
			}
		}
	}
	if _, ok := j.pop(now.Add(time.Second)); ok {
		t.Fatal("replayed stale backlog after suspend")
	}
	f, ok := j.pop(now.Add(time.Second + voiceJitterDelay))
	if !ok || !f.reset || !slices.Equal(f.payload, []byte{15}) {
		t.Fatalf("did not resume with latest packet: %+v", f)
	}
	for _, p := range []voicePacket{
		jitterPacket(1, j.nextTimestamp+1, 960), jitterPacket(2, j.nextTimestamp, 119),
		jitterPacket(3, j.nextTimestamp, 5761), {sequence: 4, timestamp: j.nextTimestamp, samples: 960, payload: make([]byte, 8193)},
	} {
		j.push(p, now.Add(time.Second))
	}
	if len(j.queue) != 0 {
		t.Fatal("invalid packet changed jitter queue")
	}
}

func TestOpusPacketDurationAndConcealment(t *testing.T) {
	e, err := newOpusEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	d, err := newOpusDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	packet, err := e.encode(make([]int16, 960))
	if err != nil || opusPacketSamples(packet) != 960 {
		t.Fatal("wrong 20 ms duration", err)
	}
	for _, p := range [][]byte{nil, {3}, {3, 63}, make([]byte, 8193)} {
		if opusPacketSamples(p) != 0 {
			t.Fatal("invalid duration accepted")
		}
	}
	if _, err := d.decode(packet); err != nil {
		t.Fatal(err)
	}
	for _, samples := range []int{120, 240, 480, 960, 1920, 2880, 5760} {
		pcm, err := d.conceal(samples)
		if err != nil || len(pcm) != samples*2 {
			t.Fatalf("PLC %d: %d / %v", samples, len(pcm), err)
		}
	}
	for _, n := range []int{0, 119, 121, 5761} {
		if _, err := d.conceal(n); err == nil {
			t.Fatal("invalid PLC duration")
		}
	}
}

func TestVoiceReceivePlayoutWithRealOpus(t *testing.T) {
	for _, lost := range []bool{false, true} {
		t.Run(map[bool]string{false: "reorder", true: "loss"}[lost], func(t *testing.T) {
			e, err := newOpusEncoder()
			if err != nil {
				t.Fatal(err)
			}
			defer e.close()
			d, err := newOpusDecoder()
			if err != nil {
				t.Fatal(err)
			}
			defer d.close()
			var packets []voicePacket
			var expected [][]int16
			for i := 0; i < 4; i++ {
				pcm := make([]int16, 960)
				for k := range pcm {
					pcm[k] = int16(9000 * math.Sin(float64(i*960+k)*2*math.Pi*440/48000))
				}
				data, err := e.encode(pcm)
				if err != nil {
					t.Fatal(err)
				}
				packets = append(packets, voicePacket{sequence: uint16(i), timestamp: uint32(i * 960), payload: data})
			}
			for i, packet := range packets {
				var decoded []int16
				if lost && i == 1 {
					decoded, err = d.recover(packets[2].payload, 960)
				} else {
					decoded, err = d.decode(packet.payload)
				}
				if err != nil {
					t.Fatal(err)
				}
				expected = append(expected, decoded)
			}
			order := []int{0, 2, 1, 3, 2}
			if lost {
				order = []int{0, 3, 2, 2}
			}
			next := 0
			output := make(chan []int16, 8)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			var interrupted bool
			err = receiveVoiceAudio(ctx, func() (voicePacket, error) {
				if next == len(order) {
					return voicePacket{}, io.EOF
				}
				p := packets[order[next]]
				next++
				return p, nil
			}, func() { interrupted = true }, output, nil)
			if err != nil {
				t.Fatal(err)
			}
			if !interrupted || len(output) != 4 {
				t.Fatalf("cleanup=%v, frames=%d", interrupted, len(output))
			}
			for i, want := range expected {
				if !slices.Equal(<-output, want) {
					t.Fatalf("PCM frame %d differs from ordered libopus decoding", i)
				}
			}
		})
	}
}

func TestVoiceReceiveCancelsIdleReaderAndBackpressure(t *testing.T) {
	e, err := newOpusEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer e.close()
	payload, err := e.encode(make([]int16, 960))
	if err != nil {
		t.Fatal(err)
	}
	for _, flood := range []bool{false, true} {
		t.Run(map[bool]string{false: "idle", true: "blocked output"}[flood], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			unblock := make(chan struct{})
			ready := make(chan struct{})
			var once sync.Once
			done := make(chan error, 1)
			sequence := uint16(0)
			go func() {
				done <- receiveVoiceAudio(ctx, func() (voicePacket, error) {
					once.Do(func() { close(ready) })
					if !flood || sequence >= 3 {
						<-unblock
						return voicePacket{}, io.EOF
					}
					p := voicePacket{sequence: sequence, timestamp: uint32(sequence) * 960, payload: payload}
					sequence++
					return p, nil
				}, func() { close(unblock) }, make(chan []int16), nil)
			}()
			<-ready
			if flood {
				time.Sleep(80 * time.Millisecond)
			}
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("receive leaked a blocked reader/player")
			}
		})
	}
}

// A failing output must release the actual Pion read while the peer connection
// is still open and no further packets arrive. Closing the peer in the test
// before this assertion would hide a leaked receive goroutine.
func TestVoiceRemoteTrackPlaybackFailureStopsRead(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	sender, err := newVoicePeer(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer sender.Close()
	receiver, err := newVoicePeer(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "fixture", "remote")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sender.AddTrack(track); err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	v := &voiceClient{ctx: ctx, commands: make(chan voiceCommand, 4), playback: func(context.Context, <-chan []int16, func() float64) error {
		return errors.New("fixture output failure")
	}}
	receiver.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		v.playTrack(ctx, receiver, remote, "remote", &voiceMeter{ctx: ctx})
		close(finished)
	})
	offer, err := sender.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := gatherVoice(ctx, sender, offer); err != nil {
		t.Fatal(err)
	}
	if err := receiver.SetRemoteDescription(*sender.LocalDescription()); err != nil {
		t.Fatal(err)
	}
	answer, err := receiver.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := gatherVoice(ctx, receiver, answer); err != nil {
		t.Fatal(err)
	}
	if err := sender.SetRemoteDescription(*receiver.LocalDescription()); err != nil {
		t.Fatal(err)
	}
	if err := waitVoice(ctx, sender); err != nil {
		t.Fatal(err)
	}
	encoder, err := newOpusEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.close()
	packet, err := encoder.encode(make([]int16, 960))
	if err != nil {
		t.Fatal(err)
	}
	if err := track.WriteSample(media.Sample{Data: packet, Duration: 20 * time.Millisecond}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-finished:
	case <-ctx.Done():
		t.Fatal("playback failure left actual ReadRTP blocked")
	}
	select {
	case command := <-v.commands:
		if command.kind != "playback-failed" || command.peer != receiver {
			t.Fatal("failure lost its peer identity")
		}
	default:
		t.Fatal("output failure not reported")
	}
}

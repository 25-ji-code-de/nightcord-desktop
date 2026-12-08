package desktop

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestVoiceJitterFECBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name           string
		sequence       uint16
		gap, following int
		fec            bool
	}{
		{"single", 2, 960, 960, true},
		{"short", 2, 480, 2880, true},
		{"long", 2, 2880, 480, true},
		{"max", 2, 5760, 960, true},
		{"dtx", 1, 960, 960, false},
		{"multiple", 3, 1920, 960, false},
		{"discontinuity", 2, 5880, 960, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Unix(1, 0)
			var j voiceJitter
			// Both counters wrap at the lost packet.
			start := uint32(0xfffffc40)
			j.push(jitterPacket(65535, start, 960), now)
			next := jitterPacket(uint16(65535+uint32(tc.sequence)), start+960+uint32(tc.gap), tc.following)
			j.push(next, now)
			j.pop(now.Add(voiceJitterDelay))
			f, ok := j.pop(now.Add(voiceJitterDelay + 20*time.Millisecond))
			if !ok || f.payload != nil || (f.fec != nil) != tc.fec {
				t.Fatalf("unexpected recovery: %+v", f)
			}
			if tc.fec {
				if f.samples != tc.gap || !slices.Equal(f.fec, next.payload) {
					t.Fatal("FEC duration/payload does not describe the lost packet")
				}
				f, ok = j.pop(now.Add(voiceJitterDelay + 20*time.Millisecond + voiceSampleTime(tc.gap)))
				if !ok || !slices.Equal(f.payload, next.payload) || f.fec != nil || f.samples != tc.following {
					t.Fatal("FEC consumed or changed the following packet")
				}
			}
		})
	}
}

func TestVoiceJitterFECArrivalDeadline(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	j.push(jitterPacket(0, 0, 960), now)
	j.pop(now.Add(40 * time.Millisecond))
	f, _ := j.pop(now.Add(60 * time.Millisecond))
	if f.fec != nil || f.payload != nil {
		t.Fatal("no following packet: must use PLC immediately")
	}
	// A long lost packet has already been partially concealed. Its FEC cannot
	// now rewind the decoder and replay that earlier interval.
	j.push(jitterPacket(2, 2880, 960), now.Add(61*time.Millisecond))
	f, _ = j.pop(now.Add(80 * time.Millisecond))
	if f.fec != nil || f.samples != 960 {
		t.Fatal("late FEC replayed already concealed audio")
	}
	j.push(jitterPacket(1, 960, 1920), now.Add(81*time.Millisecond))
	f, _ = j.pop(now.Add(100 * time.Millisecond))
	if !slices.Equal(f.payload, []byte{2}) {
		t.Fatal("late missing packet replaced current audio")
	}
}

type opusFECStream struct {
	Name    string
	Samples []int
	Packets [][]byte
}

func fecStreams(t *testing.T) []opusFECStream {
	t.Helper()
	data, err := os.ReadFile("testdata/opus-fec.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct{ Streams []opusFECStream }
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	return fixture.Streams
}

// Invoke the documented C API directly to provide an oracle independent of
// the jitter scheduler and the Go recovery wrapper.
func fecOracle(t *testing.T, packets [][]byte, samples []int, fec bool) [][]int16 {
	t.Helper()
	d, err := newOpusDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	var frames [][]int16
	for i, packet := range packets {
		var data *byte
		size, flag := len(packet), int32(0)
		if i == 2 {
			if fec {
				packet, flag = packets[i+1], 1
			} else {
				packet = nil
			}
			size = len(packet)
		}
		if size > 0 {
			data = &packet[0]
		}
		pcm := make([]int16, samples[i]*2)
		n := opusAPI.decode(d.handle, data, int32(size), &pcm[0], int32(samples[i]), flag)
		runtime.KeepAlive(packet)
		if n != int32(samples[i]) {
			t.Fatalf("oracle decode %d: %d", i, n)
		}
		frames = append(frames, pcm)
	}
	return frames
}

func TestVoiceReceiveFECWithRealOpus(t *testing.T) {
	for _, stream := range fecStreams(t) {
		t.Run(stream.Name, func(t *testing.T) {
			expected := fecOracle(t, stream.Packets, stream.Samples, true)
			plc := fecOracle(t, stream.Packets, stream.Samples, false)
			if stream.Name == "speech-fec" && slices.Equal(expected[2], plc[2]) {
				t.Fatal("fixture has no usable redundant speech; it only exercises PLC")
			}
			if (stream.Name == "speech-no-fec" || stream.Name == "celt") && !slices.Equal(expected[2], plc[2]) {
				t.Fatal("fixture expected to use PLC fallback")
			}
			var packets []voicePacket
			timestamp := uint32(0xfffff880)
			for i, payload := range stream.Packets {
				if opusPacketSamples(payload) != stream.Samples[i] {
					t.Fatal("fixture duration")
				}
				if i != 2 {
					packets = append(packets, voicePacket{sequence: uint16(65534 + i), timestamp: timestamp, payload: payload})
				}
				timestamp += uint32(stream.Samples[i])
			}
			// Swap the two future packets: recovery must use RTP order.
			packets[2], packets[3] = packets[3], packets[2]
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			output := make(chan []int16, len(expected)+1)
			next := 0
			err := receiveVoiceAudio(ctx, func() (voicePacket, error) {
				if next == len(packets) {
					return voicePacket{}, io.EOF
				}
				p := packets[next]
				next++
				return p, nil
			}, func() {}, output, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(output) != len(expected) {
				t.Fatalf("frames=%d want=%d", len(output), len(expected))
			}
			for i, want := range expected {
				if !slices.Equal(<-output, want) {
					t.Fatalf("frame %d differs from C FEC oracle", i)
				}
			}
		})
	}
}

func TestOpusFECRejectsInvalidInput(t *testing.T) {
	d, err := newOpusDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	for _, samples := range []int{0, 119, 121, 5761} {
		if _, err := d.recover([]byte{0}, samples); err == nil {
			t.Fatal("invalid duration")
		}
	}
	for _, packet := range [][]byte{make([]byte, 8193), {3}, {3, 63}} {
		if _, err := d.recover(packet, 960); err == nil {
			t.Fatal("invalid packet")
		}
	}
	if pcm, err := d.conceal(960); err != nil || len(pcm) != 1920 {
		t.Fatal("PLC after error", err)
	}
}

func TestVoiceReceiveCorruptFECFallsBackAndContinues(t *testing.T) {
	stream := fecStreams(t)[0]
	corrupt := []byte{2, 255} // valid 20 ms TOC; invalid VBR frame lengths
	if opusPacketSamples(corrupt) != 960 {
		t.Fatal("fixture must reach the decoder")
	}
	d, err := newOpusDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer d.close()
	var expected [][]int16
	var packets []voicePacket
	for i, packet := range stream.Packets {
		if i == 3 {
			packet = corrupt
		}
		if i != 2 {
			packets = append(packets, voicePacket{sequence: uint16(i), timestamp: uint32(i * 960), payload: packet})
		}
		var pcm []int16
		if i == 2 || i == 3 {
			pcm, err = d.conceal(960)
		} else {
			pcm, err = d.decode(packet)
		}
		if err != nil {
			t.Fatal(err)
		}
		expected = append(expected, pcm)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	output := make(chan []int16, len(expected)+1)
	next := 0
	err = receiveVoiceAudio(ctx, func() (voicePacket, error) {
		if next == len(packets) {
			return voicePacket{}, io.EOF
		}
		p := packets[next]
		next++
		return p, nil
	}, func() {}, output, nil)
	if err != nil || len(output) != len(expected) {
		t.Fatalf("recovery aborted: %v, frames=%d", err, len(output))
	}
	for i, want := range expected {
		if !slices.Equal(<-output, want) {
			t.Fatalf("corrupt FEC changed frame %d", i)
		}
	}
}

func TestVoiceJitterFECResetDiscardsOldSequence(t *testing.T) {
	now := time.Unix(1, 0)
	var j voiceJitter
	j.push(jitterPacket(1, 0, 960), now)
	j.pop(now.Add(40 * time.Millisecond))
	j.push(jitterPacket(3, 48000, 960), now.Add(time.Second))
	f, ok := j.pop(now.Add(time.Second + voiceJitterDelay))
	if !ok || !f.reset || f.fec != nil || !slices.Equal(f.payload, []byte{3}) {
		t.Fatal("resumption tried to repair the previous talkspurt")
	}
}

func TestVoiceReceiveAdvertisesFEC(t *testing.T) {
	p, err := newVoicePeer(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if _, err := p.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio); err != nil {
		t.Fatal(err)
	}
	offer, err := p.CreateOffer(nil)
	if err != nil || !strings.Contains(offer.SDP, "useinbandfec=1") {
		t.Fatal("FEC capability absent", err)
	}
}

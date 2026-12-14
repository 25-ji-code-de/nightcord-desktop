//go:build linux

package desktop

import (
	"context"
	"errors"
	"runtime"
	"strings"
	"time"
	"unsafe"
)

func (p *pulseConnection) openStream(ctx context.Context, device string, capture bool) error {
	if strings.ContainsRune(device, 0) || len(device) > 4095 {
		return errors.New("输入设备标识无效")
	}
	spec := pulseSampleSpec{Format: 3, Rate: 48000, Channels: 2} // PA_SAMPLE_S16LE
	name := "Nightcord voice playback"
	if capture {
		spec.Channels = 1
		name = "Nightcord microphone"
	}
	p.stream = pulseAPI.streamNew(p.context, name, &spec, 0)
	if p.stream == 0 {
		return p.failure()
	}
	var dev *byte
	if device != "" {
		bytes := append([]byte(device), 0)
		dev = &bytes[0]
	}
	// Server-side bounded buffers: 200ms maximum, 40ms target / 20ms fragments.
	unit := uint32(48000*2) * uint32(spec.Channels)
	attr := pulseBufferAttr{Maxlength: unit / 5, Tlength: unit / 25, Prebuf: 0, Minreq: unit / 100, Fragsize: unit / 50}
	flags := uint32(0x2000) // PA_STREAM_ADJUST_LATENCY
	if capture && device != "" {
		flags |= 0x200
	} // DONT_MOVE: unplug must not silently select another microphone.
	var result int32
	if capture {
		result = pulseAPI.connectRecord(p.stream, dev, &attr, flags)
	} else {
		result = pulseAPI.connectPlayback(p.stream, nil, &attr, flags, 0, 0)
	}
	if result < 0 {
		return p.failure()
	}
	return p.wait(ctx, func() bool { return pulseAPI.streamState(p.stream) == 2 })
}

func capturePCM(ctx context.Context, device string, consume func([]int16) error, ready func()) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, err := openPulse(ctx)
	if err != nil {
		return err
	}
	defer p.close()
	if err = p.openStream(ctx, device, true); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	ready()
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	var frame [960]int16
	used := 0
	for {
		if err = p.pump(ctx); err != nil {
			return err
		}
		// A server fragment may contain a partial frame, many frames, or a hole.
		// Bound processing per tick so a resumed worker cannot spin indefinitely.
		for i := 0; i < 16; i++ {
			var data unsafe.Pointer
			var size uintptr
			if pulseAPI.peek(p.stream, &data, &size) < 0 {
				return p.failure()
			}
			if size == 0 {
				break
			}
			if size%2 != 0 || size > 48000*2 {
				pulseAPI.drop(p.stream)
				return errors.New("输入设备返回无效音频")
			}
			var samples []int16
			if data != nil {
				samples = unsafe.Slice((*int16)(data), int(size/2))
			}
			for offset := 0; offset < int(size/2); {
				if err = ctx.Err(); err != nil {
					pulseAPI.drop(p.stream)
					return err
				}
				n := min(960-used, int(size/2)-offset)
				if samples == nil {
					clear(frame[used : used+n])
				} else {
					copy(frame[used:used+n], samples[offset:offset+n])
				}
				used += n
				offset += n
				if used == 960 {
					if err = consume(frame[:]); err != nil {
						pulseAPI.drop(p.stream)
						return err
					}
					used = 0
				}
			}
			if pulseAPI.drop(p.stream) < 0 {
				return p.failure()
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

func playPCM(ctx context.Context, packets <-chan []int16, volume func() float64) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	p, err := openPulse(ctx)
	if err != nil {
		return err
	}
	defer p.close()
	if err = p.openStream(ctx, "", false); err != nil {
		return err
	}
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	var pending []int16
	var scaled [5760 * 2]int16
	for {
		if err = p.pump(ctx); err != nil {
			return err
		}
		if len(pending) == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case pcm, ok := <-packets:
				if !ok {
					return nil
				}
				if len(pcm) == 0 {
					continue
				}
				if len(pcm)%2 != 0 || len(pcm) > len(scaled) {
					return errors.New("输出音频帧大小无效")
				}
				pending = pcm
			case <-tick.C:
				continue
			}
		}
		size := pulseAPI.writable(p.stream)
		if size == ^uintptr(0) {
			return p.failure()
		}
		n := min(len(pending), int(min(size, uintptr(len(scaled)*2)))/4*2)
		if n > 0 {
			if err = ctx.Err(); err != nil {
				return err
			}
			scaleVoicePCM(scaled[:n], pending[:n], volume())
			// A nil free callback makes libpulse copy before returning.
			if pulseAPI.write(p.stream, &scaled[0], uintptr(n*2), 0, 0, 0) < 0 {
				return p.failure()
			}
			pending = pending[n:]
		}
		// Short Opus packets can arrive every 2.5ms. Only wait when the
		// device applies backpressure; a per-packet 4ms wait would underrun.
		if len(pending) == 0 {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}

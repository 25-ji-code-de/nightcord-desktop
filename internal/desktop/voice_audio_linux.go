//go:build linux

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Use libpulse's asynchronous API, driven only by the owning locked worker.
// No blocking device read/write and no retained Go pointers: cancellation also
// works with an idle stream, a suspended server, or an unfinished connection.
var pulseAPI struct {
	once              sync.Once
	err               error
	mainloopNew       func() uintptr
	mainloopFree      func(uintptr)
	mainloopAPI       func(uintptr) uintptr
	iterate           func(uintptr, int32, *int32) int32
	contextNew        func(uintptr, string) uintptr
	contextConnect    func(uintptr, *byte, uint32, uintptr) int32
	contextState      func(uintptr) int32
	contextErrno      func(uintptr) int32
	contextDisconnect func(uintptr)
	contextUnref      func(uintptr)
	strerror          func(int32) string
	sourceList        func(uintptr, uintptr, uintptr) uintptr
	operationState    func(uintptr) int32
	operationCancel   func(uintptr)
	operationUnref    func(uintptr)
	streamNew         func(uintptr, string, *pulseSampleSpec, uintptr) uintptr
	streamState       func(uintptr) int32
	connectRecord     func(uintptr, *byte, *pulseBufferAttr, uint32) int32
	connectPlayback   func(uintptr, *byte, *pulseBufferAttr, uint32, uintptr, uintptr) int32
	streamDisconnect  func(uintptr) int32
	streamUnref       func(uintptr)
	peek              func(uintptr, *unsafe.Pointer, *uintptr) int32
	drop              func(uintptr) int32
	writable          func(uintptr) uintptr
	write             func(uintptr, *int16, uintptr, uintptr, int64, int32) int32
}

type pulseSampleSpec struct {
	Format   int32
	Rate     uint32
	Channels uint8
}
type pulseBufferAttr struct{ Maxlength, Tlength, Prebuf, Minreq, Fragsize uint32 }

// The stable prefix of pa_source_info through monitor_of_sink (introspect.h).
type pulseSourceInfo struct {
	Name        *byte
	Index       uint32
	Description *byte
	Sample      pulseSampleSpec
	ChannelMap  struct {
		Channels  uint8
		Positions [32]int32
	}
	Owner  uint32
	Volume struct {
		Channels uint8
		Values   [32]uint32
	}
	Mute    int32
	Monitor uint32
}

func loadPulse() error {
	pulseAPI.once.Do(func() {
		lib, err := purego.Dlopen("libpulse.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			pulseAPI.err = errors.New("无法加载音频库，请安装 libpulse0")
			return
		}
		for _, b := range []struct {
			name   string
			target any
		}{
			{"pa_mainloop_new", &pulseAPI.mainloopNew}, {"pa_mainloop_free", &pulseAPI.mainloopFree}, {"pa_mainloop_get_api", &pulseAPI.mainloopAPI}, {"pa_mainloop_iterate", &pulseAPI.iterate},
			{"pa_context_new", &pulseAPI.contextNew}, {"pa_context_connect", &pulseAPI.contextConnect}, {"pa_context_get_state", &pulseAPI.contextState}, {"pa_context_errno", &pulseAPI.contextErrno}, {"pa_context_disconnect", &pulseAPI.contextDisconnect}, {"pa_context_unref", &pulseAPI.contextUnref}, {"pa_strerror", &pulseAPI.strerror},
			{"pa_context_get_source_info_list", &pulseAPI.sourceList}, {"pa_operation_get_state", &pulseAPI.operationState}, {"pa_operation_cancel", &pulseAPI.operationCancel}, {"pa_operation_unref", &pulseAPI.operationUnref},
			{"pa_stream_new", &pulseAPI.streamNew}, {"pa_stream_get_state", &pulseAPI.streamState}, {"pa_stream_connect_record", &pulseAPI.connectRecord}, {"pa_stream_connect_playback", &pulseAPI.connectPlayback}, {"pa_stream_disconnect", &pulseAPI.streamDisconnect}, {"pa_stream_unref", &pulseAPI.streamUnref},
			{"pa_stream_peek", &pulseAPI.peek}, {"pa_stream_drop", &pulseAPI.drop}, {"pa_stream_writable_size", &pulseAPI.writable}, {"pa_stream_write", &pulseAPI.write},
		} {
			address, e := purego.Dlsym(lib, b.name)
			if e != nil {
				pulseAPI.err = e
				return
			}
			purego.RegisterFunc(b.target, address)
		}
	})
	return pulseAPI.err
}

func voiceInputSupported() bool { return true }

type pulseConnection struct{ loop, context, stream uintptr }

func (p *pulseConnection) close() {
	if p.stream != 0 {
		pulseAPI.streamDisconnect(p.stream)
		pulseAPI.streamUnref(p.stream)
	}
	if p.context != 0 {
		pulseAPI.contextDisconnect(p.context)
		pulseAPI.contextUnref(p.context)
	}
	if p.loop != 0 {
		pulseAPI.mainloopFree(p.loop)
	}
}
func (p *pulseConnection) failure() error {
	return fmt.Errorf("音频设备不可用，请检查系统声音设置后重试：%s", pulseAPI.strerror(pulseAPI.contextErrno(p.context)))
}
func (p *pulseConnection) pump(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// Drain ready events, but never starve cancellation or consume a CPU core.
	for i := 0; i < 32; i++ {
		n := pulseAPI.iterate(p.loop, 0, nil)
		if n < 0 {
			return p.failure()
		}
		if n == 0 {
			break
		}
	}
	if pulseAPI.contextState(p.context) >= 5 || (p.stream != 0 && pulseAPI.streamState(p.stream) >= 3) {
		return p.failure()
	}
	return ctx.Err()
}
func (p *pulseConnection) wait(ctx context.Context, ready func() bool) error {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	tick := time.NewTicker(4 * time.Millisecond)
	defer tick.Stop()
	for {
		if err := p.pump(ctx); err != nil {
			return err
		}
		if ready() {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return errors.New("音频设备响应超时，请检查系统声音设置后重试")
		case <-tick.C:
		}
	}
}
func openPulse(ctx context.Context) (*pulseConnection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := loadPulse(); err != nil {
		return nil, err
	}
	p := &pulseConnection{loop: pulseAPI.mainloopNew()}
	if p.loop == 0 {
		return nil, errors.New("无法创建音频事件循环")
	}
	p.context = pulseAPI.contextNew(pulseAPI.mainloopAPI(p.loop), "Nightcord")
	if p.context == 0 {
		p.close()
		return nil, errors.New("无法创建音频连接")
	}
	// NOAUTOSPAWN: connect to the user's PulseAudio / PipeWire-Pulse service.
	var server *byte
	if address := os.Getenv("PULSE_SERVER"); address != "" {
		bytes := append([]byte(address), 0)
		server = &bytes[0]
	}
	if pulseAPI.contextConnect(p.context, server, 1, 0) < 0 {
		err := p.failure()
		p.close()
		return nil, err
	}
	if err := p.wait(ctx, func() bool { return pulseAPI.contextState(p.context) == 4 }); err != nil {
		p.close()
		return nil, err
	}
	return p, nil
}

var pulseLists sync.Map
var pulseListID atomic.Uint64

type pulseInputs struct {
	inputs []voiceInput
	done   bool
	err    error
}

var pulseSourceCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(func(_ uintptr, info *pulseSourceInfo, end int32, token uintptr) {
		value, ok := pulseLists.Load(token)
		if !ok {
			return
		}
		list := value.(*pulseInputs)
		if end != 0 {
			list.done = true
			if end < 0 {
				list.err = errors.New("无法读取输入设备列表")
			}
			return
		}
		if info == nil || info.Monitor != ^uint32(0) {
			return
		} // Never offer loopback monitors as microphones.
		id, label := pulseString(info.Name), pulseString(info.Description)
		if id == "" {
			return
		}
		if label == "" {
			label = id
		}
		if len(list.inputs) >= 1024 {
			list.err = errors.New("输入设备数量无效")
			return
		}
		list.inputs = append(list.inputs, voiceInput{ID: id, Label: label})
	})
})

func pulseString(p *byte) string {
	if p == nil {
		return ""
	}
	b := make([]byte, 0, 64)
	for i := 0; i < 4096; i++ {
		c := *(*byte)(unsafe.Add(unsafe.Pointer(p), i))
		if c == 0 {
			return string(b)
		}
		b = append(b, c)
	}
	return ""
}
func listVoiceInputs() ([]voiceInput, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	p, err := openPulse(ctx)
	if err != nil {
		return nil, err
	}
	defer p.close()
	list := &pulseInputs{}
	token := uintptr(pulseListID.Add(1))
	pulseLists.Store(token, list)
	defer pulseLists.Delete(token)
	op := pulseAPI.sourceList(p.context, pulseSourceCallback(), token)
	if op == 0 {
		return nil, p.failure()
	}
	defer pulseAPI.operationUnref(op)
	err = p.wait(ctx, func() bool { return list.done || pulseAPI.operationState(op) != 0 })
	if err != nil {
		pulseAPI.operationCancel(op)
		return nil, err
	}
	if list.err != nil {
		return nil, list.err
	}
	if !list.done {
		return nil, errors.New("输入设备读取被中断")
	}
	return list.inputs, nil
}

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

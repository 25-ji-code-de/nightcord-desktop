//go:build linux

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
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

//go:build windows

package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

// The application and media transport are Go. libopus is the upstream codec;
// WinMM owns capture/playback buffers allocated outside the Go heap.
var opusAPI struct {
	once           sync.Once
	err            error
	library        *windows.DLL
	encoderCreate  func(int32, int32, int32, *int32) uintptr
	encoderDestroy func(uintptr)
	encode         func(uintptr, *int16, int32, *byte, int32) int32
	decoderCreate  func(int32, int32, *int32) uintptr
	decoderDestroy func(uintptr)
	decode         func(uintptr, *byte, int32, *int16, int32, int32) int32
}

func loadOpus() error {
	opusAPI.once.Do(func() {
		executable, err := os.Executable()
		if err != nil {
			opusAPI.err = err
			return
		}
		candidates := []string{filepath.Join(filepath.Dir(executable), "opus.dll")}
		// Development runs start at the module root; package tests start at
		// internal/desktop. Only use a build directory beside this module.
		if cwd, e := os.Getwd(); e == nil {
			for _, root := range []string{cwd, filepath.Join(cwd, "..", "..")} {
				if _, e := os.Stat(filepath.Join(root, "go.mod")); e == nil {
					candidates = append(candidates, filepath.Join(root, "build", "opus.dll"))
				}
			}
		}
		for _, path := range candidates {
			if _, e := os.Stat(path); e != nil {
				continue
			}
			opusAPI.library, err = windows.LoadDLL(path)
			if err == nil {
				break
			}
		}
		if opusAPI.library == nil {
			opusAPI.err = errors.New("找不到 opus.dll，请将音频库与程序放在同一目录")
			return
		}
		for _, binding := range []struct {
			name   string
			target any
		}{{"opus_encoder_create", &opusAPI.encoderCreate}, {"opus_encoder_destroy", &opusAPI.encoderDestroy}, {"opus_encode", &opusAPI.encode}, {"opus_decoder_create", &opusAPI.decoderCreate}, {"opus_decoder_destroy", &opusAPI.decoderDestroy}, {"opus_decode", &opusAPI.decode}} {
			proc, e := opusAPI.library.FindProc(binding.name)
			if e != nil {
				opusAPI.err = e
				return
			}
			purego.RegisterFunc(binding.target, proc.Addr())
		}
	})
	return opusAPI.err
}

type opusEncoder struct{ handle uintptr }

func newOpusEncoder() (*opusEncoder, error) {
	if err := loadOpus(); err != nil {
		return nil, err
	}
	var status int32
	h := opusAPI.encoderCreate(48000, 1, 2048, &status)
	if h == 0 || status != 0 {
		return nil, fmt.Errorf("Opus 编码器：%d", status)
	}
	return &opusEncoder{h}, nil
}
func (e *opusEncoder) encode(pcm []int16) ([]byte, error) {
	if len(pcm) != 960 {
		return nil, errors.New("需要 20 毫秒的 PCM 音频")
	}
	out := make([]byte, 4000)
	n := opusAPI.encode(e.handle, &pcm[0], 960, &out[0], int32(len(out)))
	runtime.KeepAlive(pcm)
	if n < 0 {
		return nil, fmt.Errorf("Opus 编码：%d", n)
	}
	return out[:n], nil
}
func (e *opusEncoder) close() {
	if e.handle != 0 {
		opusAPI.encoderDestroy(e.handle)
		e.handle = 0
	}
}

type opusDecoder struct{ handle uintptr }

func newOpusDecoder() (*opusDecoder, error) {
	if err := loadOpus(); err != nil {
		return nil, err
	}
	var status int32
	h := opusAPI.decoderCreate(48000, 2, &status)
	if h == 0 || status != 0 {
		return nil, fmt.Errorf("Opus 解码器：%d", status)
	}
	return &opusDecoder{h}, nil
}
func (d *opusDecoder) decode(packet []byte) ([]int16, error) {
	if len(packet) == 0 {
		return nil, errors.New("空音频包")
	}
	out := make([]int16, 5760*2)
	n := opusAPI.decode(d.handle, &packet[0], int32(len(packet)), &out[0], 5760, 0)
	runtime.KeepAlive(packet)
	if n < 0 {
		return nil, fmt.Errorf("Opus 解码：%d", n)
	}
	return out[:int(n)*2], nil
}
func (d *opusDecoder) close() {
	if d.handle != 0 {
		opusAPI.decoderDestroy(d.handle)
		d.handle = 0
	}
}

type waveFormat struct {
	Tag, Channels           uint16
	Rate, BytesPerSecond    uint32
	BlockAlign, Bits, Extra uint16
}
type waveHeader struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type waveBuffer struct {
	address uintptr
	header  *waveHeader
	samples []int16
}

var winmm = syscall.NewLazyDLL("winmm.dll")

// Keep VirtualAlloc's pointer result as a pointer. WinMM may retain this native
// allocation until its prepared header has been unprepared, outside the Go heap.
var waveAlloc = sync.OnceValue(func() func(uintptr, uintptr, uint32, uint32) unsafe.Pointer {
	var alloc func(uintptr, uintptr, uint32, uint32) unsafe.Pointer
	purego.RegisterFunc(&alloc, windows.NewLazySystemDLL("kernel32.dll").NewProc("VirtualAlloc").Addr())
	return alloc
})

func waveCall(name string, args ...uintptr) error {
	result, _, _ := winmm.NewProc(name).Call(args...)
	if result != 0 {
		return fmt.Errorf("音频设备 %s：%d", name, result)
	}
	return nil
}
func allocateWave(samples int) (waveBuffer, error) {
	if samples <= 0 || samples > 48000*2 {
		return waveBuffer{}, errors.New("无效的音频缓冲区大小")
	}
	headerSize := unsafe.Sizeof(waveHeader{})
	pointer := waveAlloc()(0, headerSize+uintptr(samples*2), windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if pointer == nil {
		return waveBuffer{}, errors.New("无法分配原生音频缓冲区")
	}
	header := (*waveHeader)(pointer)
	samplePointer := unsafe.Add(pointer, headerSize)
	header.Data = uintptr(samplePointer)
	header.Length = uint32(samples * 2)
	return waveBuffer{uintptr(pointer), header, unsafe.Slice((*int16)(samplePointer), samples)}, nil
}
func freeWave(buffer waveBuffer) {
	if buffer.address != 0 {
		windows.VirtualFree(buffer.address, 0, windows.MEM_RELEASE)
	}
}
func capturePCM(ctx context.Context, consume func([]int16) error, ready func()) error {
	format := waveFormat{Tag: 1, Channels: 1, Rate: 48000, BytesPerSecond: 96000, BlockAlign: 2, Bits: 16}
	var handle uintptr
	if err := waveCall("waveInOpen", uintptr(unsafe.Pointer(&handle)), 0xffffffff, uintptr(unsafe.Pointer(&format)), 0, 0, 0); err != nil {
		return err
	}
	buffers := make([]waveBuffer, 0, 4)
	defer func() {
		waveCall("waveInStop", handle)
		waveCall("waveInReset", handle)
		for _, b := range buffers {
			waveCall("waveInUnprepareHeader", handle, b.address, unsafe.Sizeof(waveHeader{}))
			freeWave(b)
		}
		waveCall("waveInClose", handle)
	}()
	for i := 0; i < 4; i++ {
		b, err := allocateWave(960)
		if err != nil {
			return err
		}
		buffers = append(buffers, b)
		if err = waveCall("waveInPrepareHeader", handle, b.address, unsafe.Sizeof(waveHeader{})); err != nil {
			return err
		}
		if err = waveCall("waveInAddBuffer", handle, b.address, unsafe.Sizeof(waveHeader{})); err != nil {
			return err
		}
	}
	if err := waveCall("waveInStart", handle); err != nil {
		return err
	}
	ready()
	ticker := time.NewTicker(4 * time.Millisecond)
	defer ticker.Stop()
	next := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			for i := 0; i < len(buffers); i++ {
				b := buffers[next]
				if b.header.Flags&1 == 0 {
					break
				}
				count := min(int(b.header.Recorded/2), len(b.samples))
				if count == 960 {
					if err := consume(b.samples[:count]); err != nil {
						return err
					}
				}
				if ctx.Err() != nil {
					return nil
				}
				b.header.Recorded = 0
				if err := waveCall("waveInAddBuffer", handle, b.address, unsafe.Sizeof(waveHeader{})); err != nil {
					return err
				}
				next = (next + 1) % len(buffers)
			}
		}
	}
}
func playPCM(ctx context.Context, packets <-chan []int16, volume func() float64) error {
	format := waveFormat{Tag: 1, Channels: 2, Rate: 48000, BytesPerSecond: 192000, BlockAlign: 4, Bits: 16}
	var handle uintptr
	if err := waveCall("waveOutOpen", uintptr(unsafe.Pointer(&handle)), 0xffffffff, uintptr(unsafe.Pointer(&format)), 0, 0, 0); err != nil {
		return err
	}
	var buffers []waveBuffer
	defer func() {
		waveCall("waveOutReset", handle)
		for _, b := range buffers {
			waveCall("waveOutUnprepareHeader", handle, b.address, unsafe.Sizeof(waveHeader{}))
			freeWave(b)
		}
		waveCall("waveOutClose", handle)
	}()
	for i := 0; i < 8; i++ {
		b, err := allocateWave(5760 * 2)
		if err != nil {
			return err
		}
		buffers = append(buffers, b)
		if err = waveCall("waveOutPrepareHeader", handle, b.address, unsafe.Sizeof(waveHeader{})); err != nil {
			return err
		}
	}
	next := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case pcm, ok := <-packets:
			if !ok {
				return nil
			}
			b := buffers[next]
			if b.header.Flags&0x10 != 0 && b.header.Flags&1 == 0 {
				continue
			}
			n := min(len(pcm), len(b.samples))
			level := volume()
			for i := 0; i < n; i++ {
				b.samples[i] = int16(float64(pcm[i]) * level)
			}
			b.header.Length = uint32(n * 2)
			if err := waveCall("waveOutWrite", handle, b.address, unsafe.Sizeof(waveHeader{})); err != nil {
				return err
			}
			next = (next + 1) % len(buffers)
		}
	}
}

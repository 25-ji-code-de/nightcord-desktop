//go:build !windows

package desktop

import (
	"runtime"
	"sync"

	"github.com/ebitengine/purego"
)

// Use the system codec for protocol tests and development on Unix. Device
// capture/playback remain platform-specific and are not simulated by the app.
var opusAPI struct {
	once           sync.Once
	err            error
	encoderCreate  func(int32, int32, int32, *int32) uintptr
	encoderDestroy func(uintptr)
	encode         func(uintptr, *int16, int32, *byte, int32) int32
	decoderCreate  func(int32, int32, *int32) uintptr
	decoderDestroy func(uintptr)
	decode         func(uintptr, *byte, int32, *int16, int32, int32) int32
	packetSamples  func(*byte, int32, int32) int32
}

func loadOpus() error {
	opusAPI.once.Do(func() {
		name := "libopus.so.0"
		if runtime.GOOS == "darwin" {
			name = "libopus.0.dylib"
		}
		library, err := purego.Dlopen(name, purego.RTLD_NOW|purego.RTLD_LOCAL)
		if err != nil {
			opusAPI.err = err
			return
		}
		for _, binding := range []struct {
			name   string
			target any
		}{
			{"opus_encoder_create", &opusAPI.encoderCreate}, {"opus_encoder_destroy", &opusAPI.encoderDestroy}, {"opus_encode", &opusAPI.encode},
			{"opus_decoder_create", &opusAPI.decoderCreate}, {"opus_decoder_destroy", &opusAPI.decoderDestroy}, {"opus_decode", &opusAPI.decode}, {"opus_packet_get_nb_samples", &opusAPI.packetSamples},
		} {
			address, err := purego.Dlsym(library, binding.name)
			if err != nil {
				opusAPI.err = err
				return
			}
			purego.RegisterFunc(binding.target, address)
		}
	})
	return opusAPI.err
}

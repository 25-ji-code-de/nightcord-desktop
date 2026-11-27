package desktop

import (
	"errors"
	"fmt"
	"runtime"
)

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

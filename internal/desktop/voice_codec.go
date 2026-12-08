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

// RFC 7587 uses a 48 kHz RTP clock for every Opus mode. Ask libopus for
// duration before queueing; malformed TOCs must not move the playout clock.
func opusPacketSamples(packet []byte) int {
	if len(packet) == 0 || len(packet) > 8192 {
		return 0
	}
	n := int(opusAPI.packetSamples(&packet[0], int32(len(packet)), 48000))
	runtime.KeepAlive(packet)
	if n < 120 || n > 5760 || n%120 != 0 {
		return 0
	}
	return n
}

func (d *opusDecoder) conceal(samples int) ([]int16, error) {
	return d.recover(nil, samples)
}

// The next packet may carry a redundant copy of the missing speech. libopus
// falls back to PLC when that packet has no FEC (including CELT-only audio).
// samples is the missing duration, not the duration of the following packet.
// The caller must subsequently decode that following packet normally.
func (d *opusDecoder) recover(next []byte, samples int) ([]int16, error) {
	if samples < 120 || samples > 5760 || samples%120 != 0 {
		return nil, errors.New("无效的丢包补偿时长")
	}
	if len(next) > 8192 {
		return nil, errors.New("音频包过大")
	}
	var data *byte
	var fec int32
	if len(next) != 0 {
		data, fec = &next[0], 1
	}
	out := make([]int16, samples*2)
	n := opusAPI.decode(d.handle, data, int32(len(next)), &out[0], int32(samples), fec)
	runtime.KeepAlive(next)
	if n < 0 {
		return nil, fmt.Errorf("Opus 丢包补偿：%d", n)
	}
	return out[:int(n)*2], nil
}
func (d *opusDecoder) close() {
	if d.handle != 0 {
		opusAPI.decoderDestroy(d.handle)
		d.handle = 0
	}
}

package desktop

import (
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWaveNativeBufferLifetime(t *testing.T) {
	if unsafe.Sizeof(waveInCaps{}) != 80 || unsafe.Offsetof(waveInCaps{}.name) != 8 || unsafe.Offsetof(waveInCaps{}.formats) != 72 {
		t.Fatal("unexpected WAVEINCAPSW layout")
	}
	if unsafe.Sizeof(waveHeader{}) != 48 {
		t.Fatal("unexpected Windows x64 WAVEHDR layout")
	}
	for _, samples := range []int{960, 1920, 11520} {
		buffer, err := allocateWave(samples)
		if err != nil {
			t.Fatal(err)
		}
		if buffer.header.Length != uint32(samples*2) || buffer.header.Data != buffer.address+48 || len(buffer.samples) != samples {
			freeWave(buffer)
			t.Fatal("native header/data layout is invalid")
		}
		for i := range buffer.samples {
			buffer.samples[i] = int16(i)
		}
		if buffer.samples[samples-1] != int16(samples-1) {
			freeWave(buffer)
			t.Fatal("native PCM write failed")
		}
		var memory windows.MemoryBasicInformation
		if err = windows.VirtualQuery(buffer.address, &memory, unsafe.Sizeof(memory)); err != nil || memory.State != windows.MEM_COMMIT {
			freeWave(buffer)
			t.Fatalf("buffer is not committed native memory: %v %+v", err, memory)
		}
		freeWave(buffer)
		if err = windows.VirtualQuery(buffer.address, &memory, unsafe.Sizeof(memory)); err != nil || memory.State == windows.MEM_COMMIT {
			t.Fatalf("native allocation did not release: %v %+v", err, memory)
		}
	}
	for _, samples := range []int{-1, 0, 96001} {
		if _, err := allocateWave(samples); err == nil {
			t.Fatal("invalid buffer accepted")
		}
	}
}

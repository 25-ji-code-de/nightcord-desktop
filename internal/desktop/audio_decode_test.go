package desktop

import (
	"bytes"
	"encoding/base64"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/audio"
)

// Generated locally with ffmpeg: 0.2 s, 440 Hz sine, 22.05 kHz mono MP3.
const audioTestMP3 = "SUQzBAAAAAAAI1RTU0UAAAAPAAADTGF2ZjYyLjEzLjEwMgAAAAAAAAAAAAAA//NAxAATMGKEP08YAAvW27YIeaZpmmaaHubAhhBxCwHcAjAOwVY4zrZ3jx48ePAQBMHwfB/nOD/hiU9/Kef5Tz/Ke/o4IA+D7wfBwEAwoMA+D8uBAQ4Pv0e9IAkggwwAALzAIDaT9yb/80LEDhfxcnzVnGgA4mMRgYKfbWDKAuKAoYqmxp0GGCwYJWpUBkkIOSDpBXQVn8SYL0F2/HaMKMKTv8YYYYmj1Hr/5kXiSMS6XUv/8vF4xLpdSLxeO/5UJA0JQkDQlTq0prMaFrrskgD/80DEChRwWixV3gAAEYEoFhgXiiGDaHkYfoLBhcjyGWGSsf8K7JlwEWkQ5hgKgGGBqB8EAXmAQAGXeaWyXlVfst/fJf+ptP1//9X6dX+5XX/T9k2hN7Iqo/963BRjDSrRa0mEYAoAFv/zQsQTEcBKJFTn9EBqQw0IGqR4E3siorYWa5iqLXoe7U1Qu+j/i6n/yqmLa9XlfL20OYtLH2Kt3WEqKXfi3a+b/ers0tkwIkM6CoAMX9MAKAAzAQwDg5yM4tO5CA41QiaDCpYICKKld//zQMQoFXFWEAD+ymTT9Htel7q+/XIOI1n7t9OuGovxFcoJvgb0qUspeSXXb2JU7UpJPQN/XbYMpvc9/WOplhRkJZYWANE4wAUAAMA2ANziEDcI54HDipM1vpNP5ivU5ZdzKKNqZlXp//NCxC0RQE4UAO/2QFY3J6vIx2/qtpU6cuq/GhOE2bJzEH9XlIABGljTcV0CpgaiaMqdlYpgEgGH7S2qG5KReadv4CtATFLt+/19P/rPbdlX//V+S1/ruV/VVI/0KjrgZbI3RuAyguIC//NAxEQOCEottD+yJEBUwLBHQCFqYiYbpiwD5GQQDgfOy4hkJhnmEYF8YOgIxgjASAkBVVzYVRtcscVRfzPf2b//Jf73//7f/V/3f/4togDTRGIw2UABtDwwQCjBwgCwBLIhwRMkyiL/80LEZhMwXixVXhAApp1mmCAmYYJZsgFIDzgQgAQgMjB9UL4H5hcGJzNhlRmeAOAYkFKDqFBCgvEfm6ZqQ0XKLlJr455PjKC5B2CghCxDSCkB/iyxc5ExZA5hEBmzI2MqSS/+XzcnEEH/80DEdSSZvnRdnJAA9Mul0yLxNGJdLqX5cCAgD4EDAfBoSnagqd//67F1WCAoDGItcyaOtZXa8qqoAGAipqvUqaBy9pgC2cvaWZQVeWAnKh6+cDAIKS/olPaq8kSNORIz6JEsoklXk//zQsQ9E6D9+AHYMABRAoKnREeBoO87+IuVOrdBqRVMQU1FMy4xMDEgKGJldGEgMylVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVVQ=="

func TestAudioRealDecodeAndPausedSeek(t *testing.T) {
	mp3, err := base64.StdEncoding.DecodeString(audioTestMP3)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		data []byte
	}{{"wav", attachmentWAVFixture()}, {"mp3", mp3}} {
		t.Run(test.name, func(t *testing.T) {
			decoder, format, err := audio.NewDecoder(bytes.NewReader(test.data))
			if err != nil || format != test.name {
				t.Fatal("decode", format, err)
			}
			buffer := make([]float32, 4096)
			samples, energy := 0, float64(0)
			for {
				n, err := decoder.Read(buffer)
				samples += n
				for _, value := range buffer[:n] {
					energy += float64(value * value)
				}
				if err == io.EOF {
					break
				}
				if err != nil || n == 0 {
					t.Fatal("decode stalled", err)
				}
			}
			if samples <= 0 || (test.name == "mp3" && energy < .01) {
				t.Fatal("no decoded PCM", samples, energy)
			}
			if err := decoder.SetPosition(decoder.Len() / 2); err != nil {
				t.Fatal(err)
			}
			if n, err := decoder.Read(buffer); n == 0 || err != nil && err != io.EOF {
				t.Fatal("seek did not decode", n, err)
			}
			file := filepath.Join(t.TempDir(), "sound."+test.name)
			if err := os.WriteFile(file, test.data, 0600); err != nil {
				t.Fatal(err)
			}
			device, err := newStreamAudioDevice(file, test.name)
			if err != nil {
				t.Fatal(err)
			}
			state, err := device.Status()
			if err != nil || state.playing || state.duration <= 0 {
				t.Fatal("opened device state", state, err)
			}
			device.Seek(state.duration / 2)
			state, err = device.Status()
			if err != nil || state.playing || math.Abs(float64(state.position-state.duration/2)) > float64(time.Millisecond) {
				t.Fatal("paused seek", state, err)
			}
			device.Close()
			if err := os.Remove(file); err != nil {
				t.Fatal("file handle leaked", err)
			}
		})
	}
	for _, data := range [][]byte{[]byte("ID3invalid"), mp3[:12], attachmentWAVFixture()[:20]} {
		file := filepath.Join(t.TempDir(), "broken")
		os.WriteFile(file, data, 0600)
		if device, err := newStreamAudioDevice(file, "mp3"); err == nil {
			device.Close()
			t.Fatal("invalid stream accepted")
		}
	}
}

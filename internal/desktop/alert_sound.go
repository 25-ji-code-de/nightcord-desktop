package desktop

import (
	"context"
	"embed"
	"encoding/binary"
	"errors"
	"time"
)

//go:embed assets/sounds/*.pcm
var alertSoundFiles embed.FS

// PCM is derived from the web client's notification assets, at the same
// 48 kHz/stereo format as the native output. No network fetch is required.
func playAlertSound(ctx context.Context, kind string, volume int) error {
	data, err := alertSoundFiles.ReadFile("assets/sounds/" + kind + ".pcm")
	if err != nil || len(data)%4 != 0 {
		return errors.New("提示音资源无效")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	packets := make(chan []int16, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer close(packets)
		tick := time.NewTicker(20 * time.Millisecond)
		defer tick.Stop()
		for offset := 0; offset < len(data); offset += 3840 {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			chunk := data[offset:min(offset+3840, len(data))]
			pcm := make([]int16, len(chunk)/2)
			for i := range pcm {
				pcm[i] = int16(binary.LittleEndian.Uint16(chunk[i*2:]))
			}
			select {
			case <-ctx.Done():
				return
			case packets <- pcm:
			}
		}
		// WinMM queues output. Keep its handle alive until the last frame plays.
		drain := time.NewTimer(150 * time.Millisecond)
		defer drain.Stop()
		select {
		case <-ctx.Done():
		case <-drain.C:
		}
	}()
	err = playPCM(ctx, packets, func() float64 { return float64(max(0, min(100, volume))) / 100 })
	cancel()
	<-done
	return err
}

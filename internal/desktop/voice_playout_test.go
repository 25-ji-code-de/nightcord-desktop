package desktop

import (
	"context"
	"testing"
)

func TestVoiceQueuePrefersLiveFrames(t *testing.T) {
	frames := make(chan int, 2)
	for i := 1; i <= 3; i++ {
		if !queueVoiceFrame(t.Context(), frames, i) {
			t.Fatal("unexpected cancellation")
		}
	}
	if len(frames) != 2 || <-frames != 2 || <-frames != 3 {
		t.Fatal("full queue should shed only the oldest frame")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if queueVoiceFrame(ctx, make(chan int), 1) {
		t.Fatal("blocked output ignored cancellation")
	}
}

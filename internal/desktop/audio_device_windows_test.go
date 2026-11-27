//go:build windows

package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestAttachmentWindowsAudioProbe(t *testing.T) {
	if os.Getenv("NIGHTCORD_AUDIO_PROBE") != "1" {
		t.Skip("opt-in Windows audio device probe")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	path := filepath.Join(t.TempDir(), "静音 夹具.wav")
	if err := os.WriteFile(path, attachmentWAVFixture(), 0600); err != nil {
		t.Fatal(err)
	}
	device, err := openAttachmentAudio(path, "wav")
	if err != nil {
		t.Fatal(err)
	}
	defer device.Close()
	if err := device.Play(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	state, err := device.Status()
	if err != nil || !state.playing || state.position <= 0 || state.duration != time.Second {
		t.Fatal("real device did not advance", state, err)
	}
	if err := device.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := device.Seek(500 * time.Millisecond); err != nil {
		t.Fatal(err)
	}
	state, err = device.Status()
	if err != nil || state.playing || state.position != 500*time.Millisecond {
		t.Fatal("paused seek", state, err)
	}
	if err := device.Play(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(700 * time.Millisecond)
	state, err = device.Status()
	if err != nil || !state.ended {
		t.Fatal("natural end", state, err)
	}
}

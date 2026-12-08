//go:build linux

package desktop

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// A private native server with generated audio only. No host microphone,
// speakers, daemon configuration, or account is touched by these tests.
func linuxVoiceServer(t *testing.T) (*exec.Cmd, func(...string) string) {
	t.Helper()
	for _, tool := range []string{"pulseaudio", "pactl"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("PulseAudio integration tools unavailable")
		}
	}
	dir, err := os.MkdirTemp("", "nc-voice-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	socket := filepath.Join(dir, "socket")
	config := fmt.Sprintf("load-module module-native-protocol-unix socket=%s auth-anonymous=1\nload-module module-null-sink sink_name=nc_output rate=48000 channels=2\nload-module module-remap-source source_name=nc_mic master=nc_output.monitor channels=1 master_channel_map=front-left channel_map=mono source_properties=device.description=Nightcord_Test_Mic\nset-default-sink nc_output\nset-default-source nc_mic\n", socket)
	file := filepath.Join(dir, "daemon.pa")
	if err = os.WriteFile(file, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(dir, "log"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("pulseaudio", "-n", "--daemonize=no", "--use-pid-file=no", "--exit-idle-time=-1", "--disable-shm=yes", "--file="+file)
	cmd.Env = append(os.Environ(), "PULSE_RUNTIME_PATH="+dir, "XDG_RUNTIME_DIR="+dir)
	cmd.Stdout, cmd.Stderr = log, log
	if err = cmd.Start(); err != nil {
		log.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait(); log.Close() })
	t.Setenv("PULSE_SERVER", "unix:"+socket)
	pactl := func(args ...string) string {
		t.Helper()
		c := exec.Command("pactl", append([]string{"--server=unix:" + socket}, args...)...)
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("pactl %v: %v: %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err = os.Stat(socket); err == nil {
			break
		}
		if time.Now().After(deadline) {
			data, _ := os.ReadFile(filepath.Join(dir, "log"))
			t.Fatalf("private audio server failed: %s", data)
		}
		time.Sleep(10 * time.Millisecond)
	}
	pactl("info")
	return cmd, pactl
}

func voiceResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		t.Fatal("audio worker did not release resources")
		return nil
	}
}

func TestLinuxVoiceDevicesAndLifecycle(t *testing.T) {
	_, pactl := linuxVoiceServer(t)
	baseline := pactl("list", "short", "source-outputs")
	inputs, err := listVoiceInputs()
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 1 || inputs[0].ID != "nc_mic" || inputs[0].Label != "Nightcord_Test_Mic" {
		t.Fatalf("sources: %+v", inputs)
	}
	if unsafe.Offsetof(pulseSourceInfo{}.Monitor) != 308 || unsafe.Sizeof(pulseSampleSpec{}) != 12 {
		t.Fatal("libpulse source ABI layout")
	}
	// An explicit absent input must fail rather than silently open the default.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err = capturePCM(ctx, "absent_mic", func([]int16) error { t.Error("wrong device captured"); return nil }, func() { t.Error("missing device ready") }); err == nil {
		t.Fatal("missing input succeeded")
	}
	for _, id := range []string{"", "nc_mic"} {
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		ready := make(chan struct{})
		done := make(chan error, 1)
		go func() {
			done <- capturePCM(ctx, id, func(pcm []int16) error {
				if len(pcm) != 960 {
					return errors.New("wrong capture frame")
				}
				return nil
			}, func() { close(ready) })
		}()
		select {
		case <-ready:
		case err := <-done:
			t.Fatal(err)
		case <-time.After(2 * time.Second):
			t.Fatal("capture never ready")
		}
		cancel()
		if err = voiceResult(t, done); !errors.Is(err, context.Canceled) {
			t.Fatalf("capture cancellation: %v", err)
		}
	}
	// Device list reads do not open recording streams; cancellation releases them.
	if out := pactl("list", "short", "source-outputs"); out != baseline {
		t.Fatalf("capture leaked: %s", out)
	}
	module := pactl("load-module", "module-remap-source", "source_name=second_mic", "master=nc_output.monitor")
	inputs, err = listVoiceInputs()
	if err != nil || len(inputs) != 2 {
		t.Fatalf("refresh: %+v %v", inputs, err)
	}
	pactl("unload-module", module)
	inputs, err = listVoiceInputs()
	if err != nil || len(inputs) != 1 || inputs[0].ID != "nc_mic" {
		t.Fatalf("removed device: %+v %v", inputs, err)
	}
}

func TestLinuxVoicePCMThroughNativeServer(t *testing.T) {
	_, pactl := linuxVoiceServer(t)
	baseline := pactl("list", "short", "source-outputs")
	for _, level := range []float64{0, 0.5, 1, 2} {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			captured := make(chan []int16, 64)
			ready := make(chan struct{})
			recordDone := make(chan error, 1)
			go func() {
				recordDone <- capturePCM(ctx, "nc_mic", func(pcm []int16) error {
					select {
					case captured <- append([]int16(nil), pcm...):
					default:
					}
					return nil
				}, func() { close(ready) })
			}()
			select {
			case <-ready:
			case err := <-recordDone:
				t.Fatal(err)
			case <-time.After(2 * time.Second):
				t.Fatal("record open timed out")
			}
			packets := make(chan []int16, 2)
			playDone := make(chan error, 1)
			go func() { playDone <- playPCM(ctx, packets, func() float64 { return level }) }()
			// Feed a stable stereo signal at the real media cadence. The monitor
			// source is remapped to the left channel; gain must survive the C ABI.
			sendDone := make(chan struct{})
			go func() {
				defer close(sendDone)
				frames := 960
				if level == 1 {
					frames = 120
				} // Real 2.5ms Opus cadence.
				tick := time.NewTicker(time.Duration(frames) * time.Second / 48000)
				defer tick.Stop()
				for {
					pcm := make([]int16, frames*2)
					for i := range pcm {
						pcm[i] = 20000
					}
					select {
					case packets <- pcm:
					case <-ctx.Done():
						return
					}
					select {
					case <-tick.C:
					case <-ctx.Done():
						return
					}
				}
			}()
			expected := int16(min(32767, int(20000*level)))
			found := false
			frames, consecutive := 0, 0
			deadline := time.NewTimer(5 * time.Second)
		loop:
			for {
				select {
				case pcm := <-captured:
					frames++
					matches := 0
					for _, sample := range pcm {
						if int(sample) >= int(expected)-2 && int(sample) <= int(expected)+2 {
							matches++
						}
					}
					if matches > 900 {
						consecutive++
					} else {
						consecutive = 0
					}
					required := 1
					if level == 1 {
						required = 20
					} // Continuous 400ms, beyond startup buffering.
					if consecutive >= required && (level != 0 || frames > 20) {
						found = true
						break loop
					}
				case err := <-playDone:
					t.Fatalf("playback stopped: %v", err)
				case <-deadline.C:
					break loop
				}
			}
			deadline.Stop()
			cancel()
			<-sendDone
			if err := voiceResult(t, recordDone); !errors.Is(err, context.Canceled) {
				t.Errorf("record: %v", err)
			}
			if err := voiceResult(t, playDone); !errors.Is(err, context.Canceled) {
				t.Errorf("play: %v", err)
			}
			if !found {
				t.Fatalf("native PCM gain %v never reached %d (%d frames)", level, expected, frames)
			}
		})
	}
	if out := pactl("list", "short", "sink-inputs"); out != "" {
		t.Fatalf("playback leaked: %s", out)
	}
	if out := pactl("list", "short", "source-outputs"); out != baseline {
		t.Fatalf("recording leaked: %s", out)
	}
}

func TestLinuxVoiceDisconnectAndIdleCancel(t *testing.T) {
	server, pactl := linuxVoiceServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- playPCM(ctx, make(chan []int16), func() float64 { return 1 }) }()
	time.Sleep(100 * time.Millisecond)
	cancel()
	if err := voiceResult(t, done); !errors.Is(err, context.Canceled) {
		t.Fatalf("idle cancellation: %v", err)
	}
	// An idle playback connection must still notice server failure.
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	go func() { done <- playPCM(ctx, make(chan []int16), func() float64 { return 1 }) }()
	deadline := time.Now().Add(2 * time.Second)
	for pactl("list", "short", "sink-inputs") == "" {
		if time.Now().After(deadline) {
			t.Fatal("play stream not opened")
		}
		time.Sleep(10 * time.Millisecond)
	}
	server.Process.Kill()
	if err := voiceResult(t, done); err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("server loss: %v", err)
	}
	if _, err := listVoiceInputs(); err == nil {
		t.Fatal("offline enumeration succeeded")
	}
	// A cancelled open cannot announce readiness or record.
	cancel()
	if err := capturePCM(ctx, "", func([]int16) error { t.Error("captured after cancel"); return nil }, func() { t.Error("ready after cancel") }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLinuxVoicePendingOpenCancellation(t *testing.T) {
	// Accept the connection but never finish the PulseAudio protocol handshake.
	// Unlike the blocking simple API, opening must remain cancellable here.
	dir, err := os.MkdirTemp("", "nc-voice-wait-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "socket")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("PULSE_SERVER", "unix:"+path)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	done := make(chan error, 1)
	go func() {
		done <- capturePCM(ctx, "", func([]int16) error { t.Error("capture during handshake"); return nil }, func() { t.Error("ready during handshake") })
	}()
	select {
	case conn := <-accepted:
		defer conn.Close()
	case err := <-done:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("no native connection")
	}
	cancel()
	if err := voiceResult(t, done); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestLinuxVoiceActiveDeviceRemovalAndConsumerFailure(t *testing.T) {
	_, pactl := linuxVoiceServer(t)
	module := pactl("load-module", "module-remap-source", "source_name=removable_mic", "master=nc_output.monitor")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- capturePCM(ctx, "removable_mic", func([]int16) error { return nil }, func() { close(ready) })
	}()
	select {
	case <-ready:
	case err := <-done:
		t.Fatal(err)
	case <-time.After(2 * time.Second):
		t.Fatal("capture not ready")
	}
	pactl("unload-module", module)
	if err := voiceResult(t, done); err == nil || errors.Is(err, context.Canceled) {
		t.Fatalf("removed input silently moved: %v", err)
	}
	failure := errors.New("encoder stopped")
	go func() { done <- capturePCM(ctx, "nc_mic", func([]int16) error { return failure }, func() {}) }()
	select {
	case err := <-done:
		if !errors.Is(err, failure) {
			t.Fatal(err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("consumer failure did not close input")
	}
	// A closed output channel and malformed stereo frame both clean up.
	packets := make(chan []int16)
	close(packets)
	if err := playPCM(ctx, packets, func() float64 { return 1 }); err != nil {
		t.Fatal(err)
	}
	packets = make(chan []int16, 1)
	packets <- []int16{1}
	if err := playPCM(ctx, packets, func() float64 { return 1 }); err == nil {
		t.Fatal("accepted odd stereo frame")
	}
}

//go:build linux

package desktop

import (
	"bufio"
	"context"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type linuxNoticeFixture struct {
	received chan map[string]dbus.Variant
	closed   chan uint32
}

func (*linuxNoticeFixture) GetServerInformation() (string, string, string, string, *dbus.Error) {
	return "fixture", "Nightcord", "1", "1.2", nil
}
func (f *linuxNoticeFixture) Notify(app string, replaces uint32, icon, title, body string, actions []string, hints map[string]dbus.Variant, expiry int32) (uint32, *dbus.Error) {
	f.received <- hints
	return 42, nil
}
func (f *linuxNoticeFixture) CloseNotification(id uint32) *dbus.Error { f.closed <- id; return nil }

func linuxNoticeBus(t *testing.T) func() *dbus.Conn {
	t.Helper()
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon required for private bus test")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	scanner := bufio.NewScanner(pipe)
	if !scanner.Scan() {
		t.Fatal("missing private bus address")
	}
	address := scanner.Text()
	return func() *dbus.Conn {
		c, err := dbus.Connect(address)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
}
func linuxNoticeServer(t *testing.T, c *dbus.Conn) *linuxNoticeFixture {
	t.Helper()
	f := &linuxNoticeFixture{make(chan map[string]dbus.Variant, 8), make(chan uint32, 8)}
	if err := c.Export(f, linuxNoticePath, linuxNoticeService); err != nil {
		t.Fatal(err)
	}
	if reply, err := c.RequestName(linuxNoticeService, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
		t.Fatal("cannot own notification service", reply, err)
	}
	return f
}
func noticeReceive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("missing notification event")
		var zero T
		return zero
	}
}
func noticeSignal(t *testing.T, c *dbus.Conn, member string, id uint32, value any) {
	t.Helper()
	if err := c.Emit(linuxNoticePath, linuxNoticeService+"."+member, id, value); err != nil {
		t.Fatal(err)
	}
}
func waitNoticeDisconnected(t *testing.T, c *dbus.Conn) {
	t.Helper()
	select {
	case <-c.Context().Done():
	case <-time.After(3 * time.Second):
		t.Fatal("notification connection leaked")
	}
}

func TestLinuxNoticeIdentityImageAndActivation(t *testing.T) {
	connect := linuxNoticeBus(t)
	server, stranger, client := connect(), connect(), connect()
	f := linuxNoticeServer(t, server)
	activated := make(chan string, 8)
	var clicks atomic.Int32
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	stop, err := showLinuxNotice(ctx, client, systemNotice{Title: "Nightcord", Body: "您有新的私信，请打开 Nightcord 查看。"}, func() { clicks.Add(1) }, func(token string, fn func()) { fn(); activated <- token })
	cancel() // Delivery context must not cancel a successfully displayed notice.
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	hints := noticeReceive(t, f.received)
	if hints["desktop-entry"].Value() != linuxDesktopEntry || hints["suppress-sound"].Value() != true || hints["category"].Value() != "im.received" {
		t.Fatal(hints)
	}
	var icon linuxNoticeImage
	if err := dbus.Store([]any{hints["image-data"].Value()}, &icon); err != nil || icon.Width != 64 || icon.Height != 64 || len(icon.Pixels) != 64*64*4 || !icon.Alpha {
		t.Fatal("invalid image hint", err)
	}
	noticeSignal(t, stranger, "ActivationToken", 42, "spoof")
	noticeSignal(t, stranger, "ActionInvoked", 42, "default")
	noticeSignal(t, server, "ActivationToken", 41, "wrong-id")
	noticeSignal(t, server, "ActionInvoked", 42, "unsupported")
	noticeSignal(t, server, "ActivationToken", 42, "wayland-token")
	noticeSignal(t, server, "ActionInvoked", 42, "default")
	noticeSignal(t, server, "ActionInvoked", 42, "default")
	if token := noticeReceive(t, activated); token != "wayland-token" {
		t.Fatal("wrong token", token)
	}
	if id := noticeReceive(t, f.closed); id != 42 {
		t.Fatal(id)
	}
	waitNoticeDisconnected(t, client)
	if clicks.Load() != 1 || len(activated) != 0 {
		t.Fatal("duplicate/spoofed activation", clicks.Load())
	}
}

func TestLinuxNoticeDismissCancelAndRestart(t *testing.T) {
	for _, action := range []string{"dismiss", "cancel", "restart"} {
		t.Run(action, func(t *testing.T) {
			connect := linuxNoticeBus(t)
			server, client := connect(), connect()
			f := linuxNoticeServer(t, server)
			var clicks atomic.Int32
			stop, err := showLinuxNotice(context.Background(), client, systemNotice{}, func() { clicks.Add(1) }, func(_ string, fn func()) { fn() })
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			noticeReceive(t, f.received)
			switch action {
			case "dismiss":
				noticeSignal(t, server, "NotificationClosed", 42, uint32(2))
			case "cancel":
				stop()
				stop()
			case "restart":
				if _, err := server.ReleaseName(linuxNoticeService); err != nil {
					t.Fatal(err)
				}
				replacement := connect()
				newer := linuxNoticeServer(t, replacement)
				noticeSignal(t, replacement, "ActionInvoked", 42, "default")
				defer func() {
					if len(newer.closed) != 0 {
						t.Error("old cleanup closed replacement's notification")
					}
				}()
			}
			waitNoticeDisconnected(t, client)
			noticeSignal(t, server, "ActionInvoked", 42, "default")
			if clicks.Load() != 0 {
				t.Fatal("closed notification activated")
			}
			if action == "cancel" {
				if noticeReceive(t, f.closed) != 42 || len(f.closed) != 0 {
					t.Fatal("close not idempotent")
				}
			} else if len(f.closed) != 0 {
				t.Fatal("closed dismissed or detached notification")
			}
		})
	}
}

func TestLinuxNoticeCancelQueuedActivation(t *testing.T) {
	connect := linuxNoticeBus(t)
	server, client := connect(), connect()
	f := linuxNoticeServer(t, server)
	queued, release := make(chan struct{}), make(chan struct{})
	var clicks atomic.Int32
	stop, err := showLinuxNotice(context.Background(), client, systemNotice{}, func() { clicks.Add(1) }, func(_ string, fn func()) { close(queued); <-release; fn() })
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	noticeReceive(t, f.received)
	noticeSignal(t, server, "ActionInvoked", 42, "default")
	noticeReceive(t, queued)
	stop()
	close(release)
	waitNoticeDisconnected(t, client)
	if clicks.Load() != 0 {
		t.Fatal("queued activation survived cancellation")
	}
}

func TestLinuxNoticeMissingServiceAndCanceledDelivery(t *testing.T) {
	connect := linuxNoticeBus(t)
	for _, canceled := range []bool{false, true} {
		client := connect()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		if canceled {
			cancel()
		}
		stop, err := showLinuxNotice(ctx, client, systemNotice{}, func() { t.Error("unexpected click") }, func(_ string, fn func()) { fn() })
		cancel()
		if err == nil || stop != nil {
			t.Fatal("missing service reported success")
		}
		waitNoticeDisconnected(t, client)
	}
}

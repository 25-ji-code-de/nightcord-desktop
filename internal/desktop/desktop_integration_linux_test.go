//go:build linux

package desktop

import (
	"bufio"
	"errors"
	"os/exec"
	"sync"
	"testing"

	"github.com/godbus/dbus/v5"
)

type trayWatcherFixture struct {
	sync.Mutex
	value any
	fail  bool
}

func (w *trayWatcherFixture) Get(iface, property string) (dbus.Variant, *dbus.Error) {
	w.Lock()
	defer w.Unlock()
	if w.fail || iface != "org.kde.StatusNotifierWatcher" || property != "IsStatusNotifierHostRegistered" {
		return dbus.Variant{}, dbus.MakeFailedError(errors.New("property unavailable"))
	}
	return dbus.MakeVariant(w.value), nil
}

func TestLinuxTrayWatcherRequiresLiveHost(t *testing.T) {
	daemon, err := exec.LookPath("dbus-daemon")
	if err != nil {
		t.Skip("dbus-daemon is required for the isolated bus test")
	}
	cmd := exec.Command(daemon, "--session", "--nofork", "--print-address=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	scanner := bufio.NewScanner(stdout)
	if !scanner.Scan() {
		t.Fatal("no private bus address", scanner.Err())
	}
	host, err := dbus.Connect(scanner.Text())
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	client, err := dbus.Connect(scanner.Text())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	const name = "org.kde.StatusNotifierWatcher"
	watcher := &trayWatcherFixture{value: false}
	if err := host.Export(watcher, "/StatusNotifierWatcher", "org.freedesktop.DBus.Properties"); err != nil {
		t.Fatal(err)
	}
	if trayHostPresent(client) {
		t.Fatal("no watcher reported present")
	}
	if _, err := host.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label      string
		value      any
		fail, want bool
	}{
		{"watcher without panel", false, false, false},
		{"live panel", true, false, true},
		{"panel lost but watcher remains", false, false, false},
		{"panel reconnect", true, false, true},
		{"incorrect property type", "true", false, false},
		{"property failed", true, true, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			watcher.Lock()
			watcher.value, watcher.fail = tc.value, tc.fail
			watcher.Unlock()
			if got := trayHostPresent(client); got != tc.want {
				t.Fatalf("present = %v, want %v", got, tc.want)
			}
		})
	}
	if _, err := host.ReleaseName(name); err != nil {
		t.Fatal(err)
	}
	if trayHostPresent(client) {
		t.Fatal("lost watcher reported present")
	}
}

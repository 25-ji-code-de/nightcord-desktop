//go:build linux

package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/godbus/dbus/v5"
)

// Run in a separate process inside a disposable desktop session; all account
// and notification data are fixtures. Never touches a real autostart entry.
func TestMain(m *testing.M) {
	if os.Getenv("NIGHTCORD_LINUX_PROBE") == "" {
		os.Exit(m.Run())
	}
	if err := linuxDesktopProbe(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func linuxDesktopProbe() error {
	preparePlatformDesktop()
	a := newDesktop()
	width, _ := strconv.Atoi(os.Getenv("NIGHTCORD_PROBE_WIDTH"))
	if width == 0 {
		width = 760
	}
	mygo.App.SetName("Nightcord Linux Probe")
	result := make(chan error, 1)
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "Nightcord Linux Probe", Width: width, Height: 540, MinWidth: 320, MinHeight: 320, Content: ui.View(a.view)})
		a.window = w
		a.setupBackground(w)
		a.setupDesktopIntegration()
		go func() {
			var failure error
			defer func() { mygo.RunOnMain(func() { a.shutdown(); result <- failure; mygo.App.Quit() }) }()
			time.Sleep(500 * time.Millisecond)
			mygo.RunOnMain(func() {
				a.setDesktopLogin(true)
				if !a.background.integration.openAtLogin {
					failure = fmt.Errorf("autostart: %s", a.background.integration.loginStatus)
				}
				a.setDesktopLogin(false)
				if a.background.integration.openAtLogin {
					failure = fmt.Errorf("autostart removal failed")
				}
				a.setWindowShortcut(true)
				if os.Getenv("GDK_BACKEND") == "x11" && !a.background.integration.registered {
					failure = fmt.Errorf("shortcut: %s", a.background.integration.shortcutStatus)
				}
				a.background.closeToTray = true
				if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
					if !a.interceptWindowClose() || w.IsVisible() {
						failure = fmt.Errorf("tray did not hide window")
					}

				} else if a.interceptWindowClose() {
					failure = fmt.Errorf("window stranded without tray host")
				}
			})
			if failure != nil {
				return
			}
			if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
				conn, err := dbus.ConnectSessionBus()
				if err != nil {
					failure = err
					return
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				err = conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").CallWithContext(ctx, "net.de5.nightcord.Probe.RestoreWindow", 0).Err
				cancel()
				conn.Close()
				if err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(w.IsVisible) {
					failure = fmt.Errorf("D-Bus tray menu did not restore window")
					return
				}
			}
			if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
				conn, err := dbus.ConnectSessionBus()
				if err != nil {
					failure = err
					return
				}
				defer conn.Close()
				for _, method := range []string{"Activate", "SecondaryActivate"} {
					mygo.RunOnMain(func() { a.hideToBackground() })
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					err := conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").CallWithContext(ctx, "net.de5.nightcord.Probe.ClickIcon", 0, method).Err
					cancel()
					if err != nil {
						failure = err
						return
					}
					if !linuxProbeWait(w.IsVisible) {
						failure = fmt.Errorf("tray %s did not restore window", method)
						return
					}
				}
			}
			if os.Getenv("NIGHTCORD_PROBE_PORTAL") == "1" {
				if !linuxProbeWait(func() bool { return a.background.integration.shortcutUnbound }) {
					failure = fmt.Errorf("portal denial not reported")
					return
				}
				mygo.RunOnMain(a.retryWindowShortcut)
				if !linuxProbeWait(func() bool { return a.background.integration.shortcutStatus == "当前快捷键：Super+N" }) {
					failure = fmt.Errorf("portal retry did not bind")
					return
				}
				conn, err := dbus.ConnectSessionBus()
				if err != nil {
					failure = err
					return
				}
				defer conn.Close()
				portal := conn.Object("org.freedesktop.portal.Desktop", "/org/freedesktop/portal/desktop")
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := portal.CallWithContext(ctx, "net.de5.nightcord.Probe.Rebind", 0).Err; err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(func() bool { return a.background.integration.shortcutStatus == "当前快捷键：Super+M" }) {
					failure = fmt.Errorf("portal changed keys not displayed")
					return
				}
				mygo.RunOnMain(func() { a.hideToBackground() })
				if err := portal.CallWithContext(ctx, "net.de5.nightcord.Probe.Activate", 0).Err; err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(w.IsVisible) {
					failure = fmt.Errorf("portal activation did not restore window")
					return
				}
				fmt.Println("PASS: Wayland portal denial, retry, rebind and activation (fixture service)")
			}
			if os.Getenv("NIGHTCORD_PROBE_KEYRING") == "1" {
				secret := []byte("fixture-not-a-real-refresh-token")
				sealed, err := protectCredentials(secret)
				if err != nil {
					failure = err
					return
				}
				plain, err := unprotectCredentials(sealed)
				if err != nil || !bytes.Equal(plain, secret) {
					failure = fmt.Errorf("Secret Service roundtrip: %v", err)
					return
				}
				fmt.Println("PASS: real Secret Service credential encryption")
			}
			if os.Getenv("GDK_BACKEND") == "x11" && os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
				mygo.RunOnMain(func() { a.hideToBackground() })
				if err := exec.Command("xdotool", "key", "ctrl+shift+space").Run(); err != nil {
					failure = err
					return
				}
				time.Sleep(200 * time.Millisecond)
				if !w.IsVisible() {
					failure = fmt.Errorf("X11 global shortcut did not restore window")
					return
				}
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			mygo.RunOnMain(func() {
				if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
					a.hideToBackground()
				}
			})
			clicked := make(chan struct{}, 1)
			closeNotice, err := showSystemNotice(ctx, systemNotice{ID: "linux-probe", Title: "Nightcord probe", Body: "Fixture notification"}, func() { a.focusWindow(); clicked <- struct{}{} })
			if err != nil {
				failure = err
				return
			}
			defer closeNotice()
			select {
			case <-clicked:
			case <-ctx.Done():
				failure = fmt.Errorf("notification action missing")
				return
			}
			if !linuxProbeWait(w.IsVisible) {
				failure = fmt.Errorf("notification did not restore window")
				return
			}
			screenshot, err := w.CapturePage()
			if err != nil {
				failure = err
				return
			}
			config, err := png.DecodeConfig(bytes.NewReader(screenshot))
			scale, _ := strconv.Atoi(os.Getenv("GDK_SCALE"))
			scale = max(1, scale)
			if err != nil || config.Width != width*scale || config.Height != 540*scale {
				failure = fmt.Errorf("capture at scale %d: %dx%d, want %dx%d (%v)", scale, config.Width, config.Height, width*scale, 540*scale, err)
				return
			}
			if path := os.Getenv("NIGHTCORD_CAPTURE_DIR"); path != "" {
				err = os.WriteFile(filepath.Join(path, fmt.Sprintf("linux-%s-%s-%d.png", os.Getenv("GDK_BACKEND"), os.Getenv("GDK_SCALE"), width)), screenshot, 0600)
				if err != nil {
					failure = err
					return
				}
			}
			if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
				conn, err := dbus.ConnectSessionBus()
				if err != nil {
					failure = err
					return
				}
				defer conn.Close()
				call := func(method string, args ...any) error {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					return conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").CallWithContext(ctx, "net.de5.nightcord.Probe."+method, 0, args...).Err
				}
				mygo.RunOnMain(func() { a.hideToBackground() })
				if err := call("SetHost", false); err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(func() bool { return w.IsVisible() && !a.background.integration.trayAvailable() }) {
					failure = fmt.Errorf("panel loss with live watcher stranded window")
					return
				}
				if err := call("SetHost", true); err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(a.background.integration.trayAvailable) {
					failure = fmt.Errorf("panel recovery not detected")
					return
				}
				mygo.RunOnMain(func() {
					if !a.hideToBackground() {
						failure = fmt.Errorf("reconnected tray did not hide")
					}
				})
				if failure != nil {
					return
				}
				if err := call("RestartHost"); err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(func() bool { return w.IsVisible() && !a.background.integration.trayAvailable() }) {
					failure = fmt.Errorf("watcher restart did not restore window")
					return
				}
				if !linuxProbeWait(a.background.integration.trayAvailable) {
					failure = fmt.Errorf("watcher restart did not re-register icon")
					return
				}
				mygo.RunOnMain(func() { a.hideToBackground() })
				if err := call("RestoreWindow"); err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(w.IsVisible) {
					failure = fmt.Errorf("new watcher menu did not restore window")
					return
				}
				mygo.RunOnMain(func() { a.hideToBackground() })
				if err := call("LoseHost"); err != nil {
					failure = err
					return
				}
				if !linuxProbeWait(w.IsVisible) {
					failure = fmt.Errorf("lost watcher stranded window")
					return
				}
			}
			mygo.RunOnMain(func() {
				fmt.Println("PASS: native window, autostart, tray recovery, notification action; shortcut status:", a.background.integration.shortcutStatus)
			})
		}()
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return <-result
}

// Read native and application state on the UI thread, including on Wayland.
func linuxProbeWait(check func() bool) bool {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		ok := false
		mygo.RunOnMain(func() { ok = check() })
		if ok {
			return true
		}
		time.Sleep(25 * time.Millisecond)
	}
	return false
}

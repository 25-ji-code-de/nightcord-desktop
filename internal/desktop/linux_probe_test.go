//go:build linux

package desktop

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
	a := newDesktop()
	mygo.App.SetName("Nightcord Linux Probe")
	result := make(chan error, 1)
	mygo.App.WhenReady(func() {
		w := mygo.NewWindow(mygo.WindowOptions{Title: "Nightcord Linux Probe", Width: 760, Height: 540, Content: ui.View(a.view)})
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
					items := a.backgroundMenu().Items()
					items[0].Click(items[0], w)
					if !w.IsVisible() {
						failure = fmt.Errorf("menu did not restore window")
					}
				} else if a.interceptWindowClose() {
					failure = fmt.Errorf("window stranded without tray host")
				}
			})
			if failure != nil {
				return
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
			clicked := make(chan struct{}, 1)
			closeNotice, err := showSystemNotice(ctx, systemNotice{ID: "linux-probe", Title: "Nightcord probe", Body: "Fixture notification"}, func() { clicked <- struct{}{} })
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
			if path := os.Getenv("NIGHTCORD_CAPTURE_DIR"); path != "" {
				png, err := w.CapturePage()
				if err == nil {
					err = os.WriteFile(filepath.Join(path, "linux-"+os.Getenv("GDK_BACKEND")+"-"+os.Getenv("GDK_SCALE")+".png"), png, 0600)
				}
				if err != nil {
					failure = err
					return
				}
			}
			if os.Getenv("NIGHTCORD_PROBE_PANEL") == "1" {
				mygo.RunOnMain(func() { a.hideToBackground() })
				conn, err := dbus.ConnectSessionBus()
				if err != nil {
					failure = err
					return
				}
				err = conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").CallWithContext(ctx, "net.de5.nightcord.Probe.LoseHost", 0).Err
				conn.Close()
				if err != nil {
					failure = err
					return
				}
				time.Sleep(2300 * time.Millisecond)
				if !w.IsVisible() {
					failure = fmt.Errorf("lost tray host stranded window")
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

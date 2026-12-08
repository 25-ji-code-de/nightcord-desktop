//go:build linux

package desktop

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func appImageMenuFixture(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data 中文"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, "config"))
	image := filepath.Join(base, "Nightcord 空 格 % $ ` ' \" \\.AppImage")
	// Gio executes this small recorder, never a real account or application.
	if err := os.WriteFile(image, []byte("#!/bin/sh\nprintf '%s\\n' \"$0\" \"$@\" > \"$NIGHTCORD_LAUNCH_RESULT\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("APPIMAGE", image)
	entry, _ := appImageMenuPaths()
	return image, entry
}

func TestLinuxLauncherInstallLaunchMoveRemove(t *testing.T) {
	image, entry := appImageMenuFixture(t)
	if err := manageDesktopMenu("install"); err != nil {
		t.Fatal(err)
	}
	if validator, err := exec.LookPath("desktop-file-validate"); err == nil {
		if out, err := exec.Command(validator, entry).CombinedOutput(); err != nil {
			t.Fatalf("desktop entry: %v %s", err, out)
		}
	}
	t.Run("Gio launches exact executable and URI", func(t *testing.T) {
		assertGioLauncher(t, entry, image, "net.de5.nightcord.desktop:/oauth/callback?fixture=%25&state=not-a-token")
	})
	// Moving an AppImage updates the owned entry, without accumulating launchers.
	moved := image + ".moved"
	if err := os.Rename(image, moved); err != nil {
		t.Fatal(err)
	}
	if err := manageDesktopMenu("install"); err == nil {
		t.Fatal("missing AppImage accepted")
	}
	t.Setenv("APPIMAGE", moved)
	if err := manageDesktopMenu("install"); err != nil {
		t.Fatal(err)
	}
	_, icon := appImageMenuPaths()
	got, _ := os.ReadFile(entry)
	if !bytes.Equal(got, appImageMenuEntry(moved, icon)) {
		t.Fatal("entry did not follow moved executable")
	}
	for i := 0; i < 2; i++ {
		if err := manageDesktopMenu("remove"); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{entry, icon} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("leftover %s: %v", path, err)
		}
	}
}

func TestLinuxLauncherPreservesForeignEntriesAndFailures(t *testing.T) {
	image, entry := appImageMenuFixture(t)
	if err := os.MkdirAll(filepath.Dir(entry), 0700); err != nil {
		t.Fatal(err)
	}
	foreign := []byte("[Desktop Entry]\nName=Customized Nightcord\nExec=/opt/nightcord\n")
	if err := os.WriteFile(entry, foreign, 0600); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"install", "remove"} {
		if err := manageDesktopMenu(action); err == nil {
			t.Fatal("modified foreign launcher", action)
		}
	}
	got, _ := os.ReadFile(entry)
	if !bytes.Equal(got, foreign) {
		t.Fatal("foreign launcher changed")
	}
	os.Remove(entry)
	if err := os.Symlink(image, entry); err != nil {
		t.Fatal(err)
	}
	if err := manageDesktopMenu("install"); err == nil {
		t.Fatal("replaced a symlink")
	}
	os.Remove(entry)
	for _, path := range []string{"relative.AppImage", image + "\n", image + "=", filepath.Dir(image)} {
		t.Setenv("APPIMAGE", path)
		if err := manageDesktopMenu("install"); err == nil {
			t.Fatalf("invalid path accepted: %q", path)
		}
	}
	t.Setenv("APPIMAGE", image)
	os.Chmod(image, 0600)
	if err := manageDesktopMenu("install"); err == nil {
		t.Fatal("non-executable AppImage accepted")
	}
	os.Chmod(image, 0700)
	if err := manageDesktopMenu("install"); err != nil {
		t.Fatal(err)
	}
	_, icon := appImageMenuPaths()
	os.WriteFile(icon, []byte("custom icon"), 0600)
	if err := manageDesktopMenu("remove"); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(icon); string(data) != "custom icon" {
		t.Fatal("removed replaced icon")
	}
}

func TestLinuxLauncherIdentityAcrossEntrypoints(t *testing.T) {
	_, entry := appImageMenuFixture(t)
	t.Setenv("XDG_DATA_DIRS", t.TempDir())
	for _, initial := range []string{"", "/etc/xdg/autostart/net.de5.nightcord.desktop.desktop", "/tmp/net.de5.nightcord.desktop.url-handler.desktop", "/tmp/Other.desktop"} {
		t.Setenv("GIO_LAUNCHED_DESKTOP_FILE", initial)
		preparePlatformDesktop()
		if got := os.Getenv("GIO_LAUNCHED_DESKTOP_FILE"); got != entry {
			t.Fatalf("portal identity for %q: %q", initial, got)
		}
	}
	system := filepath.Join(t.TempDir(), "applications", linuxDesktopFile)
	os.MkdirAll(filepath.Dir(system), 0700)
	os.WriteFile(system, []byte("[Desktop Entry]\nName=Nightcord\n"), 0600)
	t.Setenv("XDG_DATA_DIRS", filepath.Dir(filepath.Dir(system)))
	preparePlatformDesktop()
	if os.Getenv("GIO_LAUNCHED_DESKTOP_FILE") != system {
		t.Fatal("system package identity missing")
	}
	if err := manageDesktopMenu("install"); err != nil {
		t.Fatal(err)
	}
	preparePlatformDesktop()
	if os.Getenv("GIO_LAUNCHED_DESKTOP_FILE") != entry {
		t.Fatal("user launcher should take precedence")
	}
}

func TestLinuxLauncherNativeControls(t *testing.T) {
	appImageMenuFixture(t)
	for _, width := range []int{320, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			defer a.shutdown()
			a.setupAppImageMenu()
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(a.theme)
				ui.Column(c).Fill().Padding(20).Children(func() { a.platformDesktopSettings(c) })
			}, width, 400)
			tt.Frame()
			click(t, tt, "添加到应用菜单")
			if !a.background.integration.launcherInstalled || !strings.HasPrefix(a.background.integration.launcherStatus, "已添加") {
				t.Fatal("install feedback missing")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("appimage-menu-%d", width))
			click(t, tt, "移除应用菜单入口")
			if a.background.integration.launcherInstalled {
				t.Fatal("remove did not refresh controls")
			}
		})
	}
}

func TestLinuxLauncherLoginEntry(t *testing.T) {
	image, _ := appImageMenuFixture(t)
	if err := setAppImageLogin(true); err != nil || !appImageOpenAtLogin() {
		t.Fatal("enable autostart", err)
	}
	path := appImageLoginPath()
	t.Run("Gio starts exact AppImage with login flag", func(t *testing.T) {
		assertGioLauncher(t, path, image, "--mygo-opened-at-login")
	})
	data, _ := os.ReadFile(path)
	for _, disabled := range []string{"Hidden=true", "X-GNOME-Autostart-enabled=false"} {
		os.WriteFile(path, append(bytes.Clone(data), []byte(disabled+"\n")...), 0600)
		if appImageOpenAtLogin() {
			t.Fatal("ignored system disabled state", disabled)
		}
	}
	os.WriteFile(path, data, 0600)
	t.Setenv("APPIMAGE", "missing")
	if err := setAppImageLogin(true); err == nil {
		t.Fatal("invalid path enabled")
	}
	if got, _ := os.ReadFile(path); !bytes.Equal(got, data) {
		t.Fatal("failed enable changed existing entry")
	}
	if err := setAppImageLogin(false); err != nil || appImageOpenAtLogin() {
		t.Fatal("disable autostart", err)
	}
}

func assertGioLauncher(t *testing.T, entry, image, argument string) {
	t.Helper()
	if out, err := exec.Command("/usr/bin/python3", "-c", "from gi.repository import Gio").CombinedOutput(); err != nil {
		t.Skipf("Gio Python bindings required: %s", out)
	}
	result := filepath.Join(t.TempDir(), "launch.txt")
	t.Setenv("NIGHTCORD_LAUNCH_RESULT", result)
	out, err := exec.Command("/usr/bin/python3", "-c", "import sys; from gi.repository import Gio; a=Gio.DesktopAppInfo.new_from_filename(sys.argv[1]); assert a; assert a.launch_uris([sys.argv[2]],None)", entry, "net.de5.nightcord.desktop:/oauth/callback?fixture=%25&state=not-a-token").CombinedOutput()
	if err != nil {
		t.Fatalf("Gio launch: %v %s", err, out)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		got, _ := os.ReadFile(result)
		if string(got) == image+"\n"+argument+"\n" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("launch arguments: %q", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

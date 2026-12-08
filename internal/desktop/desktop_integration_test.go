package desktop

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
)

func TestDesktopIntegrationFailureRecoveryAndPersistence(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	w := &backgroundWindow{}
	a.window = w
	d := &a.background.integration
	fail, login, releases := true, false, 0
	var callback func()
	var keys func(string)
	d.register = func(_ string, options mygo.GlobalShortcutOptions, fn func()) error {
		if fail {
			return errors.New("occupied")
		}
		callback, keys = fn, options.OnKeys
		return nil
	}
	d.unregister = func(string) { releases++ }
	d.setLogin = func(v bool) error {
		if fail {
			return errors.New("read only")
		}
		login = v
		return nil
	}
	d.getLogin = func() bool { return login }
	a.setWindowShortcut(true)
	a.setDesktopLogin(true)
	if d.shortcutEnabled || d.openAtLogin || d.shortcutStatus == "" || d.loginStatus == "" {
		t.Fatal("failed operations reported success")
	}
	fail = false
	a.setWindowShortcut(true)
	a.setDesktopLogin(true)
	callback()
	if !d.shortcutEnabled || !d.registered || !d.openAtLogin || w.shown.Load() != 1 {
		t.Fatal("recovery failed")
	}
	keys("") // Portal denial must not claim a working key binding.
	if d.shortcutStatus == "" {
		t.Fatal("missing portal denial")
	}
	keys("Super+N")
	if d.shortcutStatus != "当前快捷键：Super+N" {
		t.Fatal(d.shortcutStatus)
	}
	b := newDesktop()
	defer b.shutdown()
	if err := b.loadState(a.storagePath); err != nil || !b.background.integration.shortcutEnabled {
		t.Fatal("shortcut not persisted", err)
	}
	a.setWindowShortcut(false)
	a.setDesktopLogin(false)
	a.closeDesktopIntegration()
	if releases != 1 || d.shortcutEnabled || d.openAtLogin {
		t.Fatal("cleanup failed")
	}
}

func TestBackgroundMissingPanelKeepsRecoveryMenu(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	w := &backgroundWindow{}
	a.window, a.background.tray = w, &fakeTray{}
	a.background.closeToTray = true
	present := false
	a.background.integration.trayAvailable = func() bool { return present }
	if a.interceptWindowClose() || w.hidden != 0 {
		t.Fatal("hidden without a panel")
	}
	present = true
	if !a.interceptWindowClose() {
		t.Fatal("did not hide with panel")
	}
	items := a.backgroundMenu().Items()
	if len(items) != 3 || items[0].Label != "显示主窗口" {
		t.Fatal("no recovery menu")
	}
	items[0].Click(items[0], nil)
	if w.shown.Load() != 1 {
		t.Fatal("menu did not restore")
	}
}

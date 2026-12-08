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

func TestDesktopIntegrationShortcutLateCallbacksAndRetry(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	w := &backgroundWindow{}
	a.window = w
	d := &a.background.integration
	var keys []func(string)
	var press []func()
	releases := 0
	d.register = func(_ string, opts mygo.GlobalShortcutOptions, fn func()) error {
		keys, press = append(keys, opts.OnKeys), append(press, fn)
		return nil
	}
	d.unregister = func(string) { releases++ }
	a.setWindowShortcut(true)
	keys[0]("")
	press[0]()
	if !d.shortcutUnbound || w.shown.Load() != 0 {
		t.Fatal("denied shortcut activated")
	}
	a.retryWindowShortcut()
	keys[1]("Super+N")
	keys[0]("")
	press[0]()
	if d.shortcutStatus != "当前快捷键：Super+N" || d.shortcutUnbound || releases != 1 || w.shown.Load() != 0 {
		t.Fatal("old registration changed new binding")
	}
	press[1]()
	if w.shown.Load() != 1 {
		t.Fatal("new binding did not activate")
	}
	a.setWindowShortcut(false)
	keys[1]("Super+X")
	press[1]()
	if d.shortcutStatus != "" || w.shown.Load() != 1 || releases != 2 {
		t.Fatal("disabled binding still active")
	}
	a.setWindowShortcut(true)
	a.closeDesktopIntegration()
	status := d.shortcutStatus
	keys[2]("Super+Q")
	press[2]()
	if d.shortcutStatus != status || w.shown.Load() != 1 || releases != 3 {
		t.Fatal("closed integration accepted a callback")
	}
}

func TestDesktopIntegrationShortcutSynchronousAnswerAndFailure(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	d := &a.background.integration
	var late func(string)
	d.register = func(_ string, opts mygo.GlobalShortcutOptions, _ func()) error {
		late = opts.OnKeys
		late("Super+N")
		return nil
	}
	d.unregister = func(string) {}
	a.setWindowShortcut(true)
	if d.shortcutStatus != "当前快捷键：Super+N" {
		t.Fatal("synchronous answer overwritten")
	}
	d.register = func(_ string, opts mygo.GlobalShortcutOptions, _ func()) error {
		late = opts.OnKeys
		return errors.New("portal offline")
	}
	a.retryWindowShortcut()
	status := d.shortcutStatus
	late("Super+X")
	if d.registered || !d.shortcutEnabled || d.shortcutStatus != status {
		t.Fatal("failed retry lost preference or accepted callback")
	}
}

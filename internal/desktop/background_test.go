package desktop

import (
	"bytes"
	"errors"
	"github.com/egoist/mygo/ui"
	"image/png"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

type fakeTray struct {
	icon   []byte
	tip    string
	closed bool
	err    error
}

func (t *fakeTray) SetIcon(p []byte, _ bool) error { t.icon = p; return t.err }
func (t *fakeTray) SetToolTip(s string)            { t.tip = s }
func (t *fakeTray) Destroy()                       { t.closed = true }

type backgroundWindow struct {
	testWindow
	hidden int
	shown  atomic.Int32
}

func (w *backgroundWindow) Hide()    { w.hidden++ }
func (w *backgroundWindow) Show()    { w.shown.Add(1) }
func (w *backgroundWindow) Focus()   {}
func (w *backgroundWindow) Restore() {}
func TestBackgroundCloseRestoreAndExit(t *testing.T) {
	a := newDesktop()
	w := &backgroundWindow{}
	tray := &fakeTray{}
	a.window = w
	a.background.tray = tray
	a.draft = "preserved"
	if a.interceptWindowClose() {
		t.Fatal("default should exit")
	}
	a.background.closeToTray = true
	if !a.interceptWindowClose() || w.hidden != 1 || !a.windowAway {
		t.Fatal("did not hide")
	}
	a.updates <- func() { a.connectionError = "processed while hidden" }
	a.backgroundTick()
	if a.connectionError == "" || a.draft != "preserved" {
		t.Fatal("pump or draft failed")
	}
	a.trayToggle()
	if w.shown.Load() != 1 {
		t.Fatal("not restored")
	}
	a.background.quitting = true
	if a.interceptWindowClose() {
		t.Fatal("exit intercepted")
	}
	a.shutdown()
	if !tray.closed {
		t.Fatal("tray leaked")
	}
	select {
	case <-a.stop:
	default:
		t.Fatal("stop not closed")
	}
	a.shutdown()
}
func TestBackgroundUnavailableAndPreferencePersistence(t *testing.T) {
	a := newDesktop()
	a.window = &backgroundWindow{}
	a.background.closeToTray = true
	if a.interceptWindowClose() {
		t.Fatal("hidden without tray")
	}
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	a.persist()
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil || !b.background.closeToTray {
		t.Fatal(err)
	}
	tray := &fakeTray{err: errors.New("gone")}
	a.background.tray = tray
	a.updateTray()
	if a.background.tray != nil || !tray.closed {
		t.Fatal("failed tray retained")
	}
}
func TestBackgroundBadgePauseAndNoRendering(t *testing.T) {
	a := newDesktop()
	a.window = &backgroundWindow{}
	tray := &fakeTray{}
	a.background.tray = tray
	a.background.hidden = true
	a.windowAway = true
	a.reading.unread = 3
	a.managedChat.reading.unread = 2
	a.dm.conversations = []dmConversation{{Unread: 4}, {Unread: 20, Hidden: true}}
	a.alertsFor(a.currentAlertScope()).PausedUntil = time.Now().Add(time.Hour).UnixMilli()
	a.backgroundTick()
	if a.trayUnread() != 9 || a.trayStatus() != "免打扰" {
		t.Fatal(tray.tip)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(tray.icon))
	if err != nil || cfg.Width != 64 || cfg.Height != 64 {
		t.Fatal(cfg, err)
	}
	a.reading.unread = 0
	a.managedChat.reading.unread = 0
	a.dm.conversations = nil
	a.backgroundTick()
	if a.trayUnread() != 0 {
		t.Fatal("stale badge")
	}
}
func TestBackgroundNotificationClickNoFrame(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	w := &backgroundWindow{}
	a.window = w
	enableSystemNoticesForTest(t, a, requests)
	a.background.hidden = true
	a.windowAway = true
	a.panel = "chat"
	cv := incomingSystemDM(a)
	a.dmChanged(cv, 7, false)
	a.pollSystemNoticesAt(time.Now().Add(3 * time.Second))
	n := receiveSystemNotice(t, requests)
	n.clicked()
	a.drainUpdates()
	if w.shown.Load() == 0 || a.panel != "dm" || a.dm.selected != cv.ID {
		t.Fatal("click failed", a.panel, a.dm.selected)
	}
	a.resetSystemNoticeDelivery()
}
func TestBackgroundSettingsCapture(t *testing.T) {
	a := newDesktop()
	a.settingsOpen = true
	a.settingsPage = "pwa"
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.Column(c).Fill().Padding(20).Children(func() { a.backgroundSettings(c) })
	}, 760, 400)
	tt.Frame()
	click(t, tt, "最小化到后台")
	if !a.background.closeToTray {
		t.Fatal("preference not set")
	}
	capturePrivateRound(t, tt, "desktop-background-760")
}

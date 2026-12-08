//go:build linux

package desktop

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
)

type linuxTrayWatcherFixture struct {
	trayWatcherFixture
	registrations chan string
}

func (w *linuxTrayWatcherFixture) RegisterStatusNotifierItem(path string) *dbus.Error {
	w.Lock()
	fail := w.fail
	w.Unlock()
	if fail {
		return dbus.NewError("org.test.Denied", nil)
	}
	w.registrations <- path
	return nil
}
func TestLinuxTrayDBusLifecycle(t *testing.T) {
	connect := linuxNoticeBus(t)
	server, client, peer := connect(), connect(), connect()
	fixture := &linuxTrayWatcherFixture{trayWatcherFixture: trayWatcherFixture{value: true}, registrations: make(chan string, 8)}
	install := func(c *dbus.Conn) {
		t.Helper()
		if err := c.Export(fixture, "/StatusNotifierWatcher", linuxTrayWatcher); err != nil {
			t.Fatal(err)
		}
		if err := c.Export(&fixture.trayWatcherFixture, "/StatusNotifierWatcher", "org.freedesktop.DBus.Properties"); err != nil {
			t.Fatal(err)
		}
		if reply, err := c.RequestName(linuxTrayWatcher, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatal(reply, err)
		}
	}
	install(server)
	queued := make(chan func(), 16)
	var mu sync.Mutex
	events := []string{}
	record := func(name string) func() {
		return func() { mu.Lock(); defer mu.Unlock(); events = append(events, name) }
	}
	tray, err := newLinuxTray(client, []linuxTrayAction{{"显示主窗口", record("show")}, {"暂停", record("pause")}, {"退出", record("quit")}}, func(fn func()) { queued <- fn }, record("toggle"), record("popup"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	if !tray.refreshHost() || noticeReceive(t, fixture.registrations) != string(linuxTrayPath) {
		t.Fatal("registration failed")
	}
	if !tray.refreshHost() || len(fixture.registrations) != 0 {
		t.Fatal("duplicate registration")
	}
	object := peer.Object(client.Names()[0], linuxTrayPath)
	props := map[string]dbus.Variant{}
	if err := object.Call("org.freedesktop.DBus.Properties.GetAll", 0, linuxTrayInterface).Store(&props); err != nil {
		t.Fatal(err)
	}
	if props["ItemIsMenu"].Value() != false || props["IconName"].Value() != "" || props["Menu"].Value() != linuxTrayMenuPath {
		t.Fatal(props)
	}
	for _, method := range []string{"Activate", "SecondaryActivate", "ContextMenu"} {
		if err := object.Call(linuxTrayInterface+"."+method, 0, int32(10), int32(20)).Err; err != nil {
			t.Fatal(err)
		}
		noticeReceive(t, queued)()
	}
	menu := peer.Object(client.Names()[0], linuxTrayMenuPath)
	var revision uint32
	var layout linuxTrayLayout
	if err := menu.Call(linuxTrayMenuInterface+".GetLayout", 0, int32(0), int32(-1), []string{}).Store(&revision, &layout); err != nil {
		t.Fatal(err)
	}
	if revision != 1 || layout.ID != 0 || len(layout.Children) != 3 {
		t.Fatal(layout)
	}
	if err := menu.Call(linuxTrayMenuInterface+".GetLayout", 0, int32(0), int32(0), []string{"label"}).Store(&revision, &layout); err != nil || len(layout.Children) != 0 {
		t.Fatal(layout, err)
	}
	var properties []linuxTrayMenuProperties
	if err := menu.Call(linuxTrayMenuInterface+".GetGroupProperties", 0, []int32{1, 2, 99}, []string{"label"}).Store(&properties); err != nil || len(properties) != 2 || len(properties[0].Properties) != 1 {
		t.Fatal(properties, err)
	}
	if err := menu.Call(linuxTrayMenuInterface+".Event", 0, int32(1), "clicked", dbus.MakeVariant(int32(0)), uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	noticeReceive(t, queued)()
	var failed []int32
	if err := menu.Call(linuxTrayMenuInterface+".EventGroup", 0, []linuxTrayMenuEvent{{2, "clicked", dbus.MakeVariant(int32(0)), 0}, {99, "clicked", dbus.MakeVariant(int32(0)), 0}}).Store(&failed); err != nil || !reflect.DeepEqual(failed, []int32{99}) {
		t.Fatal(failed, err)
	}
	noticeReceive(t, queued)()
	if err := menu.Call(linuxTrayMenuInterface+".Event", 0, int32(3), "hovered", dbus.MakeVariant(int32(0)), uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	if len(queued) != 0 {
		t.Fatal("hover invoked action")
	}
	if !reflect.DeepEqual(events, []string{"toggle", "show", "popup", "show", "pause"}) {
		t.Fatal(events)
	}
	fixture.Lock()
	fixture.value = false
	fixture.Unlock()
	if tray.refreshHost() {
		t.Fatal("hidden without panel")
	}
	fixture.Lock()
	fixture.value = true
	fixture.Unlock()
	if !tray.refreshHost() {
		t.Fatal("panel did not recover")
	}
	server.ReleaseName(linuxTrayWatcher)
	if tray.refreshHost() {
		t.Fatal("lost watcher remained available")
	}
	replacement := connect()
	install(replacement)
	fixture.Lock()
	fixture.fail = true
	fixture.Unlock()
	if tray.refreshHost() {
		t.Fatal("failed registration reported available")
	}
	fixture.Lock()
	fixture.fail = false
	fixture.Unlock()
	if !tray.refreshHost() || noticeReceive(t, fixture.registrations) != string(linuxTrayPath) {
		t.Fatal("watcher restart did not re-register")
	}
	// A menu event already queued when the app exits cannot run afterwards.
	if err := menu.Call(linuxTrayMenuInterface+".Event", 0, int32(3), "clicked", dbus.MakeVariant(int32(0)), uint32(0)).Err; err != nil {
		t.Fatal(err)
	}
	pending := noticeReceive(t, queued)
	tray.Destroy()
	pending()
	if len(events) != 5 || tray.refreshHost() {
		t.Fatal("closed tray still active", events)
	}
}

func TestLinuxTrayPixmapAndSignals(t *testing.T) {
	connect := linuxNoticeBus(t)
	client, peer := connect(), connect()
	tray, err := newLinuxTray(client, []linuxTrayAction{{"show", func() {}}}, func(fn func()) { fn() }, func() {}, func() {}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	signals := make(chan *dbus.Signal, 16)
	peer.Signal(signals)
	if err := peer.AddMatchSignal(dbus.WithMatchObjectPath(linuxTrayPath), dbus.WithMatchInterface(linuxTrayInterface)); err != nil {
		t.Fatal(err)
	}
	source := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			source.SetNRGBA(x, y, color.NRGBA{R: 200, G: 80, B: 40, A: 128})
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	if err := tray.SetIcon(encoded.Bytes(), false); err != nil {
		t.Fatal(err)
	}
	if noticeReceive(t, signals).Name != linuxTrayInterface+".NewIcon" {
		t.Fatal("missing icon signal")
	}
	object := peer.Object(client.Names()[0], linuxTrayPath)
	var value dbus.Variant
	if err := object.Call("org.freedesktop.DBus.Properties.Get", 0, linuxTrayInterface, "IconPixmap").Store(&value); err != nil {
		t.Fatal(err)
	}
	var pixmaps []linuxTrayPixmap
	if err := dbus.Store([]any{value.Value()}, &pixmaps); err != nil {
		t.Fatal(err)
	}
	if len(pixmaps) != 2 {
		t.Fatal(pixmaps)
	}
	for i, pixmap := range pixmaps {
		size := int32(32 * (i + 1))
		if pixmap.Width != size || pixmap.Height != size || len(pixmap.Pixels) != int(4*size*size) || !bytes.Equal(pixmap.Pixels[:4], []byte{128, 200, 80, 40}) {
			t.Fatalf("bad ARGB %dx%d %v", pixmap.Width, pixmap.Height, pixmap.Pixels[:4])
		}
	}
	tray.SetToolTip("Nightcord · 5 条未读")
	for _, name := range []string{"NewTitle", "NewToolTip"} {
		if noticeReceive(t, signals).Name != linuxTrayInterface+"."+name {
			t.Fatal("missing tooltip signal")
		}
	}
	if err := tray.SetIcon([]byte("bad png"), false); err == nil {
		t.Fatal("invalid image accepted")
	}
	// Invalid data must leave the last valid icon intact and emit no update.
	select {
	case signal := <-signals:
		t.Fatal(signal)
	case <-time.After(20 * time.Millisecond):
	}
}

func TestLinuxTrayActivationTokenScope(t *testing.T) {
	connect := linuxNoticeBus(t)
	client, peer, stranger := connect(), connect(), connect()
	queued := make(chan func(), 8)
	tokens := []string{}
	tray, err := newLinuxTray(client, []linuxTrayAction{{"show", func() {}}}, func(fn func()) { queued <- fn }, func() {}, func() {}, func(token string, fn func()) { tokens = append(tokens, token); fn() })
	if err != nil {
		t.Fatal(err)
	}
	defer tray.Destroy()
	call := func(c *dbus.Conn, method string, args ...any) {
		t.Helper()
		if err := c.Object(client.Names()[0], linuxTrayPath).Call(linuxTrayInterface+"."+method, 0, args...).Err; err != nil {
			t.Fatal(err)
		}
	}
	call(peer, "ProvideXdgActivationToken", "token-1")
	call(stranger, "Activate", int32(0), int32(0))
	noticeReceive(t, queued)()
	call(peer, "Activate", int32(0), int32(0))
	noticeReceive(t, queued)()
	call(peer, "Activate", int32(0), int32(0))
	noticeReceive(t, queued)()
	call(peer, "ProvideXdgActivationToken", "expired")
	tray.activationMu.Lock()
	tray.tokenExpires = time.Now().Add(-time.Second)
	tray.activationMu.Unlock()
	call(peer, "Activate", int32(0), int32(0))
	noticeReceive(t, queued)()
	if !reflect.DeepEqual(tokens, []string{"", "token-1", "", ""}) {
		t.Fatal(tokens)
	}
	call(peer, "ProvideXdgActivationToken", "cancelled")
	call(peer, "Activate", int32(0), int32(0))
	pending := noticeReceive(t, queued)
	tray.Destroy()
	pending()
	if len(tokens) != 4 {
		t.Fatal("closed tray consumed activation token")
	}
}

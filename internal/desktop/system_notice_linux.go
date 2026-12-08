//go:build linux

package desktop

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
	"github.com/godbus/dbus/v5"
	"golang.org/x/image/draw"
)

const linuxNoticeService = "org.freedesktop.Notifications"
const linuxNoticePath = dbus.ObjectPath("/org/freedesktop/Notifications")

// Keep the launcher hint independent of the executable's name (AppImage and
// development binaries can have other names). Both packages install this ID.
const linuxDesktopEntry = "nightcord-desktop"

type linuxNoticeImage struct {
	Width, Height, Stride int32
	Alpha                 bool
	Bits, Channels        int32
	Pixels                []byte
}

var linuxNoticeIcon = sync.OnceValue(func() linuxNoticeImage {
	source, err := png.Decode(bytes.NewReader(applicationIcon))
	if err != nil {
		return linuxNoticeImage{}
	}
	target := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	draw.CatmullRom.Scale(target, target.Bounds(), source, source.Bounds(), draw.Src, nil)
	return linuxNoticeImage{64, 64, int32(target.Stride), true, 8, 4, target.Pix}
})

func showSystemNotice(ctx context.Context, value systemNotice, clicked func()) (func(), error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	return showLinuxNotice(ctx, conn, value, clicked, activateLinuxNotice)
}

// Takes ownership of conn. A dedicated connection scopes subscriptions and
// cleanup to this notification; IDs are only meaningful within one server.
func showLinuxNotice(ctx context.Context, conn *dbus.Conn, value systemNotice, clicked func(), activate func(string, func())) (func(), error) {
	fail := func(err error) (func(), error) { conn.Close(); return nil, err }
	// Resolve/activate the server before pinning its unique owner. Reusing the
	// well-known name for cleanup could close an unrelated ID after a restart.
	if err := conn.Object(linuxNoticeService, linuxNoticePath).CallWithContext(ctx, linuxNoticeService+".GetServerInformation", 0).Err; err != nil {
		return fail(err)
	}
	var owner string
	if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, linuxNoticeService).Store(&owner); err != nil {
		return fail(err)
	}
	signals := make(chan *dbus.Signal, 16)
	conn.Signal(signals)
	if err := conn.AddMatchSignalContext(ctx, dbus.WithMatchSender(owner), dbus.WithMatchObjectPath(linuxNoticePath), dbus.WithMatchInterface(linuxNoticeService)); err != nil {
		return fail(err)
	}
	if err := conn.AddMatchSignalContext(ctx, dbus.WithMatchSender("org.freedesktop.DBus"), dbus.WithMatchObjectPath("/org/freedesktop/DBus"), dbus.WithMatchInterface("org.freedesktop.DBus"), dbus.WithMatchMember("NameOwnerChanged"), dbus.WithMatchArg(0, linuxNoticeService)); err != nil {
		return fail(err)
	}
	hints := map[string]dbus.Variant{
		"desktop-entry":  dbus.MakeVariant(linuxDesktopEntry),
		"suppress-sound": dbus.MakeVariant(true),
		"category":       dbus.MakeVariant("im.received"),
	}
	if icon := linuxNoticeIcon(); len(icon.Pixels) > 0 {
		hints["image-data"] = dbus.MakeVariant(icon)
	}
	object := conn.Object(owner, linuxNoticePath)
	var id uint32
	if err := object.CallWithContext(ctx, linuxNoticeService+".Notify", dbus.FlagNoAutoStart,
		"Nightcord", uint32(0), linuxDesktopEntry, value.Title, value.Body,
		[]string{"default", "打开 Nightcord"}, hints, int32(-1)).Store(&id); err != nil {
		return fail(err)
	}
	if id == 0 {
		return fail(fmt.Errorf("notification server returned zero ID"))
	}
	lifetime, cancel := context.WithCancel(context.Background())
	var closed atomic.Bool
	var withdrawOnce sync.Once
	withdraw := func() {
		withdrawOnce.Do(func() {
			cleanup, done := context.WithTimeout(context.Background(), time.Second)
			defer done()
			_ = object.CallWithContext(cleanup, linuxNoticeService+".CloseNotification", dbus.FlagNoAutoStart, id).Err
		})
	}
	stop := func() {
		if !closed.CompareAndSwap(false, true) {
			return
		}
		// Finish the bounded withdrawal before returning, including at process
		// shutdown. Do not wait for an activation queued on the UI thread.
		withdraw()
		cancel()
	}
	go func() {
		remove := true
		defer func() {
			closed.Store(true)
			cancel()
			if remove {
				withdraw()
			}
			conn.Close()
		}()
		token := ""
		for {
			select {
			case <-lifetime.Done():
				return
			case <-conn.Context().Done():
				remove = false
				return
			case signal, ok := <-signals:
				if !ok {
					remove = false
					return
				}
				if signal == nil {
					continue
				}
				if signal.Sender == "org.freedesktop.DBus" && signal.Path == "/org/freedesktop/DBus" && signal.Name == "org.freedesktop.DBus.NameOwnerChanged" {
					var name, old, next string
					if dbus.Store(signal.Body, &name, &old, &next) == nil && name == linuxNoticeService && old == owner && next != owner {
						remove = false
						return
					}
					continue
				}
				if signal.Sender != owner || signal.Path != linuxNoticePath || len(signal.Body) != 2 {
					continue
				}
				eventID, ok := signal.Body[0].(uint32)
				if !ok || eventID != id {
					continue
				}
				switch signal.Name {
				case linuxNoticeService + ".ActivationToken":
					if value, ok := signal.Body[1].(string); ok && len(value) <= 4096 && !strings.ContainsRune(value, 0) {
						token = value
					}
				case linuxNoticeService + ".NotificationClosed":
					if _, ok := signal.Body[1].(uint32); ok {
						remove = false
						return
					}
				case linuxNoticeService + ".ActionInvoked":
					if action, ok := signal.Body[1].(string); !ok || action != "default" {
						continue
					}
					activate(token, func() {
						if !closed.Load() {
							clicked()
						}
					})
					return // one activation at most; duplicate and late actions cannot navigate
				}
			}
		}
	}()
	return stop, nil
}

// GDK consumes the notification's Wayland token when the callback shows the
// window. Keep it on the UI thread and clear it afterwards, like shortcut
// activation; never put a per-click token in process-wide environment variables.
var linuxNoticeActivation = sync.OnceValue(func() func(string, func()) {
	library, err := purego.Dlopen("libgdk-3.so.0", purego.RTLD_NOW|purego.RTLD_LOCAL)
	fallback := func(_ string, fn func()) { fn() }
	if err != nil {
		return fallback
	}
	var display func() uintptr
	var displayType func() uintptr
	var isType func(uintptr, uintptr) bool
	var setID func(uintptr, *byte)
	bindings := []struct {
		target any
		name   string
	}{
		{&display, "gdk_display_get_default"}, {&displayType, "gdk_wayland_display_get_type"},
		{&isType, "g_type_check_instance_is_a"}, {&setID, "gdk_wayland_display_set_startup_notification_id"},
	}
	for _, binding := range bindings {
		symbol, err := purego.Dlsym(library, binding.name)
		if err != nil {
			purego.Dlclose(library)
			return fallback
		}
		purego.RegisterFunc(binding.target, symbol)
	}
	return func(token string, fn func()) {
		d := display()
		if token == "" || d == 0 || !isType(d, displayType()) {
			fn()
			return
		}
		data := append([]byte(token), 0)
		setID(d, &data[0])
		defer setID(d, nil)
		fn()
	}
})

func activateLinuxNotice(token string, clicked func()) {
	mygo.RunOnMain(func() { linuxNoticeActivation()(token, clicked) })
}

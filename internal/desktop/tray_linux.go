//go:build linux

package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
	xdraw "golang.org/x/image/draw"
)

const linuxTrayInterface = "org.kde.StatusNotifierItem"
const linuxTrayPath = dbus.ObjectPath("/StatusNotifierItem")
const linuxTrayMenuInterface = "com.canonical.dbusmenu"
const linuxTrayMenuPath = dbus.ObjectPath("/MenuBar")
const linuxTrayWatcher = "org.kde.StatusNotifierWatcher"

type linuxTrayPixmap struct {
	Width, Height int32
	Pixels        []byte
}
type linuxTrayTooltip struct {
	Icon               string
	Pixmaps            []linuxTrayPixmap
	Title, Description string
}
type linuxTrayAction struct {
	label string
	click func()
}

// A dedicated connection owns the icon and menu. Pixmaps stay in memory, so
// unread changes never accumulate temporary files or depend on an icon theme.
// Only the three immutable menu actions cross to the UI thread.
type linuxTray struct {
	activationMu    sync.Mutex
	token           string
	tokenSender     dbus.Sender
	tokenExpires    time.Time
	withActivation  func(string, func())
	conn            *dbus.Conn
	props           *prop.Properties
	actions         []linuxTrayAction
	post            func(func())
	activate, popup func()
	closed          atomic.Bool
	hostMu          sync.Mutex
	owner           string
}

func (a *desktop) newPlatformTray() (trayBackend, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	menu := a.backgroundMenu()
	actions := make([]linuxTrayAction, 0, len(menu.Items()))
	for _, item := range menu.Items() {
		actions = append(actions, linuxTrayAction{item.Label, func() { item.Click(item, nil) }})
	}
	return newLinuxTray(conn, actions, a.post, a.trayToggle, func() {
		// Hosts normally render Menu themselves. A host asking ContextMenu gets
		// the same native menu, anchored inside the restored application window.
		a.focusWindow()
		if window, ok := a.window.(*mygo.Window); ok {
			menu.PopupAt(window, 12, 40)
		}
	}, linuxNoticeActivation())
}

func newLinuxTray(conn *dbus.Conn, actions []linuxTrayAction, post func(func()), activate, popup func(), withActivation func(string, func())) (*linuxTray, error) {
	t := &linuxTray{conn: conn, actions: actions, post: post, activate: activate, popup: popup, withActivation: withActivation}
	if t.withActivation == nil {
		t.withActivation = func(_ string, fn func()) { fn() }
	}
	fail := func(err error) (*linuxTray, error) { t.Destroy(); return nil, err }
	item, menu := &linuxTrayItem{t}, &linuxTrayMenu{t}
	if err := conn.Export(item, linuxTrayPath, linuxTrayInterface); err != nil {
		return fail(err)
	}
	if err := conn.Export(menu, linuxTrayMenuPath, linuxTrayMenuInterface); err != nil {
		return fail(err)
	}
	properties := map[string]*prop.Prop{}
	values := map[string]any{
		"Category": "Communications", "Id": "nightcord-desktop-nightcord-main", "Title": "Nightcord",
		"Status": "Active", "WindowId": uint32(0), "IconThemePath": "", "IconName": "", "IconPixmap": []linuxTrayPixmap{},
		"OverlayIconName": "", "OverlayIconPixmap": []linuxTrayPixmap{},
		"AttentionIconName": "", "AttentionIconPixmap": []linuxTrayPixmap{}, "AttentionMovieName": "",
		"ToolTip":    linuxTrayTooltip{Pixmaps: []linuxTrayPixmap{}, Title: "Nightcord"},
		"ItemIsMenu": false, "Menu": linuxTrayMenuPath,
	}
	for name, value := range values {
		properties[name] = &prop.Prop{Value: value, Emit: prop.EmitFalse}
	}
	var err error
	t.props, err = prop.Export(conn, linuxTrayPath, map[string]map[string]*prop.Prop{linuxTrayInterface: properties})
	if err != nil {
		return fail(err)
	}
	mp, err := prop.Export(conn, linuxTrayMenuPath, map[string]map[string]*prop.Prop{linuxTrayMenuInterface: {
		"Version": {Value: uint32(3), Emit: prop.EmitConst}, "TextDirection": {Value: "ltr", Emit: prop.EmitConst},
		"Status": {Value: "normal", Emit: prop.EmitConst}, "IconThemePath": {Value: []string{}, Emit: prop.EmitConst},
	}})
	if err != nil {
		return fail(err)
	}
	for _, spec := range []struct {
		path       dbus.ObjectPath
		name       string
		object     any
		properties *prop.Properties
		signals    []introspect.Signal
	}{
		{linuxTrayPath, linuxTrayInterface, item, t.props, []introspect.Signal{{Name: "NewIcon"}, {Name: "NewToolTip"}, {Name: "NewTitle"}}},
		{linuxTrayMenuPath, linuxTrayMenuInterface, menu, mp, nil},
	} {
		node := &introspect.Node{Interfaces: []introspect.Interface{prop.IntrospectData, {
			Name: spec.name, Methods: introspect.Methods(spec.object), Properties: spec.properties.Introspection(spec.name), Signals: spec.signals,
		}}}
		if err := conn.Export(introspect.NewIntrospectable(node), spec.path, "org.freedesktop.DBus.Introspectable"); err != nil {
			return fail(err)
		}
	}
	if err := t.SetIcon(trayImage(0, "离线"), false); err != nil {
		return fail(err)
	}
	return t, nil
}

// Called by the platform monitor, never concurrently with itself. A successful
// registration AND a live panel are required before allowing a hidden window.
// Pin every registration to the current unique owner; retry failed registrations
// and re-register after a watcher restart, including when unread has not changed.
func (t *linuxTray) refreshHost() bool {
	t.hostMu.Lock()
	defer t.hostMu.Unlock()
	if t.closed.Load() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var owner string
	if t.conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, linuxTrayWatcher).Store(&owner) != nil {
		t.owner = ""
		return false
	}
	watcher := t.conn.Object(owner, "/StatusNotifierWatcher")
	if owner != t.owner {
		t.owner = ""
		if watcher.CallWithContext(ctx, linuxTrayWatcher+".RegisterStatusNotifierItem", dbus.FlagNoAutoStart, string(linuxTrayPath)).Err != nil {
			return false
		}
		t.owner = owner
	}
	var host dbus.Variant
	if watcher.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, linuxTrayWatcher, "IsStatusNotifierHostRegistered").Store(&host) != nil {
		return false
	}
	present, ok := host.Value().(bool)
	return ok && present && !t.closed.Load()
}

func (t *linuxTray) dispatch(sender dbus.Sender, fn func()) {
	if t.closed.Load() || fn == nil {
		return
	}
	t.activationMu.Lock()
	token, expires := "", t.tokenExpires
	if t.tokenSender == sender {
		if time.Now().Before(expires) {
			token = t.token
		}
		t.token = ""
	}
	t.activationMu.Unlock()
	t.post(func() {
		if !t.closed.Load() {
			if !time.Now().Before(expires) {
				token = ""
			}
			t.withActivation(token, fn)
		}
	})
}
func (t *linuxTray) Destroy() {
	if !t.closed.Swap(true) {
		t.conn.Close()
	}
}
func (t *linuxTray) SetIcon(data []byte, _ bool) error {
	if t.closed.Load() {
		return errors.New("tray closed")
	}
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return err
	}
	pixmaps := make([]linuxTrayPixmap, 0, 2)
	for _, size := range []int{32, 64} {
		target := image.NewNRGBA(image.Rect(0, 0, size, size))
		xdraw.CatmullRom.Scale(target, target.Bounds(), source, source.Bounds(), xdraw.Src, nil)
		pixels := make([]byte, 4*size*size)
		for y := 0; y < size; y++ {
			for x := 0; x < size; x++ {
				c := color.NRGBAModel.Convert(target.At(x, y)).(color.NRGBA)
				i := 4 * (y*size + x)
				// SNI ARGB32 uses network byte order and unassociated alpha.
				pixels[i], pixels[i+1], pixels[i+2], pixels[i+3] = c.A, c.R, c.G, c.B
			}
		}
		pixmaps = append(pixmaps, linuxTrayPixmap{int32(size), int32(size), pixels})
	}
	t.props.SetMust(linuxTrayInterface, "IconPixmap", pixmaps)
	return t.conn.Emit(linuxTrayPath, linuxTrayInterface+".NewIcon")
}
func (t *linuxTray) SetToolTip(value string) {
	if t.closed.Load() {
		return
	}
	t.props.SetMust(linuxTrayInterface, "Title", value)
	t.props.SetMust(linuxTrayInterface, "ToolTip", linuxTrayTooltip{Pixmaps: []linuxTrayPixmap{}, Title: value})
	_ = t.conn.Emit(linuxTrayPath, linuxTrayInterface+".NewTitle")
	_ = t.conn.Emit(linuxTrayPath, linuxTrayInterface+".NewToolTip")
}

type linuxTrayItem struct{ t *linuxTray }

func (i *linuxTrayItem) Activate(sender dbus.Sender, x, y int32) *dbus.Error {
	i.t.dispatch(sender, i.t.activate)
	return nil
}
func (i *linuxTrayItem) SecondaryActivate(sender dbus.Sender, x, y int32) *dbus.Error {
	i.t.dispatch(sender, i.t.actions[0].click)
	return nil
}
func (i *linuxTrayItem) ContextMenu(sender dbus.Sender, x, y int32) *dbus.Error {
	i.t.dispatch(sender, i.t.popup)
	return nil
}

// KDE passes a token immediately before activation. Keep only one bounded,
// short-lived token, scoped to its D-Bus sender and consumed once on the UI thread.
func (i *linuxTrayItem) ProvideXdgActivationToken(sender dbus.Sender, token string) *dbus.Error {
	if i.t.closed.Load() || len(token) > 4096 || strings.ContainsRune(token, 0) {
		return dbus.NewError("org.freedesktop.DBus.Error.InvalidArgs", nil)
	}
	i.t.activationMu.Lock()
	i.t.token, i.t.tokenSender, i.t.tokenExpires = token, sender, time.Now().Add(5*time.Second)
	i.t.activationMu.Unlock()
	return nil
}
func (i *linuxTrayItem) Scroll(delta int32, orientation string) *dbus.Error { return nil }

type linuxTrayMenu struct{ t *linuxTray }
type linuxTrayLayout struct {
	ID         int32
	Properties map[string]dbus.Variant
	Children   []dbus.Variant
}
type linuxTrayMenuProperties struct {
	ID         int32
	Properties map[string]dbus.Variant
}
type linuxTrayMenuEvent struct {
	ID        int32
	Event     string
	Data      dbus.Variant
	Timestamp uint32
}

var errLinuxTrayMenuID = dbus.NewError("com.canonical.dbusmenu.Error.InvalidMenuItem", []any{"Unknown menu item"})

func (m *linuxTrayMenu) valid(id int32) bool { return id >= 0 && int(id) <= len(m.t.actions) }
func (m *linuxTrayMenu) properties(id int32, names []string) map[string]dbus.Variant {
	values := map[string]dbus.Variant{}
	if id == 0 {
		values["children-display"] = dbus.MakeVariant("submenu")
	} else {
		values["label"] = dbus.MakeVariant(m.t.actions[id-1].label)
		values["enabled"], values["visible"] = dbus.MakeVariant(true), dbus.MakeVariant(true)
	}
	if len(names) == 0 {
		return values
	}
	filtered := map[string]dbus.Variant{}
	for _, name := range names {
		if v, ok := values[name]; ok {
			filtered[name] = v
		}
	}
	return filtered
}
func (m *linuxTrayMenu) GetLayout(parent, depth int32, names []string) (uint32, linuxTrayLayout, *dbus.Error) {
	if !m.valid(parent) {
		return 0, linuxTrayLayout{}, errLinuxTrayMenuID
	}
	layout := linuxTrayLayout{parent, m.properties(parent, names), []dbus.Variant{}}
	if parent == 0 && depth != 0 {
		for id := int32(1); int(id) <= len(m.t.actions); id++ {
			layout.Children = append(layout.Children, dbus.MakeVariant(linuxTrayLayout{id, m.properties(id, names), []dbus.Variant{}}))
		}
	}
	return 1, layout, nil
}
func (m *linuxTrayMenu) GetGroupProperties(ids []int32, names []string) ([]linuxTrayMenuProperties, *dbus.Error) {
	if len(ids) == 0 {
		for id := int32(0); int(id) <= len(m.t.actions); id++ {
			ids = append(ids, id)
		}
	}
	result := []linuxTrayMenuProperties{}
	for _, id := range ids {
		if m.valid(id) {
			result = append(result, linuxTrayMenuProperties{id, m.properties(id, names)})
		}
	}
	return result, nil
}
func (m *linuxTrayMenu) GetProperty(id int32, name string) (dbus.Variant, *dbus.Error) {
	if !m.valid(id) {
		return dbus.Variant{}, errLinuxTrayMenuID
	}
	value, ok := m.properties(id, nil)[name]
	if !ok {
		return dbus.Variant{}, dbus.NewError("com.canonical.dbusmenu.Error.InvalidProperty", []any{"Unknown menu property"})
	}
	return value, nil
}
func (m *linuxTrayMenu) Event(sender dbus.Sender, id int32, event string, data dbus.Variant, timestamp uint32) *dbus.Error {
	if !m.valid(id) {
		return errLinuxTrayMenuID
	}
	if id > 0 && event == "clicked" {
		m.t.dispatch(sender, m.t.actions[id-1].click)
	}
	return nil
}
func (m *linuxTrayMenu) EventGroup(sender dbus.Sender, events []linuxTrayMenuEvent) ([]int32, *dbus.Error) {
	failed := []int32{}
	for _, event := range events {
		if m.Event(sender, event.ID, event.Event, event.Data, event.Timestamp) != nil {
			failed = append(failed, event.ID)
		}
	}
	return failed, nil
}
func (m *linuxTrayMenu) AboutToShow(id int32) (bool, *dbus.Error) {
	if !m.valid(id) {
		return false, errLinuxTrayMenuID
	}
	return false, nil
}
func (m *linuxTrayMenu) AboutToShowGroup(ids []int32) ([]int32, []int32, *dbus.Error) {
	failed := []int32{}
	for _, id := range ids {
		if !m.valid(id) {
			failed = append(failed, id)
		}
	}
	return []int32{}, failed, nil
}

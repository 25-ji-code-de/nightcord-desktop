//go:build linux

package desktop

import (
	"context"
	"time"

	"github.com/godbus/dbus/v5"
)

// A watcher alone does not mean a panel displays the icon (notably
// GNOME without its indicator extension). Never strand a hidden window.
func trayHostPresent(conn *dbus.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	// A watcher can outlive every panel. Pin its unique owner so a replacement
	// cannot answer a property request made for the previous watcher. Do not
	// activate a service merely to check whether a recovery UI exists.
	var owner string
	if conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, "org.kde.StatusNotifierWatcher").Store(&owner) != nil {
		return false
	}
	var value dbus.Variant
	if conn.Object(owner, "/StatusNotifierWatcher").CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart,
		"org.kde.StatusNotifierWatcher", "IsStatusNotifierHostRegistered").Store(&value) != nil {
		return false
	}
	present, ok := value.Value().(bool)
	return ok && present
}

func (a *desktop) setupPlatformIntegration() {
	d := &a.background.integration
	a.setupAppImageMenu()
	available := false
	d.trayAvailable = func() bool { return available }
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		a.background.problem = "桌面会话总线不可用，关闭窗口将退出。"
		return
	}
	tray, nativeTray := a.background.tray.(*linuxTray)
	check := func() bool {
		if nativeTray {
			return tray.refreshHost()
		}
		return trayHostPresent(conn)
	}
	available = check()
	if !available {
		a.background.problem = "桌面未提供托盘区域，关闭窗口将退出。GNOME 可启用 AppIndicator 扩展。"
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.closePlatform = func() { cancel(); conn.Close() }
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				present := check()
				a.post(func() {
					if ctx.Err() != nil || available == present {
						return
					}
					available = present
					if !present {
						a.background.problem = "桌面托盘已离线，主窗口已恢复。"
						if a.background.hidden {
							a.focusWindow()
						}
					} else if a.background.tray != nil {
						a.background.problem = ""
					}
				})
			}
		}
	}()
}

func preferExternalBrowser() bool { return true }

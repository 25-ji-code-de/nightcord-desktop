package desktop

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const windowShortcut = "Ctrl+Shift+Space"

type desktopIntegration struct {
	shortcutEnabled, registered, ready, openAtLogin bool
	shortcutStatus, loginStatus                     string
	shortcutGeneration                              uint64
	shortcutUnbound                                 bool
	launcherPath, launcherStatus                    string
	launcherInstalled                               bool
	register                                        func(string, mygo.GlobalShortcutOptions, func()) error
	unregister                                      func(string)
	setLogin                                        func(bool) error
	getLogin                                        func() bool
	trayAvailable                                   func() bool
	closePlatform                                   func()
}

func (a *desktop) setupDesktopIntegration() {
	d := &a.background.integration
	d.ready = true
	d.register, d.unregister = mygo.GlobalShortcut.RegisterWith, mygo.GlobalShortcut.Unregister
	d.setLogin, d.getLogin = mygo.App.SetOpenAtLogin, mygo.App.OpenAtLogin
	d.openAtLogin = d.getLogin()
	a.setupPlatformIntegration()
	if d.shortcutEnabled {
		a.setWindowShortcut(true)
	}
}

func (a *desktop) setWindowShortcut(enabled bool) {
	d := &a.background.integration
	if d.register == nil {
		return
	}
	if !enabled {
		d.shortcutGeneration++
		d.shortcutUnbound = false
		if d.registered {
			d.unregister(windowShortcut)
		}
		d.registered, d.shortcutEnabled, d.shortcutStatus = false, false, ""
		a.persist()
		return
	}
	if d.registered {
		return
	}
	d.shortcutGeneration++
	generation := d.shortcutGeneration
	d.shortcutUnbound = false
	d.shortcutStatus = "已请求 Ctrl+Shift+Space；如桌面弹出授权，请选择允许。"
	err := d.register(windowShortcut, mygo.GlobalShortcutOptions{
		Description: "显示 Nightcord 主窗口",
		OnKeys: func(keys string) {
			if generation != d.shortcutGeneration {
				return
			}
			d.shortcutUnbound = keys == ""
			if keys == "" {
				d.shortcutStatus = "桌面未分配快捷键；可重试授权，或在系统快捷键设置中分配。"
			} else {
				d.shortcutStatus = "当前快捷键：" + keys
			}
			a.services.Invalidate()
		},
	}, func() {
		// Keep focus synchronous: MyGo scopes the Wayland activation token
		// to this callback. Queuing it would lose permission to take focus.
		if generation == d.shortcutGeneration && d.registered && !d.shortcutUnbound {
			a.focusWindow()
		}
	})
	if err != nil {
		d.shortcutGeneration++
		d.shortcutStatus = fmt.Sprintf("快捷键不可用（可能被占用，或桌面不支持授权）：%v", err)
		return
	}
	d.registered, d.shortcutEnabled = true, true
	if d.shortcutStatus == "已请求 Ctrl+Shift+Space；如桌面弹出授权，请选择允许。" {
		d.shortcutStatus = "已注册 Ctrl+Shift+Space；如桌面弹出授权，请选择允许。"
	}
	a.persist()
}

func (a *desktop) retryWindowShortcut() {
	d := &a.background.integration
	d.shortcutGeneration++
	if d.registered {
		d.unregister(windowShortcut)
		d.registered = false
	}
	a.setWindowShortcut(true)
}

func (a *desktop) setDesktopLogin(enabled bool) {
	d := &a.background.integration
	if d.setLogin == nil {
		return
	}
	if err := d.setLogin(enabled); err != nil {
		d.loginStatus = "无法修改登录自启：" + err.Error()
		return
	}
	d.openAtLogin = d.getLogin()
	d.loginStatus = ""
	if d.openAtLogin != enabled {
		d.loginStatus = "系统未应用自启设置，请检查系统的启动应用列表。"
	}
}

func (a *desktop) closeDesktopIntegration() {
	d := &a.background.integration
	d.shortcutGeneration++
	if d.registered {
		d.unregister(windowShortcut)
		d.registered = false
	}
	if d.closePlatform != nil {
		d.closePlatform()
		d.closePlatform = nil
	}
}

func (a *desktop) desktopIntegrationSettings(c *ui.Context) {
	d := &a.background.integration
	if !d.ready {
		return
	}
	a.platformDesktopSettings(c)
	value := "off"
	if d.openAtLogin {
		value = "on"
	}
	a.settingChoices(c, "desktop-login", "登录桌面时启动", &value, [][2]string{{"off", "关闭"}, {"on", "开启"}}, nil, func(v string) { a.setDesktopLogin(v == "on") })
	ui.Text(c, "自启时进入后台；托盘不可用时显示主窗口。AppImage 请放在固定位置后开启。可从系统启动应用列表关闭。").Wrap().FontSize(13).TextColor(a.theme.TextMuted)
	value = "off"
	if d.shortcutEnabled {
		value = "on"
	}
	a.settingChoices(c, "desktop-hotkey", "全局唤回 · Ctrl+Shift+Space", &value, [][2]string{{"off", "关闭"}, {"on", "开启"}}, nil, func(v string) { a.setWindowShortcut(v == "on") })
	if d.shortcutUnbound || (d.shortcutEnabled && !d.registered) {
		ui.Button(c.Key("desktop-hotkey-retry"), "重试快捷键授权").OnClick(a.retryWindowShortcut)
	}
	for _, status := range []string{d.loginStatus, d.shortcutStatus} {
		if status != "" {
			ui.Text(c, status).Wrap().FontSize(13).TextColor(a.theme.TextMuted)
		}
	}
}

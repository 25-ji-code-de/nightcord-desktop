//go:build linux

package desktop

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
)

const linuxDesktopFile = "nightcord-desktop.desktop"
const appImageMenuMarker = "X-Nightcord-AppImage=true\n"

func linuxDataHome() string {
	if path := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(path) {
		return path
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

func appImageMenuPaths() (entry, icon string) {
	base := linuxDataHome()
	return filepath.Join(base, "applications", linuxDesktopFile), filepath.Join(base, "icons", "hicolor", "512x512", "apps", "nightcord-appimage.png")
}

// MyGo derives the portal ID from the launcher, including an autostart or
// URL-handler launcher. Those have different names from the installed app.
// Normalize before the first portal request (Registry only permits one ID).
func preparePlatformDesktop() {
	entry, _ := appImageMenuPaths()
	if _, err := os.Stat(entry); err != nil {
		dirs := os.Getenv("XDG_DATA_DIRS")
		if dirs == "" {
			dirs = "/usr/local/share:/usr/share"
		}
		for _, base := range filepath.SplitList(dirs) {
			if !filepath.IsAbs(base) {
				continue
			}
			candidate := filepath.Join(base, "applications", linuxDesktopFile)
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				entry = candidate
				break
			}
		}
	}
	_ = os.Setenv("GIO_LAUNCHED_DESKTOP_FILE", entry)
}

func appImageExecutable() (string, error) {
	path := os.Getenv("APPIMAGE")
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\x00\r\n=") {
		return "", errors.New("请从固定位置运行 AppImage；路径须为绝对路径且不含换行或等号")
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("无法读取 AppImage：%w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return "", errors.New("AppImage 必须是可执行文件")
	}
	return filepath.Clean(path), nil
}

// Desktop entry string escaping precedes Exec argument unquoting; no shell
// is involved. Percent is a field code, even inside quotes.
func linuxEntryString(value string) string {
	return strings.NewReplacer("\\", "\\\\", "\n", "\\n", "\r", "\\r", "\t", "\\t").Replace(value)
}

func linuxExecArgument(value string) string {
	value = strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "`", "\\`", "$", "\\$", "%", "%%").Replace(value)
	return linuxEntryString("\"" + value + "\"")
}

func appImageMenuEntry(executable, icon string) []byte {
	// Gio checks the executable before expanding %% field codes. Using env
	// makes the AppImage an argument, so paths containing % work too.
	return []byte("[Desktop Entry]\nType=Application\nName=Nightcord\nComment=Native Nightcord chat\nExec=/usr/bin/env -- " + linuxExecArgument(executable) + " %u\nIcon=" + linuxEntryString(icon) + "\nTerminal=false\nCategories=Network;InstantMessaging;\nStartupWMClass=nightcord-desktop\nMimeType=x-scheme-handler/net.de5.nightcord.desktop;\nStartupNotify=true\n" + appImageMenuMarker)
}

func appImageLoginPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(base) {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "autostart", oauthProtocol+".desktop")
}

func setAppImageLogin(enabled bool) error {
	path := appImageLoginPath()
	if !enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	executable, err := appImageExecutable()
	if err != nil {
		return err
	}
	return atomicSave(path, []byte("[Desktop Entry]\nType=Application\nName=Nightcord\nExec=/usr/bin/env -- "+linuxExecArgument(executable)+" --mygo-opened-at-login\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"))
}

func appImageOpenAtLogin() bool {
	data, err := os.ReadFile(appImageLoginPath())
	if err != nil {
		return false
	}
	section, executable := "", ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = line
		}
		if section != "[Desktop Entry]" {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if key == "Hidden" && value == "true" || key == "X-GNOME-Autostart-enabled" && value == "false" {
			return false
		}
		if key == "Exec" {
			executable = value
		}
	}
	// Also recognize entries from earlier MyGo packages, without rewriting
	// the user's login preference just because the app was upgraded.
	return executable != ""
}

func ownedAppImageEntry(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("应用菜单入口不是普通文件，未修改")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if !bytes.Contains(data, []byte("\n"+appImageMenuMarker)) {
		return nil, errors.New("已有其他来源的 Nightcord 菜单入口，未修改")
	}
	return data, nil
}

func manageDesktopMenu(action string) error {
	if action != "install" && action != "remove" {
		return errors.New("desktop-menu 仅接受 install 或 remove")
	}
	entry, icon := appImageMenuPaths()
	if _, err := ownedAppImageEntry(entry); err != nil {
		return err
	}
	if action == "remove" {
		if err := os.Remove(entry); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		// Leave any user-replaced icon alone. No settings, login entry or MIME
		// defaults are removed by this application-menu operation.
		if data, err := os.ReadFile(icon); err == nil && bytes.Equal(data, applicationIcon) {
			return os.Remove(icon)
		}
		return nil
	}
	executable, err := appImageExecutable()
	if err != nil {
		return err
	}
	if err := atomicSave(icon, applicationIcon); err != nil {
		return err
	}
	return atomicSave(entry, appImageMenuEntry(executable, icon))
}

func (a *desktop) setupAppImageMenu() {
	d := &a.background.integration
	d.launcherPath = os.Getenv("APPIMAGE")
	if d.launcherPath == "" {
		return
	}
	d.setLogin, d.getLogin = setAppImageLogin, appImageOpenAtLogin
	d.openAtLogin = d.getLogin()
	entry, icon := appImageMenuPaths()
	data, _ := ownedAppImageEntry(entry)
	d.launcherInstalled = bytes.Equal(data, appImageMenuEntry(filepath.Clean(d.launcherPath), icon))
}

func (a *desktop) platformDesktopSettings(c *ui.Context) {
	d := &a.background.integration
	if d.launcherPath == "" {
		return
	}
	ui.Text(c, "将当前 AppImage 添加到应用菜单，方便下次打开。移动文件后请重新添加；登录自启需单独开启。").Wrap().FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted)
	label, action := "添加到应用菜单", "install"
	if d.launcherInstalled {
		label, action = "移除应用菜单入口", "remove"
	}
	a.systemNoticeButton(c.Key("desktop-launcher"), label).Margin(8, 0, 12, 0).OnClick(func() {
		if err := manageDesktopMenu(action); err != nil {
			d.launcherStatus = "无法修改应用菜单：" + err.Error()
			return
		}
		a.setupAppImageMenu()
		d.launcherStatus = "已移除应用菜单入口。"
		if action == "install" {
			d.launcherStatus = "已添加到应用菜单。请重新打开应用后启用全局快捷键。"
		}
	})
	if d.launcherStatus != "" {
		ui.Text(c, d.launcherStatus).Wrap().FontSize(13).LineHeight(1.6).TextColor(a.theme.TextMuted).Role(ui.RoleStatus)
	}
}

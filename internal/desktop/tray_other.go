//go:build !linux

package desktop

import "github.com/egoist/mygo"

func (a *desktop) newPlatformTray() (trayBackend, error) {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "nightcord-main", Icon: applicationIcon, ToolTip: "Nightcord"})
	if err != nil {
		return nil, err
	}
	tray.OnClick(a.trayToggle)
	tray.SetMenu(a.backgroundMenu())
	return tray, nil
}

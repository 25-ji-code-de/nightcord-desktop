//go:build !linux

package desktop

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) setupPlatformIntegration() {}

func preferExternalBrowser() bool { return false }

func preparePlatformDesktop()                            {}
func (a *desktop) platformDesktopSettings(c *ui.Context) {}
func manageDesktopMenu(action string) error {
	return fmt.Errorf("应用菜单安装仅适用于 Linux AppImage")
}

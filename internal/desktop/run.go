package desktop

import (
	"flag"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Run starts the native desktop application on the calling OS thread.
func Run() {
	o, err := parseLaunchOptions(flag.CommandLine, os.Args[1:])
	if err != nil {
		log.Fatal(err)
	}
	if o.desktopMenu != "" {
		if err := manageDesktopMenu(o.desktopMenu); err != nil {
			log.Fatal(err)
		}
		return
	}
	preparePlatformDesktop()
	if o.width < 320 || o.height < 320 {
		log.Fatal("minimum window/snapshot size is 320x320")
	}
	a := newDesktop()
	mygo.App.SetName("Nightcord Desktop")
	if o.live() {
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
		mygo.App.OnSecondInstance(func(args []string, _ string) {
			a.focusWindow() // Restore before relying on the native view to drain updates.
			a.post(func() { a.protocolArguments(args); a.focusWindow() })
		})
	}

	a.configureLaunch(o)
	if err := o.applyPreview(a); err != nil {
		log.Fatal(err)
	}
	if o.snapshot != "" {
		if err := writeSnapshot(o.snapshot, a, o.width, o.height); err != nil {
			log.Fatal(err)
		}
		return
	}

	mygo.App.WhenReady(func() { a.openWindow(o) })
	err = mygo.App.Run()
	a.shutdown()
	// The UI loop has finished; allow the leave request to release membership.
	if a.voice != nil {
		select {
		case <-a.voice.done:
		case <-time.After(6 * time.Second):
		}
	}
	if err != nil {
		log.Fatal(err)
	}
}

func (a *desktop) configureLaunch(o launchOptions) {
	a.serverURL, a.roomName, a.oauthClient, a.oauthRedirect = o.server, o.room, o.oauthClient, o.oauthRedirect
	if o.live() {
		a.live = true
		a.loginOpen = true
		a.messages = nil
		a.tasks = nil
	}
	if o.snapshot == "" {
		path := o.dataPath
		if path == "" {
			config, err := os.UserConfigDir()
			if err != nil {
				log.Fatal(err)
			}
			path = filepath.Join(config, "nightcord-desktop", "state.json")
		}
		if err := a.loadState(path); err != nil {
			a.storageError = "无法读取本地设置：" + err.Error()
			log.Print(a.storageError)
		}
	}
}

func (a *desktop) openWindow(o launchOptions) {
	window := mygo.NewWindow(mygo.WindowOptions{
		Title: "Nightcord", Width: o.width, Height: o.height,
		MinWidth: 320, MinHeight: 320,
		UseContentSize: true,
		TitleBarStyle:  mygo.TitleBarHidden, HideWindowButtons: true,
		TitleBarHeight:  headerHeight,
		BackgroundColor: "#50476A",
		Content:         ui.View(a.view),
	})
	a.window = window
	a.setupBackground(window)
	a.setupDesktopIntegration()
	if o.background || mygo.App.WasOpenedAtLogin() {
		a.hideToBackground()
	}
	a.mediaNetwork = true
	if a.live && mygo.NotificationsSupported() {
		a.systemNotices.backend = showSystemNotice
	}
	window.OnFocus(func() { a.post(func() { a.setWindowAway(false) }) })
	window.OnBlur(func() { a.post(func() { a.setWindowAway(true) }) })
	if err := window.SetIcon(applicationIcon); err != nil {
		log.Printf("set application icon: %v", err)
	}
	window.OnClosed(a.shutdown)
	a.restoreOAuth()
	if a.live {
		a.protocolArguments(o.args)
	}
}

func writeSnapshot(path string, a *desktop, width, height int) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	err = png.Encode(f, ui.Render(a.view, width, height, 1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	return closeErr
}

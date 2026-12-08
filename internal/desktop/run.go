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
	snapshot := flag.String("snapshot", "", "render the native view to a PNG without opening a window")
	desktopMenu := flag.String("desktop-menu", "", "Linux AppImage application menu: install or remove")
	panel := flag.String("panel", "chat", "initial panel: chat, search, inbox, tasks, help, settings, emoji, mentions, profile, voice")
	palette := flag.String("palette", "gray-purple", "palette: gray (gray-purple) indigo or plum-orchid")
	square := flag.Bool("square", false, "disable rounded corners")
	classic := flag.Bool("classic-members", false, "use the classic member list")
	width := flag.Int("width", 1200, "window or snapshot width (minimum 320)")
	height := flag.Int("height", 780, "window or snapshot height (minimum 320)")
	dataPath := flag.String("data", "", "local state file (default: user config directory)")
	background := flag.Bool("background", false, "start in the tray when available")
	demo := flag.Bool("demo", false, "start with offline fixture data for visual review")
	server := flag.String("server", defaultServerURL, "chat API base URL")
	room := flag.String("room", "nightcord-default", "chat room")
	oauthClient := flag.String("oauth-client", defaultOAuthClient, "registered SEKAI Pass OAuth client")
	oauthRedirect := flag.String("oauth-redirect", defaultOAuthRedirect, "registered native application callback URI (must match exactly)")
	flag.Parse()
	if *desktopMenu != "" {
		if err := manageDesktopMenu(*desktopMenu); err != nil {
			log.Fatal(err)
		}
		return
	}
	preparePlatformDesktop()
	if *width < 320 || *height < 320 {
		log.Fatal("minimum window/snapshot size is 320x320")
	}
	a := newDesktop()
	mygo.App.SetName("Nightcord Desktop")
	if *snapshot == "" && !*demo {
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
		mygo.App.OnSecondInstance(func(args []string, _ string) {
			a.focusWindow() // Restore before relying on the native view to drain updates.
			a.post(func() { a.protocolArguments(args); a.focusWindow() })
		})
	}
	a.serverURL, a.roomName, a.oauthClient, a.oauthRedirect = *server, *room, *oauthClient, *oauthRedirect
	if *snapshot == "" && !*demo {
		a.live = true
		a.loginOpen = true
		a.messages = nil
		a.tasks = nil
	}
	if *snapshot == "" {
		path := *dataPath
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
	switch *panel {
	case "chat", "search", "inbox", "tasks", "help", "settings", "emoji", "mentions", "profile", "voice":
		a.previewPanel(*panel)
	default:
		log.Fatalf("unknown panel %q", *panel)
	}
	if *palette == "gray" {
		*palette = "gray-purple"
	}
	if *palette != "gray-purple" && *palette != "indigo" && *palette != "plum-orchid" {
		log.Fatalf("unknown palette %q", *palette)
	}
	flag.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "palette":
			a.paletteName = *palette
		case "square":
			a.rounded = !*square
		case "classic-members":
			a.classicMembers = *classic
		}
	})
	a.applyAppearance()
	if *snapshot != "" {
		if err := writeSnapshot(*snapshot, a, *width, *height); err != nil {
			log.Fatal(err)
		}
		return
	}
	mygo.App.WhenReady(func() {
		window := mygo.NewWindow(mygo.WindowOptions{
			Title: "Nightcord", Width: *width, Height: *height,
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
		if *background || mygo.App.WasOpenedAtLogin() {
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
			a.protocolArguments(flag.Args())
		}
	})
	err := mygo.App.Run()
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

// Preview routes use the same state and controls as the interactive app.
func (a *desktop) previewPanel(panel string) {
	a.panel = "chat"
	switch panel {
	case "settings":
		a.openSettings()
	case "emoji", "mentions":
		a.send("新曲完成！ :joy: 😂  :heart: ❤️  :sparkles: ✨")
		draft, kind := "::", "emoji"
		if panel == "mentions" {
			draft, kind = "@", "mention"
		}
		a.draft = draft
		caret := len([]rune(draft))
		a.pendingCaret = &caret
		a.completionText, a.completionStart, a.completionEnd = draft, caret, caret
		a.completion = completionState{kind: kind, start: 0, end: caret}
	case "profile":
		a.profile, a.profileOpen = a.members[1], true
	case "voice":
		a.voiceOpen = true
	default:
		a.panel = panel
	}
}

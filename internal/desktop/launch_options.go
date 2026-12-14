package desktop

import (
	"flag"
	"fmt"
)

type launchOptions struct {
	snapshot, desktopMenu, panel, palette, dataPath string
	server, room, oauthClient, oauthRedirect        string
	square, classic, background, demo               bool
	width, height                                   int
	setPalette, setSquare, setClassic               bool
	args                                            []string
}

func parseLaunchOptions(flags *flag.FlagSet, args []string) (launchOptions, error) {
	var o launchOptions
	flags.StringVar(&o.snapshot, "snapshot", "", "render the native view to a PNG without opening a window")
	flags.StringVar(&o.desktopMenu, "desktop-menu", "", "Linux AppImage application menu: install or remove")
	flags.StringVar(&o.panel, "panel", "chat", "initial panel: chat, search, inbox, tasks, help, settings, emoji, mentions, profile, voice")
	flags.StringVar(&o.palette, "palette", "gray-purple", "palette: gray (gray-purple) indigo or plum-orchid")
	flags.BoolVar(&o.square, "square", false, "disable rounded corners")
	flags.BoolVar(&o.classic, "classic-members", false, "use the classic member list")
	flags.IntVar(&o.width, "width", 1200, "window or snapshot width (minimum 320)")
	flags.IntVar(&o.height, "height", 780, "window or snapshot height (minimum 320)")
	flags.StringVar(&o.dataPath, "data", "", "local state file (default: user config directory)")
	flags.BoolVar(&o.background, "background", false, "start in the tray when available")
	flags.BoolVar(&o.demo, "demo", false, "start with offline fixture data for visual review")
	flags.StringVar(&o.server, "server", defaultServerURL, "chat API base URL")
	flags.StringVar(&o.room, "room", "nightcord-default", "chat room")
	flags.StringVar(&o.oauthClient, "oauth-client", defaultOAuthClient, "registered SEKAI Pass OAuth client")
	flags.StringVar(&o.oauthRedirect, "oauth-redirect", defaultOAuthRedirect, "registered native application callback URI (must match exactly)")

	if err := flags.Parse(args); err != nil {
		return o, err
	}
	o.args = flags.Args()
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "palette":
			o.setPalette = true
		case "square":
			o.setSquare = true
		case "classic-members":
			o.setClassic = true
		}
	})
	return o, nil
}

func (o launchOptions) live() bool { return o.snapshot == "" && !o.demo }

// Only explicit command-line options may override persisted appearance.
func (o launchOptions) applyPreview(a *desktop) error {
	switch o.panel {
	case "chat", "search", "inbox", "tasks", "help", "settings", "emoji", "mentions", "profile", "voice":
		a.previewPanel(o.panel)
	default:
		return fmt.Errorf("unknown panel %q", o.panel)
	}
	if o.palette == "gray" {
		o.palette = "gray-purple"
	}
	if o.palette != "gray-purple" && o.palette != "indigo" && o.palette != "plum-orchid" {
		return fmt.Errorf("unknown palette %q", o.palette)
	}

	if o.setPalette {
		a.paletteName = o.palette
	}
	if o.setSquare {
		a.rounded = !o.square
	}
	if o.setClassic {
		a.classicMembers = o.classic
	}
	a.applyAppearance()
	return nil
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

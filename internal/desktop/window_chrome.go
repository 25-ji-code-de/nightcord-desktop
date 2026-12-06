package desktop

import "github.com/egoist/mygo/ui"

type windowControls interface {
	Minimize()
	ToggleMaximize()
	IsMaximized() bool
	Close()
}

// Keep the reference's 12 px dots and 20 px center spacing. The transparent
// hit targets extend into the gaps without shifting the visible artwork.
func (a *desktop) windowButtons(c *ui.Context) ui.Element {
	row := ui.Row(c.Key("window-buttons")).Label("窗口控制").Size(52, 28).Shrink(0)
	if a.window != nil && a.windowDialog() != "" {
		return row // The active modal owns the controls and their input scope.
	}
	return row.Children(func() { a.windowDots(c) })
}

func (a *desktop) windowDots(c *ui.Context) {
	maximize := "最大化窗口"
	if a.window != nil && a.window.IsMaximized() {
		maximize = "还原窗口"
	}
	for i, spec := range []struct{ key, label, color string }{
		{"minimize", "最小化窗口", "#62C4ED"},
		{"maximize", maximize, "#F5C03B"},
		{"close", "关闭窗口", "#F25A64"},
	} {
		if a.window == nil {
			ui.Box(c).Absolute().Left(float32(i*20)).Top(8).Size(12, 12).Radius(a.radius(6)).Background(ui.Hex(spec.color))
			continue
		}
		button := ui.ButtonBase(c.Key(spec.key)).Label(spec.label).Tooltip(spec.label).
			Absolute().Left(float32(i*20-4)).Top(0).Size(20, 28).Padding(0).Center().Radius(4).
			Background(ui.Transparent).Transition(hoverMotion(120))
		if button.Hovered() {
			button.Background(ui.RGBA(255, 255, 255, .12))
		}
		switch spec.key {
		case "minimize":
			button.OnClick(a.window.Minimize)
		case "maximize":
			button.MaximizeButton().OnClick(a.window.ToggleMaximize)
		case "close":
			button.OnClick(a.window.Close)
		}
		button.Children(func() {
			ui.Box(c).Size(12, 12).Radius(a.radius(6)).Background(ui.Hex(spec.color))
		})
	}
}

// Match view's overlay order so only the frontmost dialog owns the controls.
func (a *desktop) windowDialog() string {
	if a.rooms.admin.leave != nil {
		return "room-discard"
	}
	if !a.devFeatures && a.rooms.confirm != nil {
		return "room-action"
	}
	if a.privatePicker.open && (a.devFeatures || a.privatePicker.source != "dm") {
		return "private-media"
	}
	for _, item := range []struct {
		key  string
		open bool
	}{
		{"image-viewer", a.imageOpen}, {"login", a.loginOpen},
		{"profile-card-dialog", a.profileCard.open}, {"guest-name-dialog", a.profileView.nameOpen}, {"voice-dialog", a.voiceOpen}, {"profile-dialog", a.profileOpen},
		{"settings-dialog", a.settingsOpen}, {"navigation-drawer", a.drawerOpen},
	} {
		if item.open {
			return item.key
		}
	}
	return ""
}

func (a *desktop) dialog(c *ui.Context, key string, open *bool, content func(ui.Element, ui.Element)) ui.Element {
	return ui.DialogBase(c.Key(key), open, func(backdrop, panel ui.Element) {
		content(backdrop, panel)
		if a.window == nil || a.windowDialog() != key {
			return
		}
		// Stay in the modal's input scope; drawing an ordinary overlay would
		// leave its buttons blocked by the modal. Keep dragging behind its panel.
		panel.ZIndex(1)
		backdrop.Children(func() {
			height := chatHeaderHeight(c)
			if a.panel != "chat" {
				height = 48
			}
			ui.Box(c.Key("window-drag")).Label("窗口拖动区域").Absolute().Left(0).Right(0).Top(0).Height(height).DragWindow()
			ui.Row(c.Key("modal-window-buttons")).Label("窗口控制").Absolute().Right(16).Top((height-1-28)/2).Size(52, 28).ZIndex(2).
				Children(func() { a.windowDots(c) })
		})
	})
}

func chatHeaderHeight(c *ui.Context) float32 {
	w, h := c.Size()
	if w <= 768 && w > h {
		return 41
	}
	return headerHeight
}

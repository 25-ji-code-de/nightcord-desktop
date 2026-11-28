package desktop

import "github.com/egoist/mygo/ui"

// Main uses the shared emoji/sticker grid immediately above the composer.
// The draft and its selection stay intact until the user picks an item.
func (a *desktop) dmMediaPicker(c *ui.Context, composer ui.Element) {
	p := &a.privatePicker
	if p.source != "dm" || !p.open {
		return
	}
	draft := a.pickerDraft()
	if draft == nil || draft.Text != p.text {
		a.closePrivatePicker()
		return
	}
	width, height := c.Size()
	available := width - 2*a.mobileSize(24, 12)
	if !a.dmCompact(c) {
		available -= navigationWidth + 280
	}
	open := p.open
	ui.PopoverBase(c.Key("dm-picker"), composer, &open, func(panel ui.Element) {
		panel.Label("会话表情选择器").AttachTo(composer, ui.AnchorTopLeft, ui.AnchorBottomLeft).
			Left(a.mobileSize(24, 12)).Width(min(float32(430), available)).MaxHeight(min(float32(360), height*.45)).
			Radius(a.radius(8)).Background(a.colors.navigation).Border(1, alpha(a.theme.Text, .12)).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .3)).Children(func() {
			a.mediaPickerContent(c, &p.state, &p.category, &p.list, &p.reveal, a.choosePrivateMedia)
		})
	})
	if p.open && !open {
		a.closePrivatePicker()
	}
}

func (a *desktop) dmPickerKey(draft *dmDraft, key ui.TextKey) bool {
	p := &a.privatePicker
	if !p.open || p.source != "dm" || key.Mods != 0 || a.pickerDraft() != draft {
		return false
	}
	if key.Key == ui.KeyEscape {
		a.closePrivatePicker()
		return true
	}
	options := a.pickerOptions(p.state.kind, "", p.category)
	switch key.Key {
	case ui.KeyUp, ui.KeyDown:
		if len(options) > 0 {
			delta := 1
			if key.Key == ui.KeyUp {
				delta = -1
			}
			p.state.selected = (p.state.selected + delta + len(options)) % len(options)
			p.reveal = true
		}
		return true
	case ui.KeyEnter, ui.KeyTab:
		if len(options) > 0 && key.Text() == p.text {
			a.choosePrivateMedia(options[p.state.selected%len(options)])
			key.SetText(draft.Text)
		}
		return true
	}
	return false
}

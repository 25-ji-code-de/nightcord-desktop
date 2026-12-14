package desktop

import "github.com/egoist/mygo/ui"

type privatePickerState struct {
	open, focus, reveal  bool
	auth                 *passSession
	source, id, category string
	text                 string
	state                completionState
	list                 ui.ListState
}

func (a *desktop) privatePickerButtons(c *ui.Context, source, id string, d *dmDraft, disabled bool) {
	for _, kind := range []string{"emoji", "sticker"} {
		label := map[string]string{"emoji": "选择表情", "sticker": "选择贴纸"}[kind]
		ui.Button(c, label).Disabled(disabled || d.ClientID != "").OnClick(func() {
			a.privatePicker = privatePickerState{open: true, focus: true, auth: a.pass, source: source, id: id, state: completionState{kind: kind}}
			if kind == "sticker" {
				a.loadStickers()
			}
		})
	}
}

func (a *desktop) pickerDraft() *dmDraft {
	p := &a.privatePicker
	if p.auth == nil || p.auth != a.pass || a.panel != p.source {
		return nil
	}
	if p.source == "dm" {
		cv := a.dmSelected()
		if !a.devFeatures && (a.dm.mode != "on" || !a.dm.ready || cv == nil || cv.State != "none" && cv.State != "accepted") {
			return nil
		}
		if cv != nil && !cv.Hidden && cv.ID == p.id && a.dm.auth == p.auth {
			return a.dmDraft()
		}
	}
	if p.source == "room-chat" && a.managedChat.auth == p.auth && a.managedChat.room.ID == p.id {
		return a.managedDraft()
	}
	return nil
}

func (a *desktop) closePrivatePicker() {
	a.clearThumbnails()
	source := a.privatePicker.source
	a.privatePicker = privatePickerState{}
	if source == "dm" {
		a.dm.focusDraft = true
	} else if source == "room-chat" {
		a.managedChat.focusDraft = true
	}
}

func (a *desktop) choosePrivateMedia(o completionOption) {
	a.cacheMediaOption(o)
	d := a.pickerDraft()
	if d == nil || d.ClientID != "" {
		a.closePrivatePicker()
		return
	}
	runes := []rune(d.Text)
	start := max(0, min(d.start, len(runes)))
	end := max(start, min(d.end, len(runes)))
	d.Text = string(runes[:start]) + o.insertion + string(runes[end:])
	caret := start + len([]rune(o.insertion))
	d.caret = &caret
	a.closePrivatePicker()
}

func (a *desktop) privateMediaDialog(c *ui.Context) {
	p := &a.privatePicker
	if p.open && (a.pickerDraft() == nil || a.pickerDraft().ClientID != "") {
		a.closePrivatePicker()
		return
	}
	if !a.devFeatures && p.source == "dm" {
		return // The main DM composer owns its inline popover.
	}
	open := p.open
	a.dialog(c, "private-media", &open, func(backdrop, panel ui.Element) {
		width, height := c.Size()
		backdrop.Background(ui.RGBA(10, 8, 18, .6))
		panel.Label("会话表情选择器").Width(min(float32(480), width-32)).MaxHeight(height - 80).Padding(12).Gap(8).Radius(a.radius(12)).Background(a.colors.navigation).Transition(profileMotion()).Children(func() {
			ui.Row(c).Gap(8).Children(func() {
				for _, kind := range []string{"emoji", "sticker"} {
					ui.Button(c, map[string]string{"emoji": "表情", "sticker": "贴纸"}[kind]).Selected(p.state.kind == kind).OnClick(func() {
						p.state = completionState{kind: kind}
						p.category = ""
						p.list.ScrollTo(0, ui.Start)
						p.focus = true
						if kind == "sticker" {
							a.loadStickers()
						}
					})
				}
				ui.Spacer(c)
				ui.Button(c, "关闭选择器").OnClick(a.closePrivatePicker)
			})
			prior := p.state.query
			input := ui.TextInput(c, &p.state.query).Label("搜索表情或贴纸").Placeholder("搜索名称、emoji 或贴纸拼音").FillWidth().OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 {
					return false
				}
				opts := a.pickerOptions(p.state.kind, p.state.query, p.category)
				switch k.Key {
				case ui.KeyDown, ui.KeyUp:
					if len(opts) > 0 {
						delta := 1
						if k.Key == ui.KeyUp {
							delta = -1
						}
						p.state.selected = (p.state.selected + delta + len(opts)) % len(opts)
						p.reveal = true
					}
					return true
				case ui.KeyEnter:
					if len(opts) > 0 {
						a.choosePrivateMedia(opts[p.state.selected%len(opts)])
					}
					return true
				}
				return false
			})
			if p.focus {
				input.Focus()
				p.focus = false
			}
			if prior != p.state.query {
				p.state.selected = 0
				p.list.ScrollTo(0, ui.Start)
			}
			ui.Column(c).FillWidth().MinHeight(0).Children(func() { a.mediaPickerContent(c, &p.state, &p.category, &p.list, &p.reveal, a.choosePrivateMedia) })
		})
	})
	if p.open && !open {
		a.closePrivatePicker()
	}
}

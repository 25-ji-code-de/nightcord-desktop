package desktop

import (
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
)

type voiceInput struct {
	ID, Label string
	index     uintptr // Only valid for the enumeration that produced this entry.
}

// Resolve the opaque interface again before opening; a saved numeric index can
// refer to another microphone after devices are removed or reordered.
func resolveVoiceInput(id string, list func() ([]voiceInput, error)) (uintptr, error) {
	if id == "" {
		return 0xffffffff, nil
	}
	inputs, err := list()
	if err != nil {
		return 0, err
	}
	for _, input := range inputs {
		if input.ID == id {
			return input.index, nil
		}
	}
	return 0, errors.New("所选麦克风已断开，请重新选择输入设备")
}

type voiceInputResult struct {
	inputs []voiceInput
	err    error
}
type voiceDeviceState struct {
	selected voiceInput
	inputs   []voiceInput
	pending  chan voiceInputResult
	err      error
	focus    bool
	open     bool
	selector ui.Handle
	list     func() ([]voiceInput, error)
}

func (a *desktop) refreshVoiceInputs() {
	d := &a.voiceDevices
	if d.pending != nil {
		return
	}
	list := d.list
	if list == nil {
		list = listVoiceInputs
	}
	result := make(chan voiceInputResult, 1)
	d.pending, d.err = result, nil
	go func() {
		inputs, err := list()
		result <- voiceInputResult{inputs, err}
	}()
}

func (a *desktop) openVoiceDevice() {
	a.voiceScreen = "device"
	a.voiceDevices.focus = true
	if voiceInputSupported() || a.voiceDevices.list != nil {
		a.refreshVoiceInputs()
	}
}

func (a *desktop) returnVoiceDevice(c *ui.Context) {
	a.voiceScreen = ""
	a.voiceDevices.pending = nil
	a.voiceDevices.focus = false
	a.voiceDevices.open = false
	a.voiceSettings.Focus(c)
}

func (a *desktop) selectVoiceInput(input voiceInput) {
	if !a.voiceOpen || a.voiceScreen != "device" || a.voiceDevices.selected.ID == input.ID {
		return
	}
	a.voiceDevices.selected = input
	// Match main: changing devices mutes, and requires an explicit new unmute.
	// Cancellation also covers a capture still being opened/negotiated.
	if a.voice != nil && a.voice.ctx.Err() == nil && (a.voiceState.Microphone || a.voiceState.Busy) {
		a.voice.microphone(false, "")
		a.voiceState.Busy = true
	}
}

func (a *desktop) voiceDeviceView(c *ui.Context) {
	d := &a.voiceDevices
	supported := voiceInputSupported() || d.list != nil
	if d.pending != nil {
		select {
		case result := <-d.pending:
			d.pending, d.err = nil, result.err
			if result.err == nil {
				d.inputs = result.inputs
			}
		default:
			c.After(20 * time.Millisecond)
		}
	}
	muted, ink := ui.Hex("#9C9C9C"), ui.Hex("#D0D0D0")
	ui.Column(c.Key("voice-device-view")).Grow(1).MinHeight(0).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Enter: &ui.Motion{Opacity: 0}}).Children(func() {
		ui.Row(c).Height(28).Shrink(0).AlignItems(ui.Center).Children(func() {
			b := ui.ButtonBase(c.Key("voice-device-back")).Bind(&a.voiceBack).Label("返回通话").Size(44, 44).Margin(0, 0, 0, -12).Padding(0).Shrink(0).Center().TextColor(muted).FocusRingColor(a.theme.AccentHover).OnClick(func() { a.returnVoiceDevice(c) })
			if b.Hovered() {
				b.TextColor(ink)
			}
			if d.focus && !supported {
				b.Focus()
				d.focus = false
			}
			b.Children(func() { ui.Icon(c, icons["voice-chevron"]).Size(18, 18).Rotate(180) })
			ui.Text(c, "输入设备").FontSize(20).LineHeight(1.5).FontWeight(500).Grow(1).SingleLine()
		})
		ui.Scroll(c.Key("voice-device-scroll")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Margin(20, 0, 12, 0).Gap(8).Children(func() {
				ui.Text(c, "麦克风").FontSize(12).TextColor(muted)
				fontSize := float32(13)
				if width, _ := c.Size(); width <= 768 {
					fontSize = 16
				}
				selected := d.selected.ID
				label := d.selected.Label
				if selected == "" {
					label = "系统默认麦克风"
				}
				choices := append([]voiceInput{{Label: "系统默认麦克风"}}, d.inputs...)
				present := selected == ""
				for _, input := range d.inputs {
					if input.ID == selected {
						present = true
						label = input.Label
					}
				}
				if !present {
					label += "（不可用）"
				}
				sel := ui.SelectBaseOpen(c.Key("voice-input"), &selected, &d.open)
				sel.Trigger.Bind(&d.selector).Label("选择麦克风").FillWidth().MinWidth(0).Height(44).Padding(8).Radius(4).Background(ui.Hex("#1E1E24")).Border(1, alpha(ink, .3)).TextColor(ink).FocusRingColor(a.theme.AccentHover).Disabled(!supported)
				if d.focus && supported {
					sel.Trigger.Focus()
					d.focus = false
				}
				sel.Trigger.Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, label).FontSize(fontSize).Grow(1).MinWidth(0).SingleLine().Tooltip(label)
						ui.Icon(c, icons["voice-chevron"]).Size(12, 12).Rotate(90).Shrink(0)
					})
				})
				sel.Popup(func(panel ui.Element) {
					panel.Padding(4).Background(ui.Hex("#1E1E24")).TextColor(ink).Border(1, alpha(ink, .3)).Radius(4)
					for _, input := range choices {
						item := sel.Item(input.ID).Label(input.Label).MinHeight(44).Padding(8).Radius(3)
						if item.Highlighted() {
							item.Background(alpha(ink, .16))
						}
						item.Children(func() { ui.Text(c, input.Label).FontSize(fontSize).SingleLine() })
					}
				})
				sel.Trigger.OnChange(func() {
					for _, input := range choices {
						if input.ID == selected {
							a.selectVoiceInput(input)
							break
						}
					}
				})
				ui.Text(c, "更换设备后，您需要重新启用麦克风。").Wrap().FontSize(12).LineHeight(1.5).TextColor(muted)
				if !supported {
					ui.Text(c, "此平台尚未支持语音设备。").Wrap().FontSize(12).LineHeight(1.5).TextColor(muted)
				} else {
					status := ""
					if d.pending != nil {
						status = "正在读取输入设备…"
					} else if d.err != nil {
						status = "无法读取设备列表，请重试。"
					} else if !present {
						status = "所选麦克风不可用，请重新选择。"
					}
					if status != "" {
						ui.Text(c, status).Wrap().FontSize(12).LineHeight(1.5).TextColor(muted)
					}
					ui.ButtonBase(c.Key("refresh-voice-inputs")).Label("刷新输入设备").MinHeight(44).TextColor(muted).Disabled(d.pending != nil).OnClick(a.refreshVoiceInputs).Children(func() { ui.Text(c, "刷新设备").FontSize(12) })
				}
			})
		})
	})
}

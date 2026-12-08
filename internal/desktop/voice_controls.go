package desktop

import "github.com/egoist/mygo/ui"

func (a *desktop) toggleVoiceOutput() {
	if a.voiceVolume > 0 {
		a.voiceOutputRestore = a.voiceVolume
		a.setVoiceVolume(0)
	} else {
		restore := a.voiceOutputRestore
		if restore <= 0 {
			restore = 100
		}
		a.setVoiceVolume(restore)
	}
}

func (a *desktop) voiceOutputControls(c *ui.Context) {
	ui.Row(c.Key("voice-output-controls")).Height(44).Shrink(0).Margin(4, 8, 0, 8).Gap(8).AlignItems(ui.Center).Children(func() {
		icon, label := "voice-output", "静音输出"
		if a.voiceVolume == 0 {
			icon, label = "voice-output-off", "恢复收听"
		}
		b := a.voiceSmallKey(c, "voice-output-mute", label).Tooltip(label).OnClick(a.toggleVoiceOutput)
		if a.voiceVolume == 0 {
			b.TextColor(ui.Hex("#FAA61A"))
		}
		b.Children(func() { ui.Icon(c, icons[icon]).Size(18, 18) })
		ui.Text(c, "收听音量").FontSize(12).Grow(1).MinWidth(0).SingleLine().TextColor(ui.Hex("#9C9C9C"))
		ui.Row(c).Shrink(0).Children(func() {
			for _, spec := range []struct {
				key, label, text string
				delta            int
			}{{"down", "降低输出音量", "−", -10}, {"up", "提高输出音量", "+", 10}} {
				b := a.voiceSmallKey(c, spec.key, spec.label).OnClick(func() { a.setVoiceVolume(a.voiceVolume + spec.delta) })
				// Keep endpoint controls focusable so keyboard users can reverse.
				if a.voiceVolume == 0 && spec.delta < 0 || a.voiceVolume == 200 && spec.delta > 0 {
					b.TextColor(ui.Hex("#666666"))
				}
				b.Children(func() { ui.Text(c, spec.text).FontSize(18) })
			}
		})
	})
}

func (a *desktop) voiceSmallKey(c *ui.Context, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Label(label).Tooltip(label).Size(44, 44).Shrink(0).Center().Padding(0).Radius(a.radius(10)).Border(1, ui.RGBA(0, 0, 0, .5)).TextColor(ui.Hex("#D0D0D0")).Shadow(0, 2, 2, 0, ui.RGBA(0, 0, 0, .5)).Transition(hoverMotion(100))
	top, bottom := ui.Hex("#414141"), ui.Hex("#333333")
	if b.Hovered() {
		top, bottom = ui.Hex("#505050"), ui.Hex("#444444")
	}
	b.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: top, At: 0}, {Color: bottom, At: 1}}})
	if b.Pressed() && !c.Preferences().ReduceMotion {
		b.Translate(0, 1)
	}
	return b
}

func (a *desktop) voiceCallControls(c *ui.Context) {
	ui.Row(c.Key("voice-call-controls")).Height(84).Shrink(0).Padding(8, 16, 0, 16).Gap(16).Children(func() {
		mic, tip := "voice-mic-off", "开启麦克风"
		if a.voiceState.Microphone {
			mic, tip = "voice-mic", "关闭麦克风"
		}
		a.voiceKey(c, "voice-microphone", tip, "麦克风", mic, ui.Hex("#D0D0D0"), !a.voiceState.Joined || a.voiceState.Busy, &a.voiceMic, a.toggleMicrophone)
		icon, label, caption, color, action := "voice-call", "加入语音", "接通", ui.Hex("#62C995"), a.joinVoice
		if a.voiceState.Joined {
			icon, label, caption, color, action = "voice-hangup", "离开语音", "结束通话", ui.Hex("#F07878"), a.leaveVoice
		} else if a.voiceState.Busy {
			icon, label, caption, color, action = "voice-hangup", "取消连接", "取消连接", ui.Hex("#F07878"), a.leaveVoice
		}
		a.voiceKey(c, "voice-call", label, caption, icon, color, false, &a.voiceCall, action)
	})
}

func (a *desktop) voiceKey(c *ui.Context, key, label, caption, icon string, color ui.Color, disabled bool, handle *ui.Handle, action func()) {
	b := ui.ButtonBase(c.Key(key)).Bind(handle).Label(label).Tooltip(label).Grow(1).MinWidth(0).Height(76).Padding(4).Radius(a.radius(8)).Disabled(disabled).OnClick(action)
	if a.voiceControlFocus == key {
		b.Focus()
		a.voiceControlFocus = ""
	}
	b.Children(func() {
		ui.Column(c).Fill().Gap(6).Center().Children(func() {
			face := ui.Box(c).Size(48, 44).Shrink(0).Center().Radius(a.radius(15)).Border(1, ui.RGBA(0, 0, 0, .7)).TextColor(color).Shadow(0, 2, 3, 0, ui.RGBA(0, 0, 0, .65)).Transition(hoverMotion(100))
			top, bottom := ui.Hex("#414141"), ui.Hex("#333333")
			if b.Hovered() && !disabled {
				top, bottom = ui.Hex("#515151"), ui.Hex("#444444")
			}
			face.LinearGradient(ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{{Color: top, At: 0}, {Color: bottom, At: 1}}})
			if b.Pressed() && !disabled && !c.Preferences().ReduceMotion {
				face.Translate(0, 1)
			}
			face.Children(func() { ui.Icon(c, icons[icon]).Size(21, 21) })
			ui.Text(c, caption).FontSize(12).SingleLine().TextColor(ui.Hex("#9C9C9C"))
		})
	})
}

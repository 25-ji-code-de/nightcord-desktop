package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) joinVoice() {
	if !a.live || a.client == nil || !a.connected {
		a.voiceState.Message = "请先连接文字聊天，再加入语音。"
		return
	}
	if a.voiceState.Busy || a.voiceState.Joined {
		return
	}
	a.resetVoiceMemberVolumes()
	a.voiceState = voiceUpdate{Busy: true, Message: "正在加入语音会话…"}
	var client *voiceClient
	client = newVoiceClient(a.client, func(update voiceUpdate) {
		a.post(func() {
			if a.voice == client {
				if a.voiceJoined != update.Joined {
					if update.Joined {
						a.entryEffect("join")
					} else {
						a.entryEffect("quit")
					}
				}
				if !update.Joined {
					a.resetVoiceMemberVolumes()
				}
				a.voiceState = update
				a.voiceJoined = update.Joined
				a.voiceMuted = !update.Microphone
			}
		})
	})
	client.volume.Store(int32(a.voiceVolume))
	a.voice = client
	go client.run()
}
func (a *desktop) leaveVoice() {
	if a.voice != nil {
		a.voice.close()
		a.voice = nil
	}
	if a.voiceJoined {
		a.entryEffect("quit")
	}
	a.voiceJoined = false
	a.voiceMuted = true
	a.voiceSpeaking = false
	a.resetVoiceMemberVolumes()
	a.voiceState = voiceUpdate{Message: "已离开语音"}
}
func (a *desktop) toggleMicrophone() {
	if a.voice == nil || a.voiceState.Busy {
		return
	}
	a.voice.microphone(!a.voiceState.Microphone)
	a.voiceState.Busy = true
}
func (a *desktop) setVoiceVolume(value int) {
	a.voiceVolume = max(0, min(200, value))
	if a.voice != nil {
		a.voice.volume.Store(int32(a.voiceVolume))
	}
}
func (a *desktop) voiceDialog(c *ui.Context) {
	if !a.voiceOpen {
		return
	}
	if a.voiceState.Joined && !a.voiceUIJoined && a.voiceCall.Focused(c) {
		a.voiceControlFocus = "voice-microphone"
	}
	if !a.voiceState.Joined && a.voiceUIJoined && a.voiceMic.Focused(c) {
		a.voiceControlFocus = "voice-call"
	}
	if a.voiceScreen == "member" {
		if _, ok := a.selectedVoiceMember(); !ok {
			if !a.voiceState.Joined || a.voiceMemberSlider.Focused(c) || a.voiceMemberBack.Focused(c) {
				a.returnVoiceMember(c)
			} else {
				// A departure must not take focus from the fixed call/output keys.
				a.voiceMember, a.voiceScreen, a.voiceMemberFocus = "", "", ""
			}
		}
	}
	a.voiceUIJoined = a.voiceState.Joined
	a.dialog(c, "voice-dialog", &a.voiceOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Transparent)
		w, h := c.Size()
		top := chatHeaderHeight(c) + 8
		width := min(float32(344), w-24)
		right := float32(12)
		if a.panel == "chat" && a.voiceReturn == "header" {
			if anchor := a.voiceAnchor.Bounds(c); anchor.W > 0 {
				top = anchor.Y + anchor.H + 8
				left := max(float32(12), min(anchor.X+anchor.W-width, w-width-12))
				right = w - left - width
			}
		}
		height := min(float32(544), h-top-12)
		muted, ink := ui.Hex("#9C9C9C"), ui.Hex("#D0D0D0")
		panel.OnShortcut(0, ui.KeyEscape, func() {
			if a.voiceScreen == "member" {
				a.returnVoiceMember(c)
			} else if a.voiceScreen == "device" {
				a.voiceScreen = ""
				a.voiceSettings.Focus(c)
			} else {
				a.voiceOpen = false
			}
		})
		panel.Label("语音房间面板").Absolute().Right(right).Top(top).Width(width).Height(height).Padding(16).Radius(a.radius(20)).Background(ui.Hex("#1E1E24")).Border(1, ui.Hex("#333333")).Shadow(0, 12, 28, 0, ui.RGBA(0, 0, 0, .28)).TextColor(ink).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, ExitDuration: 150 * time.Millisecond, Enter: &ui.Motion{Y: -4, Opacity: 0}, Exit: &ui.Motion{Y: -4, Opacity: 0}}).Children(func() {
			ui.Scroll(c.Key("voice-panel-scroll")).Fill().Children(func() {
				ui.Column(c).Height(max(float32(418), height-34)).Shrink(0).Gap(8).Children(func() {
					ui.Row(c).Height(24).Shrink(0).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "房间语音").Font(`Consolas, "Liberation Mono", monospace`).FontSize(12).FontWeight(500).TextColor(muted).Grow(1)
						a.iconButton(c, "voice-close", "voice-collapse", "关闭语音面板", 44, 16).TextColor(muted).OnClick(func() { a.voiceOpen = false })
					})
					ui.Row(c).Height(16).Shrink(0).Margin(0, 2, 4, 2).Gap(16).AlignItems(ui.Center).Children(func() {
						for _, lamp := range []struct {
							label string
							on    bool
						}{{"LINE", a.voiceState.Joined}, {"MIC", a.voiceState.Microphone}} {
							color := ui.Hex("#0A0A0C")
							if lamp.on {
								color = ui.Hex("#FF5500")
							}
							if lamp.label == "LINE" && voiceNeedsAttention(a.voiceState) {
								color = ui.Hex("#FAA61A")
							}
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								light := ui.Box(c).Size(5, 5).Radius(3).Border(1, ui.RGBA(0, 0, 0, .5)).Background(color)
								if lamp.on || lamp.label == "LINE" && voiceNeedsAttention(a.voiceState) {
									light.Shadow(0, 0, 5, 0, alpha(color, .5))
								}
								ui.Text(c, lamp.label).Font(`Consolas, "Liberation Mono", monospace`).FontSize(10).TextColor(muted)
							})
						}
						ui.Spacer(c)
						ui.Text(c, "NIGHTCORD").Font(`Consolas, "Liberation Mono", monospace`).FontSize(10).TextColor(muted)
					})
					ui.Column(c).Grow(1).MinHeight(210).Padding(12, 12, 0, 12).Gap(0).Radius(a.radius(8)).Background(ui.Hex("#0A0A0C")).Border(1, ui.RGBA(0, 0, 0, .7)).Children(func() {
						if a.voiceScreen == "member" {
							a.voiceMemberView(c)
						} else {
							ui.Row(c).AlignItems(ui.Center).Children(func() {
								title := a.voiceRoomTitle()
								if a.voiceScreen == "device" {
									title = "设备与音量"
								}
								ui.Text(c, title).FontSize(20).LineHeight(1.5).FontWeight(500).Grow(1).SingleLine().MinWidth(0).Tooltip(title)
								if a.voiceState.Joined {
									ui.Textf(c, "%d 人", len(a.voiceState.Members)).FontSize(12).Shrink(0).TextColor(muted)
								}
							})
							status := voiceStatus(a.voiceState)
							statusColor := muted
							if voiceNeedsAttention(a.voiceState) {
								statusColor = ui.Hex("#FAA61A")
							}
							ui.Text(c, status).FontSize(12).LineHeight(1.5).Margin(4, 0, 8, 0).TextColor(statusColor)
							if a.voiceScreen == "device" {
								ui.Scroll(c.Key("voice-device-scroll")).Grow(1).MinHeight(0).Children(func() {
									ui.Text(c, "输入设备").FontSize(12).Margin(16, 0, 0, 0)
									ui.Text(c, "Windows 默认麦克风").FontSize(13)
									ui.Text(c, "在系统声音设置中切换输入与输出设备。").FontSize(12).TextColor(a.theme.TextMuted)
									ui.Row(c).Gap(10).Margin(20, 0).Children(func() {
										ui.Button(c, "−").Label("降低语音音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume - 10) })
										ui.Textf(c, "%d%%", a.voiceVolume).Grow(1).AlignSelf(ui.Center)
										ui.Button(c, "+").Label("提高语音音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume + 10) })
									})
								})
								ui.Button(c, "返回通话").Bind(&a.voiceBack).Height(44).Shrink(0).OnClick(func() { a.voiceScreen = ""; a.voiceSettings.Focus(c) })
							} else {
								ui.Scroll(c.Key("voice-members")).Label("语音成员列表").Grow(1).MinHeight(0).Children(func() {
									if len(a.voiceState.Members) == 0 {
										ui.Column(c).Padding(24, 0).Gap(16).AlignItems(ui.Center).Children(func() {
											ui.Icon(c, icons["voice-headphones"]).Size(28, 28).TextColor(alpha(a.theme.Text, .45))
											ui.Text(c, "接通后默认为“仅收听”模式").FontSize(13)
											ui.Text(c, "准备好后，请开启麦克风").FontSize(12).TextColor(muted)
										})
									}
									for _, member := range a.voiceState.Members {
										a.voiceMemberRow(c, member)
									}
								})
								settings := ui.ButtonBase(c.Key("voice-settings")).Label("设备与音量  ›").Bind(&a.voiceSettings).Height(44).Shrink(0).Margin(4, 0, 12, 0).Padding(6, 4).TextColor(muted).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#242424")).OnClick(func() { a.voiceScreen = "device"; a.voiceBack.Focus(c) })
								if settings.Hovered() {
									settings.TextColor(ink)
								}
								settings.Children(func() {
									ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
										ui.Icon(c, icons["voice-settings"]).Size(15, 15)
										ui.Text(c, "设备与音量").FontSize(12).Grow(1)
										ui.Icon(c, icons["voice-chevron"]).Size(14, 14)
									})
								})
							}
						}
						ui.Row(c).Height(30).Shrink(0).Gap(8).AlignItems(ui.Center).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#242424")).TextColor(muted).Children(func() {
							ui.Text(c, "通话").FontSize(12)
							ui.Text(c, voiceElapsed(a.voiceState, c.Now())).Label("本次通话时长").Font(`Consolas, "Liberation Mono", monospace`).FontSize(12).TextColor(ink)
							if a.voiceState.Joined {
								c.After(time.Second)
							}
							ui.Spacer(c)
							ui.Textf(c, "收听 %d%%", a.voiceVolume).FontSize(12)
						})
					})
					a.voiceOutputControls(c)
					a.voiceCallControls(c)
				})
			})
		})
	})
}

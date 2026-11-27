package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *desktop) joinVoice() {
	if !a.live || a.client == nil || !a.connected {
		a.voiceState.Message = "请先连接文字聊天，再加入语音。"
		return
	}
	if a.voiceState.Busy || a.voiceState.Joined {
		return
	}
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
	a.voiceVolume = max(0, min(100, value))
	if a.voice != nil {
		a.voice.volume.Store(int32(a.voiceVolume))
	}
}
func (a *desktop) voiceDialog(c *ui.Context) {
	if !a.voiceOpen {
		return
	}
	a.dialog(c, "voice-dialog", &a.voiceOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.Transparent)
		w, h := c.Size()
		panel.Label("语音房间面板").Absolute().Right(12).Top(a.mobileSize(56, 48)).Width(min(float32(344), w-24)).Height(min(float32(544), h-72)).Padding(16).Radius(a.radius(20)).Background(ui.Hex("#353640")).Border(1, ui.Hex("#51525D")).Shadow(0, 12, 28, 0, ui.RGBA(0, 0, 0, .28)).TextColor(ui.Hex("#E6E5DF")).Children(func() {
			ui.Column(c).Fill().Gap(12).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
					ui.Text(c, "NIGHTCORD").FontSize(12).FontWeight(600).Grow(1)
					ui.Text(c, "CONFERENCE TERMINAL").FontSize(8).TextColor(ui.Hex("#ADADB1"))
					a.iconButton(c, "voice-close", "close", "关闭语音面板", 28, 16).OnClick(func() { a.voiceOpen = false })
				})
				ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
					for _, lamp := range []struct {
						label string
						on    bool
					}{{"LINE", a.voiceState.Joined}, {"MIC", a.voiceState.Microphone}} {
						color := ui.Hex("#525258")
						if lamp.on {
							color = ui.Hex("#B2F7EF")
						}
						ui.Box(c).Size(5, 5).Radius(3).Background(color)
						ui.Text(c, lamp.label).FontSize(9).TextColor(ui.Hex("#B7B7BC"))
					}
					ui.Spacer(c)
					elapsed := "00:00"
					if a.voiceState.Joined {
						elapsed = fmt.Sprintf("%02d:%02d", int(time.Since(a.voiceState.JoinedAt).Minutes()), int(time.Since(a.voiceState.JoinedAt).Seconds())%60)
						c.AnimationFrame()
					}
					ui.Text(c, elapsed).Font("Consolas").FontSize(12)
				})
				ui.Column(c).Grow(1).MinHeight(0).Padding(12).Gap(8).Radius(a.radius(8)).Background(ui.Hex("#20212A")).Border(1, ui.Hex("#171820")).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						title := "聊天"
						if a.voiceScreen == "device" {
							title = "设备与音量"
						}
						ui.Text(c, title).FontSize(20).Grow(1)
						if a.voiceState.Joined {
							ui.Textf(c, "%d / 8", len(a.voiceState.Members)).FontSize(11)
						}
					})
					status := a.voiceState.Message
					if status == "" {
						status = "尚未加入语音"
					}
					ui.Text(c, status).FontSize(11).TextColor(ui.Hex("#B6B6BC"))
					if a.voiceScreen == "device" {
						ui.Text(c, "输入设备").FontSize(12).Margin(16, 0, 0, 0)
						ui.Text(c, "Windows 默认麦克风").FontSize(13)
						ui.Text(c, "在系统声音设置中切换输入与输出设备。").FontSize(11).TextColor(a.theme.TextMuted)
						ui.Row(c).Gap(10).Margin(20, 0).Children(func() {
							ui.Button(c, "−").Label("降低语音音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume - 10) })
							ui.Textf(c, "%d%%", a.voiceVolume).Grow(1).AlignSelf(ui.Center)
							ui.Button(c, "+").Label("提高语音音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume + 10) })
						})
						ui.Spacer(c)
						ui.Button(c, "返回通话").OnClick(func() { a.voiceScreen = "" })
					} else {
						ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
							if len(a.voiceState.Members) == 0 {
								ui.Column(c).Padding(24, 0).Gap(16).AlignItems(ui.Center).Children(func() {
									ui.Icon(c, icons["speaker"]).Size(36, 36).TextColor(ui.Hex("#909198"))
									ui.Text(c, "与房间成员一起通话").FontSize(13)
									ui.Text(c, "加入后默认关闭麦克风").FontSize(11).TextColor(a.theme.TextMuted)
								})
							}
							for _, member := range a.voiceState.Members {
								ui.Row(c.Key(member.MemberID)).MinHeight(44).Padding(4).Gap(8).AlignItems(ui.Center).Children(func() {
									a.avatar(c, memberFor(member.User), 28)
									ui.Column(c).Grow(1).Children(func() {
										ui.Text(c, member.User.Name).FontSize(13)
										label := "麦克风已关闭"
										if member.Microphone {
											label = "麦克风已开启"
										}
										ui.Text(c, label).FontSize(11).TextColor(a.theme.TextMuted)
									})
									icon := "mic-off"
									if member.Microphone {
										icon = "mic"
									}
									ui.Icon(c, icons[icon]).Size(14, 14)
								})
							}
						})
						ui.Button(c, "设备与音量  ›").Height(44).FontSize(12).Background(ui.Transparent).Border(0, ui.Transparent).OnClick(func() { a.voiceScreen = "device" })
					}
				})
				ui.Row(c).Gap(8).Children(func() {
					if !a.voiceState.Joined {
						ui.PrimaryButton(c, "加入语音").Grow(1).Height(44).Disabled(a.voiceState.Busy).OnClick(a.joinVoice)
					} else {
						label := "开启麦克风"
						if a.voiceState.Microphone {
							label = "关闭麦克风"
						}
						ui.Button(c, label).Grow(1).Height(44).Disabled(a.voiceState.Busy).OnClick(a.toggleMicrophone)
						ui.Button(c, "离开语音").Height(44).TextColor(ui.Hex("#F3A4A1")).OnClick(a.leaveVoice)
					}
				})
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Button(c, "−").Size(36, 32).Label("降低输出音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume - 10) })
					ui.Button(c, fmt.Sprintf("输出 %d%%", a.voiceVolume)).Label("静音输出").Grow(1).Height(32).FontSize(11).OnClick(func() {
						if a.voiceVolume == 0 {
							a.setVoiceVolume(100)
						} else {
							a.setVoiceVolume(0)
						}
					})
					ui.Button(c, "+").Size(36, 32).Label("提高输出音量").OnClick(func() { a.setVoiceVolume(a.voiceVolume + 10) })
				})
			})
		})
	})
}

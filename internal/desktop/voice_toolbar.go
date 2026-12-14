package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

type voicePanelState struct {
	voice                                             *voiceClient
	voiceState                                        voiceUpdate
	voiceVolume                                       int
	voiceOpen, voiceJoined, voiceMuted, voiceSpeaking bool
	voiceReturn                                       string
	voiceWasOpen, voiceRestore                        bool
	voiceAnchor, voiceSettings, voiceBack             ui.Handle
	voiceCall, voiceMic                               ui.Handle
	voiceUIJoined                                     bool
	voiceControlFocus                                 string
	voiceOutputRestore                                int
	voiceScreen                                       string
	voiceDevices                                      voiceDeviceState
	voiceMember                                       string
	voiceMemberFocus                                  string
	voiceMemberVolumes                                map[string]int
	voiceMemberSlider                                 ui.Handle
	voiceMemberBack                                   ui.Handle
}

func voiceNeedsAttention(state voiceUpdate) bool {
	switch state.Message {
	case "", "已加入 · 麦克风已关闭", "麦克风已开启", "正在启用麦克风…", "正在加入语音会话…", "已离开语音", "语音会话已结束":
		return false
	default:
		return true
	}
}

func voiceToolbarLabel(state voiceUpdate) string {
	switch {
	case voiceNeedsAttention(state):
		return "需要操作"
	case state.Busy:
		return "接通中"
	case state.Joined && state.Microphone:
		return "语音会话中"
	case state.Joined:
		return "仅收听模式"
	default:
		return "语音"
	}
}

func (a *desktop) voiceTrigger(c *ui.Context, button ui.Element, key string) {
	button.OnClick(func() {
		a.voiceOpen = true
		a.voiceScreen, a.voiceMember, a.voiceMemberFocus = "", "", ""
		a.voiceReturn, a.voiceRestore = key, false
	})
	if a.voiceRestore && a.voiceReturn == key {
		button.Focus()
		a.voiceReturn, a.voiceRestore = "", false
	}
}

func (a *desktop) voiceToolbar(c *ui.Context) {
	state := a.voiceState
	if !a.live && !state.Joined && !state.Busy && !voiceNeedsAttention(state) {
		return
	}
	w, _ := c.Size()
	ui.Row(c.Key("voice-toolbar")).Label("房间语音工具栏").Shrink(0).AlignItems(ui.Center).Children(func() {
		label := voiceToolbarLabel(state)
		tip := "打开房间语音面板"
		if state.Joined {
			tip = fmt.Sprintf("房间语音，%d 人，%s", len(state.Members), label)
		}
		if voiceNeedsAttention(state) {
			tip = "语音需要操作：" + state.Message
		}
		button := ui.ButtonBase(c.Key("voice-toggle")).Bind(&a.voiceAnchor).Label("打开房间语音面板").Tooltip(tip).MinWidth(44).Height(44).Padding(0, 8).Radius(a.radius(8)).FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).Transition(hoverMotion(150))
		color := a.theme.TextMuted
		if button.Hovered() || a.voiceOpen {
			color = a.theme.Text
		}
		if state.Joined {
			color = a.theme.AccentHover
		}
		if voiceNeedsAttention(state) {
			color = ui.Hex("#FAA61A")
		}
		button.TextColor(color)
		a.voiceTrigger(c, button, "header")
		button.Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["voice-headphones"]).Size(18, 18).Shrink(0)
				// Keep both voice and native window controls reachable at 320px.
				if w > 480 {
					ui.Text(c, label).FontSize(13).SingleLine()
				}
				if state.Joined {
					ui.Textf(c, "%d", len(state.Members)).Font(`Consolas, "Liberation Mono", monospace`).FontSize(12)
				}
				if state.Joined || voiceNeedsAttention(state) {
					ui.Box(c).Size(5, 5).Radius(2.5).Background(color)
				}
			})
		})
		if state.Joined {
			icon, tip := "voice-mic-off", "取消静音麦克风"
			if state.Microphone {
				icon, tip = "voice-mic", "静音麦克风"
			}
			ui.Box(c).Width(1).Height(16).Margin(0, 2).Background(alpha(a.theme.TextMuted, .2))
			b := a.iconButton(c, "voice-quick-mic", icon, "快捷麦克风", 44, 18).Tooltip(tip).Radius(a.radius(8)).Disabled(state.Busy).FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).OnClick(a.toggleMicrophone)
			if state.Microphone {
				b.TextColor(a.theme.AccentHover)
			}
		}
	})
}

func (a *desktop) voiceRoomTitle() string {
	switch a.roomName {
	case "", "nightcord-default":
		return "聊天"
	case "nightcord-test":
		return "测试房间"
	default:
		if len(a.roomName) == 64 {
			return "私人房间"
		}
		return a.roomName
	}
}

func voiceStatus(state voiceUpdate) string {
	if voiceNeedsAttention(state) {
		return state.Message
	}
	if state.Busy {
		return "正在接通……"
	}
	if state.Joined {
		if state.Microphone {
			return "已接通 · 麦克风已开启"
		}
		return "已接通 · 麦克风已静音"
	}
	return "等待接入"
}

func voiceElapsed(state voiceUpdate, now time.Time) string {
	if !state.Joined || state.JoinedAt.IsZero() {
		return "--:--"
	}
	seconds := max(0, int(now.Sub(state.JoinedAt).Seconds()))
	if seconds >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
	}
	return fmt.Sprintf("%02d:%02d", seconds/60, seconds%60)
}

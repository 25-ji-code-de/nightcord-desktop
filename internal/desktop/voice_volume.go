package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (v *voiceClient) playbackVolume(id string) float64 {
	member := 100
	if value, ok := v.memberVolumes.Load(id); ok {
		member = value.(int)
	}
	return float64(v.volume.Load()) * float64(member) / 10000
}

// Saturate before narrowing: the web output gain allows up to 200%.
func scaleVoicePCM(dst, src []int16, gain float64) {
	if math.IsNaN(gain) {
		gain = 0
	}
	gain = max(0, min(2, gain))
	for i := range min(len(dst), len(src)) {
		dst[i] = int16(max(-32768, min(32767, float64(src[i])*gain)))
	}
}

func (a *desktop) resetVoiceMemberVolumes() {
	a.voiceMemberVolumes = nil
}

func (a *desktop) selectedVoiceMember() (voiceMember, bool) {
	if a.voiceState.Joined && a.voiceMember != "" && a.voiceMember != a.voiceState.SelfID {
		for _, member := range a.voiceState.Members {
			if member.MemberID == a.voiceMember {
				return member, true
			}
		}
	}
	return voiceMember{}, false
}

func (a *desktop) setVoiceMemberVolume(id string, value int) {
	member, ok := a.selectedVoiceMember()
	if !ok || member.MemberID != id || a.voiceScreen != "member" {
		return
	}
	value = max(0, min(100, value))
	if a.voiceMemberVolumes == nil {
		a.voiceMemberVolumes = map[string]int{}
	}
	a.voiceMemberVolumes[id] = value
	if a.voice != nil && a.voice.ctx.Err() == nil {
		a.voice.memberVolumes.Store(id, value)
	}
}

func (a *desktop) returnVoiceMember(c *ui.Context) {
	_, present := a.selectedVoiceMember()
	if present {
		a.voiceMemberFocus = a.voiceMember
	} else {
		a.voiceMemberFocus = ""
		if !a.voiceState.Joined {
			a.voiceControlFocus = "voice-call"
		} else {
			a.voiceSettings.Focus(c)
		}
	}
	a.voiceMember, a.voiceScreen = "", ""
}

func (a *desktop) voiceMemberView(c *ui.Context) {
	member, ok := a.selectedVoiceMember()
	if !ok {
		return
	}
	muted, ink := ui.Hex("#9C9C9C"), ui.Hex("#D0D0D0")
	ui.Column(c.Key("voice-member-view")).Grow(1).MinHeight(0).Transition(ui.ElementTransition{Duration: 150 * time.Millisecond, Enter: &ui.Motion{Opacity: 0}}).Children(func() {
		ui.Row(c).Height(30).Shrink(0).AlignItems(ui.Center).Children(func() {
			b := ui.ButtonBase(c.Key("voice-member-back")).Bind(&a.voiceMemberBack).Label("返回通话").Size(44, 44).Margin(0, 0, 0, -12).Padding(0).Shrink(0).Center().TextColor(muted).FocusRingColor(a.theme.AccentHover).OnClick(func() { a.returnVoiceMember(c) })
			if b.Hovered() {
				b.TextColor(ink)
			}
			b.Children(func() { ui.Icon(c, icons["voice-chevron"]).Size(18, 18).Rotate(180) })
			ui.Text(c, member.User.Name).FontSize(20).LineHeight(1.5).FontWeight(500).Grow(1).MinWidth(0).SingleLine().Tooltip(member.User.Name)
		})
		statusInk := muted
		if voiceNeedsAttention(a.voiceState) {
			statusInk = ui.Hex("#FAA61A")
		}
		ui.Text(c, voiceStatus(a.voiceState)).FontSize(12).LineHeight(1.5).TextColor(statusInk).Margin(4, 0, 8, 0).Shrink(0)
		ui.Scroll(c.Key("voice-member-volume-scroll")).Grow(1).MinHeight(0).Children(func() {
			value := 100
			if stored, ok := a.voiceMemberVolumes[member.MemberID]; ok {
				value = stored
			}
			ui.Row(c).Margin(24, 0, 8, 0).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "收听音量").FontSize(12).TextColor(muted).Grow(1)
				ui.Textf(c, "%d%%", value).Label("成员收听音量读数").FontSize(13)
			})
			level := float64(value)
			client := a.voice
			slider := ui.SliderBase(c.Key(member.MemberID), &level, 0, 100).Bind(&a.voiceMemberSlider).Label(member.User.Name+" 的收听音量").Step(5).FillWidth().Height(44).Padding(0, 6).FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).OnChange(func() {
				if a.voice == client {
					a.setVoiceMemberVolume(member.MemberID, int(level))
				}
			})
			if a.voiceMemberFocus == "slider" {
				slider.Focus()
				a.voiceMemberFocus = ""
			}
			slider.Draw(func(p *ui.Painter, r ui.Rect) {
				at := float32(level / 100)
				if c.Direction() == ui.RightToLeft {
					at = 1 - at
				}
				x, y := r.X+6+(r.W-12)*at, r.Y+r.H/2
				p.Fill(ui.Rect{X: r.X, Y: y - 1.5, W: r.W, H: 3}, alpha(ink, .16), 2)
				fill := ui.Rect{X: r.X, Y: y - 1.5, W: x - r.X, H: 3}
				if c.Direction() == ui.RightToLeft {
					fill.X, fill.W = x, r.X+r.W-x
				}
				p.Fill(fill, alpha(ink, .8), 2)
				p.Fill(ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}, ink, 6)
			})
			ui.Text(c, "仅调节您听到该成员时的音量。").Wrap().FontSize(12).LineHeight(1.5).TextColor(muted).Margin(6, 0)
		})
	})
}

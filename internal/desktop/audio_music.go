package desktop

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) musicCard(c *ui.Context, p sekaiPart, v audioCardView) {
	width, _ := c.Size()
	compact := width <= 600
	if v.local.positionAt.IsZero() || v.local.position != v.state.position {
		v.local.position, v.local.positionAt = v.state.position, c.Now()
	}
	position := v.state.position
	if v.state.playing {
		position += min(200*time.Millisecond, max(time.Duration(0), c.Now().Sub(v.local.positionAt)))
	}
	frame := ui.Row(c).Label("音乐播放器 "+v.title).FillWidth().MinWidth(0).MinHeight(122).Radius(a.radius(6)).Background(ui.Hex("#1E1E24")).Border(1, ui.Hex("#333333")).Shadow(0, 4, 6, 0, ui.RGBA(0, 0, 0, .1)).Clip().Font(referenceMono())
	if compact {
		frame.Wrap()
	}
	frame.Children(func() {
		faderWidth := float32(49)
		screenHeight := float32(120)
		if compact {
			faderWidth = 36
			screenHeight = 96
		}
		ui.Box(c).Width(faderWidth).Height(screenHeight).Shrink(0).Background(ui.Hex("#232329")).BorderWidth(0, 1, 0, 0).BorderColor(ui.Hex("#333333")).Center().Children(func() {
			ui.Box(c).Absolute().Left(8).Top(13).Bottom(13).Width(8).Draw(func(painter *ui.Painter, r ui.Rect) {
				for i := 0; i < 5; i++ {
					w := float32(4)
					color := ui.Hex("#444444")
					if i%2 == 0 {
						w = 8
						color = ui.Hex("#666666")
					}
					painter.Fill(ui.Rect{X: r.X, Y: r.Y + r.H*float32(i)/4, W: w, H: 1}, color, 0)
				}
			})
			slider := ui.SliderBase(c.Key("audio-volume"), &v.local.volume, 0, 1).Vertical().Label("音频音量 "+v.title).Tooltip("音量").Size(28, 82).Padding(6, 0).FocusRingColor(ui.Hex("#D1C1F2")).OnChange(func() {
				if v.active {
					v.playback.volume(v.local.volume)
				}
			})
			audioSliderKeys(slider, func(delta float64) {
				v.local.volume = audioVolume(v.local.volume + delta)
				if v.active {
					v.playback.volume(v.local.volume)
				}
			})
			slider.Draw(func(painter *ui.Painter, r ui.Rect) {
				y := r.Y + 6 + (r.H-12)*float32(1-v.local.volume)
				painter.Fill(ui.Rect{X: r.X + r.W/2 - 2, Y: r.Y + 6, W: 4, H: r.H - 12}, ui.Hex("#111111"), 2)
				painter.Fill(ui.Rect{X: r.X + r.W/2 - 12, Y: y - 6, W: 24, H: 12}, ui.Hex("#888888"), 1)
				painter.Fill(ui.Rect{X: r.X + r.W/2 - 12, Y: y, W: 24, H: 1}, ui.Hex("#222222"), 0)
			})
		})
		ui.Column(c).Grow(1).Basis(0).MinWidth(0).Height(screenHeight).Background(ui.Hex("#0A0A0C")).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Height(21).Padding(0, 8).Gap(8).BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex("#222222")).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
					led := ui.Hex("#333333")
					if v.state.playing {
						led = ui.Hex("#FF5500")
					}
					ui.Box(c).Size(6, 6).Radius(3).Background(led)
					ui.Text(c, "STEREO").FontSize(9).LetterSpacing(1).TextColor(ui.Hex("#96969A"))
				})
				ui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, v.title).Tooltip(v.title).FontSize(11).FontWeight(600).TextColor(ui.Hex("#EEEEEE")).SingleLine().MinWidth(0).Shrink(1)
					if p.desc["artist"] != "" {
						ui.Text(c, "- "+p.desc["artist"]).Tooltip(p.desc["artist"]).FontSize(9).TextColor(ui.RGBA(150, 150, 154, .7)).SingleLine().MinWidth(0).Shrink(2)
					}
				})
				ui.Text(c, v.timeLabel()).Label("音频时间 " + v.title).FontSize(11).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, .5)).SingleLine().Shrink(0)
			})
			area := ui.Box(c).Label("音乐磁带 " + v.title).FillWidth().Grow(1).MinHeight(0).Clip().Center()
			area.Children(func() {
				ui.Row(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Gap(40).Opacity(.2).Children(func() {
					for i := 0; i < 2; i++ {
						reel := ui.Box(c.Key(i)).Size(56, 56).Shrink(0).Radius(28).Border(4, ui.Hex("#444444"))
						if !c.Preferences().ReduceMotion {
							reel.Rotate(float32(math.Mod(float64(position)/float64(4*time.Second)*360, 360)))
							if v.state.playing {
								c.After(time.Second / 20)
							}
						}
						reel.Children(func() {
							ui.Box(c).Absolute().Top(24).Left(0).Right(0).Height(2).Background(ui.Hex("#444444"))
							ui.Box(c).Absolute().Top(0).Bottom(0).Left(23).Width(2).Background(ui.Hex("#444444"))
						})
					}
				})
				ui.Row(c).Label("音乐频谱 " + v.title).Gap(2).Height(30).AlignItems(ui.End).Children(func() {
					for i := 0; i < 32; i++ {
						height := float32(3 + (i * 7 % 5))
						color := ui.Hex("#333333")
						if v.state.visual.valid && !c.Preferences().ReduceMotion {
							// main retains each bar's initial scaleY while changing
							// its CSS height. Preserve that small display range.
							height *= max(float32(.02), v.state.visual.bars[i])
						}
						if v.state.playing {
							color = a.theme.Text
						}
						ui.Box(c).Width(3).Height(height).Background(color)
					}
				})
			})
			a.audioProgress(c, v, true)
		})
		transport := ui.Column(c).Width(63).Height(screenHeight).Padding(6).Gap(4).Background(ui.Hex("#232329")).BorderWidth(0, 0, 0, 1).BorderColor(ui.Hex("#333333"))
		if compact {
			transport.Row().FillWidth().Height(56).BorderWidth(1, 0, 0, 0)
		}
		transport.Children(func() {
			toggle := a.audioToggle(c, v, true)
			if compact {
				toggle.MinWidth(0).Basis(0).MinHeight(44)
			}
			for _, item := range []struct {
				label, icon string
				action      func()
			}{
				{"停止音频 " + v.title, "audio-stop", v.stop},
				{"音频快退 5 秒 " + v.title, "audio-rw", func() { v.seek(-5 * time.Second) }},
				{"音频快进 10 秒 " + v.title, "audio-ff", func() { v.seek(10 * time.Second) }},
			} {
				button := ui.ButtonBase(c.Key(item.icon)).Label(item.label).Tooltip(item.label).FillWidth().MinHeight(24).Grow(1).Radius(2).Background(ui.Hex("#333333")).TextColor(ui.Hex("#888888")).Disabled(!v.active || v.state.loading || v.state.opening).OnClick(item.action).Transition(hoverMotion(100)).FocusRingColor(ui.Hex("#D1C1F2"))
				if compact {
					button.MinWidth(0).Basis(0).MinHeight(44)
				}
				if item.icon != "audio-stop" && v.state.duration <= 0 {
					button.Disabled(true)
				}
				if button.Hovered() {
					button.Background(ui.Hex("#444444")).TextColor(ui.Hex("#FFFFFF"))
				}
				if button.Pressed() {
					button.Background(ui.Hex("#FF5500")).TextColor(ui.Hex("#000000"))
				}
				button.Children(func() { ui.Icon(c, icons[item.icon]).Size(14, 14) })
			}
		})
	})
}

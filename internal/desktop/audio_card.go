package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func audioTime(d time.Duration) string {
	seconds := int64(max(time.Duration(0), d) / time.Second)
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}
func audioDurationHint(value string) time.Duration {
	n, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n > 24*3600 {
		return 0
	}
	return time.Duration(n * float64(time.Second))
}

func audioPartDuration(p sekaiPart) time.Duration {
	value := p.desc["duration"]
	// Legacy audio/music tokens carry a display time; Files v2 carries seconds.
	if strings.HasPrefix(p.raw, "[") && strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		if len(parts) != 2 {
			return 0
		}
		minutes, e1 := strconv.Atoi(parts[0])
		seconds, e2 := strconv.Atoi(parts[1])
		if e1 != nil || e2 != nil || minutes < 0 || minutes > 1440 || seconds < 0 || seconds >= 60 {
			return 0
		}
		return audioDurationHint(strconv.Itoa(minutes*60 + seconds))
	}
	return audioDurationHint(value)
}

type audioCardFocus struct {
	toggle     ui.Handle
	restore    bool
	volume     float64
	position   time.Duration
	positionAt time.Time
}

type audioCardView struct {
	title, source            string
	state                    audioSnapshot
	active, supported, music bool
	duration                 time.Duration
	playback                 *attachmentAudio
	local                    *audioCardFocus
	toggle                   func()
	stop                     func()
}

func (v audioCardView) label() string {
	switch {
	case !v.active:
		return "播放"
	case v.state.loading || v.state.opening:
		return "取消"
	case v.state.problem != "":
		return "重试"
	case v.state.playing:
		return "暂停"
	case v.state.ended:
		return "重播"
	default:
		return "继续"
	}
}
func (v audioCardView) timeLabel() string {
	total := "0:00"
	if v.music {
		total = "-:--"
	}
	if v.duration > 0 {
		total = audioTime(v.duration)
	}
	return audioTime(v.state.position) + " / " + total
}
func (v audioCardView) seek(delta time.Duration) {
	if v.active && v.state.duration > 0 {
		v.playback.action("seek", max(time.Duration(0), min(v.state.duration, v.state.position+delta)))
	}
}

// Mouse dragging stays continuous; main uses 5% arrows and 10% page keys.
// SliderBase.Step would also quantize mouse input, unlike the web control.
func audioSliderKeys(slider ui.Element, adjust func(float64)) {
	for _, item := range []struct {
		key   ui.Key
		delta float64
	}{
		{ui.KeyLeft, -.05}, {ui.KeyDown, -.05}, {ui.KeyRight, .05}, {ui.KeyUp, .05}, {ui.KeyPageUp, .1}, {ui.KeyPageDown, -.1},
	} {
		slider.OnShortcut(0, item.key, func() { adjust(item.delta) })
	}
}

func (a *desktop) audioCard(c *ui.Context, p sekaiPart, source, name string) {
	title := p.desc["title"]
	music := title != ""
	if title == "" {
		title = name
	}
	card := ui.Column(c).Label("音频附件 " + title).AlignSelf(ui.Start).MinWidth(0).MaxWidthPercent(100)
	local := ui.Local(card, "audio-controls", func() audioCardFocus {
		volume := float64(1)
		if music {
			volume = .8
		}
		return audioCardFocus{volume: volume}
	})
	owner := card.ID()
	card.OnUnmount(func() {
		if a.attachmentAudio != nil && a.attachmentAudio.owner == owner {
			a.clearAttachmentAudio()
		}
	})
	playback := a.attachmentAudio
	if playback != nil && playback.owner == owner && playback.source != source {
		a.clearAttachmentAudio()
		playback = nil
	}
	active := playback != nil && playback.owner == owner
	if active && card.Bounds().W > 0 && !card.InView() {
		a.clearAttachmentAudio()
		active = false
	}
	state := audioSnapshot{}
	if active {
		state = playback.state
	}
	duration := state.duration
	if duration == 0 {
		duration = audioPartDuration(p)
	}
	v := audioCardView{title: title, source: source, state: state, active: active, supported: attachmentAudioSupported() || a.audioDeviceFactory != nil, music: music, duration: duration, playback: playback, local: local}
	scope := a.messageScope
	v.toggle = func() {
		if !scope.valid(a) {
			return
		}
		switch {
		case !active || state.problem != "":
			a.startScopedAttachmentAudio(source, owner, local.volume, scope)
		case state.loading || state.opening:
			a.clearAttachmentAudio()
		case state.playing:
			playback.action("pause", 0)
		default:
			playback.action("play", 0)
		}
		local.restore = true
	}
	v.stop = func() { a.clearAttachmentAudio(); local.restore = true }
	card.ContextMenu(func(menu *ui.Menu) {
		if menu.Item("打开原文件").Chosen() {
			a.openLink(c, source)
		}
		if menu.Item("复制音频链接 " + title).Chosen() {
			c.Services().WriteClipboard(source)
			c.Toast("已复制音频链接")
		}
		if active && menu.Item("停止音频 "+title).Chosen() {
			v.stop()
		}
	})
	width, _ := c.Size()
	margin := float32(3)
	if width <= 600 {
		margin = 2
	}
	if music {
		card.Width(402).Margin(margin+4, 0)
		if width <= 600 {
			card.FillWidth()
		}
	} else {
		timeWidth, _ := c.MeasureText(0, ui.Span{Text: v.timeLabel(), Font: referenceMono(), Size: 11, Weight: 500})
		card.Width(max(float32(322), min(float32(442), 290+timeWidth))).Margin(margin, 0)
	}
	card.Children(func() {
		if music {
			a.musicCard(c, p, v)
		} else {
			a.simpleAudioCard(c, v)
		}
		if state.loading || state.opening || state.problem != "" || !v.supported {
			text := state.problem
			switch {
			case state.loading:
				text = "正在下载音频…"
				if state.received > 0 {
					text = fmt.Sprintf("正在下载 · %.1f MB", float64(state.received)/(1<<20))
				}
			case state.opening:
				text = "正在连接音频设备…"
			case !v.supported:
				text = "当前平台不支持音频播放"
			}
			ui.Row(c).FillWidth().MinWidth(0).Gap(8).Padding(5, 0).Children(func() {
				ui.Text(c, text).Label("音频状态 " + title).FontSize(11).TextColor(a.theme.TextMuted).Wrap().Grow(1).MinWidth(0)
				a.webLink(c, "打开原文件", source).FontSize(11).Shrink(0)
			})
		}
	})
}

func (a *desktop) audioToggle(c *ui.Context, v audioCardView, music bool) ui.Element {
	b := ui.ButtonBase(c.Key("audio-toggle")).Bind(&v.local.toggle).Label(v.label() + "音频 " + v.title).Tooltip(v.label() + "音频").Disabled(!v.supported).OnClick(v.toggle).Padding(0).FocusRingColor(ui.Hex("#D1C1F2")).Transition(hoverMotion(100))
	if v.local.restore {
		v.local.restore = false
		v.local.toggle.Focus(c)
	}
	icon := "audio-play"
	if v.state.playing {
		icon = "audio-pause"
	} else if v.state.loading || v.state.opening {
		icon = "audio-stop"
	}
	if music {
		b.MinHeight(24).Grow(1).FillWidth().Radius(2).Background(ui.Hex("#333333")).TextColor(ui.Hex("#888888"))
		if v.state.playing {
			b.Background(ui.Hex("#FF5500")).TextColor(ui.Hex("#000000"))
		} else if b.Hovered() {
			b.Background(ui.Hex("#444444")).TextColor(ui.Hex("#FFFFFF"))
		}
		b.Children(func() { ui.Icon(c, icons[icon]).Size(14, 14) })
	} else {
		b.Width(52).FillHeight().Shrink(0).Radius(8, 0, 0, 8).BorderWidth(0, 1, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .05)).Gradient(ui.RGBA(255, 255, 255, .03), ui.Transparent, 180).TextColor(ui.Hex("#BBBBBB"))
		if v.state.playing {
			b.TextColor(ui.Hex("#A78BFA"))
		} else if b.Hovered() {
			b.TextColor(ui.Hex("#FFFFFF")).Background(ui.RGBA(255, 255, 255, .05))
		}
		b.Children(func() {
			ui.Column(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons[icon]).Size(16, 16)
				color := ui.RGBA(255, 255, 255, .2)
				if v.state.playing {
					color = ui.Hex("#FF5500")
				}
				indicator := ui.Box(c).Size(4, 4).Radius(2).Background(color)
				if v.state.playing && v.state.visual.valid && !c.Preferences().ReduceMotion {
					rms := v.state.visual.rms
					if rms > .005 {
						scale := min(float32(1.5), 1+rms*1.5)
						indicator.Scale(scale, scale).Opacity(min(float32(1), .6+rms*2)).Shadow(0, 0, 2+rms*15, 0, color)
					}
				}
			})
		})
	}
	return b
}

func (a *desktop) simpleAudioCard(c *ui.Context, v audioCardView) {
	frame := ui.Row(c).FillWidth().Height(54).Radius(a.radius(8)).Background(ui.Hex("#2F273F")).Border(1, ui.RGBA(255, 255, 255, .08)).Shadow(0, 2, 4, 0, ui.RGBA(0, 0, 0, .1)).Clip().Transition(hoverMotion(200))
	if v.state.playing {
		frame.Background(ui.Hex("#352E46")).BorderColor(ui.RGBA(167, 139, 250, .5))
	} else if frame.Hovered() {
		frame.BorderColor(ui.RGBA(167, 139, 250, .3))
	}
	lift := float32(0)
	if frame.Hovered() && !c.Preferences().ReduceMotion {
		lift = -1
	}
	frame.Translate(0, frame.Animate("lift", lift, 200*time.Millisecond))
	frame.Children(func() {
		a.audioToggle(c, v, false)
		ui.Column(c).Grow(1).MinWidth(0).FillHeight().Padding(0, 14).Justify(ui.Center).Children(func() {
			ui.Row(c).FillWidth().MinWidth(0).Height(14).Margin(0, 0, 6, 0).AlignItems(ui.End).Children(func() {
				ui.Box(c).Grow(1).MinWidth(0).Height(20).Margin(0, 8, 0, 0).Label("音频波形 " + v.title).Draw(func(painter *ui.Painter, r ui.Rect) {
					drawAudioWave(painter, r, v.state.visual, v.state.playing && !c.Preferences().ReduceMotion)
				})
				ui.Text(c, v.timeLabel()).Label("音频时间 " + v.title).Font(referenceMono()).FontSize(11).FontWeight(500).TextColor(ui.RGBA(255, 255, 255, .5)).SingleLine().Shrink(0)
			})
			a.audioProgress(c, v, false)
		})
	})
}

func (a *desktop) audioProgress(c *ui.Context, v audioCardView, music bool) {
	ratio := float64(0)
	if v.state.duration > 0 {
		ratio = float64(v.state.position) / float64(v.state.duration)
	}
	s := ui.SliderBase(c.Key("audio-progress"), &ratio, 0, 1).Label("音频进度 " + v.title).Tooltip("拖动或使用方向键调整播放位置").FillWidth().MinWidth(0).Height(12).FocusRing(true).FocusRingColor(ui.Hex("#D1C1F2")).Disabled(!v.active || v.state.duration <= 0).OnChange(func() {
		if v.active && v.state.duration > 0 {
			v.playback.action("seek", time.Duration(ratio*float64(v.state.duration)))
		}
	})
	if music {
		s.Height(17).Background(ui.Hex("#151515")).BorderWidth(1, 0, 0, 0).BorderColor(ui.Hex("#222222"))
	}
	audioSliderKeys(s, func(delta float64) {
		if v.active && v.state.duration > 0 {
			v.playback.action("seek", time.Duration(max(float64(0), min(float64(1), ratio+delta))*float64(v.state.duration)))
		}
	})
	hover := s.Hovered()
	s.Draw(func(painter *ui.Painter, r ui.Rect) {
		if music {
			painter.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(ratio), H: r.H}, ui.RGBA(255, 255, 255, .05), 0)
			painter.Fill(ui.Rect{X: r.X + r.W*float32(ratio), Y: r.Y, W: 1, H: r.H}, ui.Hex("#FF5500"), 0)
			for y := float32(0); y < 3; y++ {
				painter.Fill(ui.Rect{X: r.X + r.W*float32(ratio) - 3 + y, Y: r.Y + y, W: 6 - 2*y, H: 1}, ui.Hex("#FF5500"), 0)
			}
		} else {
			h := float32(4)
			if hover {
				h = 6
			}
			track := ui.Rect{X: r.X, Y: r.Y + (r.H-h)/2, W: r.W, H: h}
			painter.Fill(track, ui.RGBA(0, 0, 0, .2), 2)
			track.W *= float32(ratio)
			painter.Fill(track, ui.Hex("#A78BFA"), 2)
		}
	})
}

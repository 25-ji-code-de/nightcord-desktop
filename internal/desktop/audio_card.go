package desktop

import (
	"fmt"
	"math"
	"strconv"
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

type audioCardFocus struct {
	toggle  ui.Handle
	restore bool
}

func (a *desktop) audioCard(c *ui.Context, p sekaiPart, source, name string) {
	title := p.desc["title"]
	if title == "" {
		title = name
	}
	card := ui.Column(c).Label("音频附件 "+title).FillWidth().MaxWidth(440).MinWidth(0).Padding(12).Gap(8).Radius(a.radius(8)).Background(alpha(a.colors.navigation, .5)).Border(1, alpha(a.theme.Text, .12)).Transition(hoverMotion(140))
	focus := ui.Local(card, "audio-focus", func() audioCardFocus { return audioCardFocus{} })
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
	if state.playing {
		card.BorderColor(alpha(a.theme.Accent, .5))
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			label := "播放"
			if active {
				switch {
				case state.loading || state.opening:
					label = "取消"
				case state.problem != "":
					label = "重试"
				case state.playing:
					label = "暂停"
				case state.ended:
					label = "重播"
				default:
					label = "继续"
				}
			}
			ui.Button(c.Key("audio-toggle"), label).Bind(&focus.toggle).Label(label+"音频 "+title).Tooltip(label+"音频").Size(52, 44).Padding(0).Shrink(0).FontSize(13).Disabled(!attachmentAudioSupported() && a.audioDeviceFactory == nil).OnClick(func() {
				switch {
				case !active || state.problem != "":
					a.startAttachmentAudio(source, owner)
				case state.loading || state.opening:
					a.clearAttachmentAudio()
				case state.playing:
					playback.action("pause", 0)
				default:
					playback.action("play", 0)
				}
				focus.restore = true
			})
			if focus.restore {
				focus.restore = false
				focus.toggle.Focus(c)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).Tooltip(title).FontSize(14).FontWeight(600).SingleLine().MaxWidthPercent(100)
				if artist := p.desc["artist"]; artist != "" {
					ui.Text(c, artist).Tooltip(artist).FontSize(12).TextColor(a.theme.TextMuted).SingleLine().MaxWidthPercent(100)
				}
				ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
					duration := state.duration
					if duration == 0 {
						duration = audioDurationHint(p.desc["duration"])
					}
					total := "--:--"
					if duration > 0 {
						total = audioTime(duration)
					}
					ui.Text(c, audioTime(state.position)+" / "+total).Label("音频时间 " + title).FontSize(11).TextColor(a.theme.TextMuted)
					if state.ended {
						ui.Text(c, "播放完毕").FontSize(11).TextColor(a.theme.TextMuted)
					}
				})
			})
		})
		if state.loading || state.opening {
			text := "正在下载音频…"
			if state.opening {
				text = "正在连接音频设备…"
			}
			if state.received > 0 {
				text = fmt.Sprintf("正在下载 · %.1f MB", float64(state.received)/(1<<20))
			}
			ui.Text(c, text).FontSize(11).TextColor(a.theme.TextMuted)
		} else if state.problem != "" {
			ui.Text(c, state.problem).FontSize(12).TextColor(a.theme.TextMuted).Wrap()
		} else {
			ratio := float64(0)
			if state.duration > 0 {
				ratio = float64(state.position) / float64(state.duration)
			}
			ui.Slider(c.Key("audio-progress"), &ratio, 0, 1).Label("音频进度 " + title).Tooltip("拖动或使用方向键调整播放位置").FillWidth().MinWidth(0).Height(22).FocusRing(true).Disabled(!active || state.duration <= 0).OnChange(func() {
				if active && state.duration > 0 {
					playback.action("seek", time.Duration(ratio*float64(state.duration)))
				}
			})
		}
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Children(func() {
			if active && !state.loading && !state.opening {
				ui.Button(c, "停止").Label("停止音频 " + title).FontSize(12).Height(28).OnClick(func() { a.clearAttachmentAudio(); focus.restore = true })
			}
			a.webLink(c, "打开原文件", source).FontSize(12)
			ui.Button(c, "复制链接").Label("复制音频链接 " + title).FontSize(12).Height(28).OnClick(func() { c.Services().WriteClipboard(source); c.Toast("已复制音频链接") })
		})
		if !attachmentAudioSupported() && a.audioDeviceFactory == nil {
			ui.Text(c, "音频播放需要 Windows 客户端").FontSize(11).TextColor(a.theme.TextMuted)
		}
	})
}

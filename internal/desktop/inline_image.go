package desktop

import (
	"fmt"
	"strings"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
)

type inlineImageAnimation struct {
	scope     *messageRenderScope
	id        uint64
	source    string
	seen      uint64
	animation *imageAnimation
}

func (a *desktop) clearInlineAnimation() {
	a.clearThumbnails()
	for key := range a.textAnimations {
		a.stopTextAnimation(key)
	}
	for id := range a.autoAnimations {
		a.stopAutoAnimation(id)
	}
	if a.inlineAnimation != nil {
		closeImageAnimation(a.inlineAnimation.animation)
		a.inlineAnimation = nil
	}
}

func (a *desktop) imageMessage(c *ui.Context, source string, p sekaiPart) {
	scope := a.messageScope
	preview := mediaurl.Preview(source, 960)
	entry := a.loadImageMedia(c, preview, false)
	w, h := imageBox(p.desc)
	if entry.poster != nil {
		iw, ih := ui.ImageSize(entry.poster)
		w, h = boundedImageBox(float64(iw), float64(ih))
	}
	columnWidth := w
	if entry.format != "" || preview != source {
		columnWidth = max(w, 180)
	}
	ui.Column(c).Width(columnWidth).MaxWidthPercent(100).Gap(4).Children(func() {
		picture := ui.ButtonBase(c).Label("预览图片").Tooltip("打开图片查看器").Width(w).MaxWidthPercent(100).AspectRatio(w / h).Radius(a.radius(8)).Clip().Background(a.colors.sidebar)

		a.bindImageViewer(picture, scope, source, p)
		id := picture.ID()
		stopped := ui.Local(picture, "autoplay-stop", func() string { return "" })
		automatic := a.autoImageAnimation(c, picture, preview, entry, *stopped == source)
		picture.OnUnmount(func() {
			a.stopAutoAnimation(id)
			if a.inlineAnimation != nil && a.inlineAnimation.id == id {
				a.clearInlineAnimation()
			}
		})

		current := a.activeInlineAnimation(c, picture, source, automatic)
		picture.Children(func() {
			if current != nil && current.animation.player != nil {
				ui.Video(c, current.animation.player).Label("消息中的动图").Fit(ui.Contain).Fill()
			} else if entry.err != nil {
				ui.Text(c, "图片加载失败 · 点击查看或重试").FontSize(12).Padding(8).Wrap()
			} else if entry.poster == nil {
				ui.Text(c, "正在加载图片…").FontSize(12).Padding(8)
			} else {
				entry.picture(c).Label("消息中的图片").Fill()
			}
		})
		if entry.format == "" && preview == source {
			return
		}

		play := func() {
			if !scope.valid(a) {
				return
			}
			a.clearInlineAnimation()
			a.inlineAnimation = &inlineImageAnimation{scope: scope, id: id, source: source, seen: a.mediaFrame, animation: a.newImageAnimation(source, scope != nil)}
		}
		stop := func() {
			*stopped = source
			if automatic != nil {
				a.stopAutoAnimation(id)
			} else {
				a.clearInlineAnimation()
			}
		}
		a.inlinePlaybackControls(c, entry.format, current, play, stop)
		if alt := imageAlt(p); alt != "" {
			ui.Text(c, alt).Tooltip(fmt.Sprintf("图片：%s", alt)).FontSize(11).TextColor(a.theme.TextMuted).SingleLine().MaxWidthPercent(100)
		}
	})
}

func imageAlt(p sekaiPart) string {
	if alt := p.desc["alt"]; alt != "" {
		return alt
	}
	return p.desc["name"]
}

func (a *desktop) bindImageViewer(picture ui.Element, scope *messageRenderScope, source string, p sekaiPart) {
	trigger := ui.Local(picture, "viewer-focus", func() ui.Handle { return ui.Handle{} })
	picture.Bind(trigger).OnClick(func() {
		a.openMessageImage(scope, source, *trigger)
		if scope.valid(a) {
			if name := imageAlt(p); name != "" {
				a.imageView.media.filename = name
			}
		}
	})
}

func (a *desktop) activeInlineAnimation(c *ui.Context, picture ui.Element, source string, automatic *inlineImageAnimation) *inlineImageAnimation {
	current := a.inlineAnimation
	if current == nil || current.id != picture.ID() {
		return automatic
	}
	if current.source != source || !picture.InView() {
		a.clearInlineAnimation()
		return automatic
	}
	current.seen = a.mediaFrame
	current.animation.pollInline(c)
	return current
}

func (a *desktop) inlinePlaybackControls(c *ui.Context, format string, current *inlineImageAnimation, play, stop func()) {
	// Keep playback controls outside the preview button so keyboard users
	// can pause without opening the viewer. Explicit original-file playback
	// remains separate from autoplay of already downloaded preview bytes.
	ui.Row(c).FillWidth().Wrap().Gap(4).AlignItems(ui.Center).Children(func() {
		label := strings.ToUpper(format)
		if label == "" {
			label = "原文件动图"
		}
		ui.Text(c, label).FontSize(10).FontWeight(600).TextColor(a.theme.TextMuted)
		reduced := c.Preferences().ReduceMotion
		if current == nil {
			ui.Button(c, "播放").Label("播放列表动图").Tooltip("在消息中播放动图").Disabled(reduced).FontSize(12).MinHeight(26).Padding(3, 8).OnClick(play)
		} else {
			anim := current.animation
			if anim.player != nil {
				label := "继续"
				if anim.player.Playing() {
					label = "暂停"
				}
				ui.Button(c, label).Label(label+"列表动图").FontSize(12).MinHeight(26).Padding(3, 8).OnClick(func() {
					if anim.player.Playing() {
						anim.player.Pause()
					} else {
						anim.player.Play()
					}
				})
			} else if anim.problem == "" {
				ui.Text(c, "加载中…").FontSize(11).TextColor(a.theme.TextMuted)
			}
			ui.Button(c, "停止").Label("停止列表动图").FontSize(12).MinHeight(26).Padding(3, 8).OnClick(stop)
			if anim.problem != "" || anim.player != nil && anim.player.Err() != nil {
				ui.Text(c, "播放失败，可停止后重试").FontSize(11).Wrap().TextColor(a.theme.TextMuted)
			}
		}
		if reduced {
			ui.Text(c, "已减少动画").FontSize(11).TextColor(a.theme.TextMuted)
		}
	})
}

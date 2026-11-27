package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

type imageViewState struct {
	zoom       float32
	turns      int
	original   bool
	animation  *imageAnimation
	poster     ui.ImageSource
	pan        ui.Point
	auth       *passSession
	source, id string
}

func (a *desktop) rotateImage(direction int) {
	a.imageView.turns = (a.imageView.turns + direction + 4) % 4
	a.imageView.pan = ui.Point{}
}

func (a *desktop) resetImageView() {
	a.imageView.turns = 0
	a.imageView.original = false
	a.setImageZoom(1)
}

func (a *desktop) openImage(url string, private bool) {
	a.clearImageAnimation()
	a.clearInlineAnimation()
	if a.imageView.source != "" {
		a.forgetImageMedia(a.imageURL)
	}
	a.imageURL, a.imageOpen = url, true
	a.imageView = imageViewState{zoom: 1}
	if private {
		a.imageView.auth, a.imageView.source = a.pass, a.panel
		if a.panel == "dm" {
			a.imageView.id = a.dm.selected
		} else {
			a.imageView.id = a.managedChat.room.ID
		}
		a.dismissPrivateCompletion()
	}
}

func (a *desktop) closePrivateImage(source string) {
	if a.imageView.source == source {
		a.forgetImageMedia(a.imageURL)
		a.clearImageAnimation()
		a.imageOpen, a.imageURL = false, ""
		a.imageView = imageViewState{}
	}
}

func (a *desktop) validPrivateImage() bool {
	v := &a.imageView
	if v.source == "" {
		return true
	}
	if v.auth == nil || v.auth != a.pass || v.source != a.panel {
		return false
	}
	if v.source == "dm" {
		cv := a.dmSelected()
		return a.dm.auth == v.auth && cv != nil && !cv.Hidden && cv.ID == v.id
	}
	return a.managedChat.auth == v.auth && !a.managedChat.blocked && a.managedChat.ready && a.managedChat.room.ID == v.id
}

func (a *desktop) setImageZoom(zoom float32) {
	if math.IsNaN(float64(zoom)) || math.IsInf(float64(zoom), 0) {
		zoom = 1
	}
	a.imageView.zoom = max(float32(.25), min(float32(5), zoom))
	if zoom <= 1 {
		a.imageView.pan = ui.Point{}
	}
}

func (a *desktop) imageDialog(c *ui.Context) {
	if !a.validPrivateImage() {
		a.closePrivateImage(a.imageView.source)
		return
	}
	if !a.imageOpen {
		if a.imageView.source != "" {
			a.forgetImageMedia(a.imageURL)
		}
		a.clearImageAnimation()
		a.imageView.poster = nil
	}
	v := &a.imageView
	if v.zoom == 0 {
		v.zoom = 1
	}
	a.dialog(c, "image-viewer", &a.imageOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .85))
		w, h := c.Size()
		panel.Width(w - 48).Height(h - 80).Background(a.colors.navigation).Padding(12).Children(func() {
			c.OnShortcut(0, ui.KeyEscape, func() { a.imageOpen = false })
			c.OnShortcut(0, ui.KeyEqual, func() { a.setImageZoom(v.zoom * 1.25) })
			c.OnShortcut(ui.Shift, ui.KeyEqual, func() { a.setImageZoom(v.zoom * 1.25) })
			c.OnShortcut(0, ui.KeyMinus, func() { a.setImageZoom(v.zoom / 1.25) })
			c.OnShortcut(0, ui.Key0, a.resetImageView)
			c.OnShortcut(0, ui.Key1, func() { v.original = true; a.setImageZoom(1) })
			c.OnShortcut(0, ui.KeyR, func() { a.rotateImage(1) })
			c.OnShortcut(ui.Shift, ui.KeyR, func() { a.rotateImage(-1) })
			for _, key := range []ui.Key{ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown} {
				c.OnShortcut(0, key, func() {
					switch key {
					case ui.KeyLeft:
						v.pan.X += 48
					case ui.KeyRight:
						v.pan.X -= 48
					case ui.KeyUp:
						v.pan.Y += 48
					case ui.KeyDown:
						v.pan.Y -= 48
					}
				})
			}
			ui.Column(c).Fill().Gap(8).Children(func() {
				ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
					ui.Button(c, "−").Label("缩小图片").Tooltip("缩小（−）").Disabled(v.zoom <= .25).OnClick(func() { a.setImageZoom(v.zoom / 1.25) })
					ui.Text(c, fmt.Sprintf("%.0f%%", v.zoom*100)).Label("图片缩放比例").Width(44).FontSize(12).TextAlign(ui.Center)
					ui.Button(c, "+").Label("放大图片").Tooltip("放大（+）").Disabled(v.zoom >= 5).OnClick(func() { a.setImageZoom(v.zoom * 1.25) })
					ui.Button(c, "适应窗口").Selected(!v.original).Tooltip("适应窗口（0 完整复位）").OnClick(func() { v.original = false; a.setImageZoom(1) })
					ui.Button(c, "原尺寸").Label("图片原尺寸").Selected(v.original).Tooltip("按图片像素大小显示（1）").OnClick(func() { v.original = true; a.setImageZoom(1) })
					ui.Button(c, "旋转").Label("旋转图片").Tooltip("顺时针旋转（R）；Shift+R 逆时针；0 复位").OnClick(func() { a.rotateImage(1) })
					ui.Spacer(c)
					a.webLink(c, "打开原图", a.imageURL)
					ui.Button(c, "关闭图片").OnClick(func() { a.imageOpen = false })
				})
				ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Children(func() { a.imagePlaybackControls(c) })
				viewport := ui.Box(c.Key("image-viewport")).Label("图片查看区域").FillWidth().Grow(1).MinHeight(0).Clip().Center().Background(alpha(a.colors.canvas, .5))
				bounds := viewport.Bounds()
				viewport.HandleInput(func(ev ui.InputEvent) bool {
					factor := float32(1)
					switch ev.Kind {
					case ui.InputScroll:
						factor = float32(math.Exp(float64(max(float32(-600), min(float32(600), -ev.DY))) * .002))
					case ui.InputZoom:
						factor = ev.Scale
					default:
						return false
					}
					if factor <= 0 || math.IsNaN(float64(factor)) || math.IsInf(float64(factor), 0) {
						return true
					}
					old, pan := v.zoom, v.pan
					a.setImageZoom(old * factor)
					if v.zoom > 1 {
						k := v.zoom / old
						cx, cy := ev.X-bounds.W/2, ev.Y-bounds.H/2
						v.pan = ui.Point{X: cx - (cx-pan.X)*k, Y: cy - (cy-pan.Y)*k}
					}
					return true
				})
				viewport.Children(func() {
					if !a.imageOpen {
						return
					}
					entry := a.loadImageMedia(c, a.imageURL, v.original)
					src, err := entry.poster, entry.err
					if v.poster != nil {
						src, err = v.poster, nil
					}
					if v.animation != nil && v.animation.player != nil {
						err = nil
					}
					if err != nil {
						ui.Column(c).Gap(12).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "图片加载失败").FontSize(14)
							ui.Button(c, "重试加载图片").OnClick(func() { a.forgetImageMedia(a.imageURL); forgetImageDisk(a.imageURL, imageCacheRoot()) })
						})
						return
					}
					if src == nil && (v.animation == nil || v.animation.player == nil) {
						ui.Text(c, "正在加载图片…").FontSize(14)
						return
					}
					iw, ih := ui.ImageSize(src)
					if v.animation != nil && v.animation.player != nil {
						aw, ah := v.animation.player.Size()
						iw, ih = float32(aw), float32(ah)
					}
					vw, vh := bounds.W, bounds.H
					if vw <= 0 || vh <= 0 {
						vw, vh = w-72, h-180
						c.Invalidate()
					}
					rw, rh := iw, ih
					if v.turns%2 != 0 {
						rw, rh = ih, iw
					}
					fit := min(float32(1), vw/max(rw, 1), vh/max(rh, 1))
					if v.original {
						fit = 1
					}
					dw, dh := iw*fit*v.zoom, ih*fit*v.zoom
					bw, bh := rw*fit*v.zoom, rh*fit*v.zoom
					mx, my := max(float32(0), (bw-vw)/2), max(float32(0), (bh-vh)/2)
					v.pan.X, v.pan.Y = max(-mx, min(mx, v.pan.X)), max(-my, min(my, v.pan.Y))
					ui.Box(c.Key(a.imageURL)).Label("图片平移区域").Size(bw, bh).Shrink(0).Center().
						Draggable(&v.pan, ui.DraggableOptions{Bounds: &ui.Rect{X: -mx, Y: -my, W: mx * 2, H: my * 2}, Rigid: true}).Children(func() {
						var picture ui.Element
						if v.animation != nil && v.animation.player != nil {
							picture = ui.Video(c, v.animation.player).Fit(ui.Contain)
						} else if v.poster != nil {
							picture = ui.Image(c, v.poster).Fit(ui.Contain)
						} else {
							picture = entry.picture(c)
						}
						picture.Label("查看中的图片").Tooltip(fmt.Sprintf("%.0f × %.0f 像素", iw, ih)).Size(dw, dh).Shrink(0).Rotate(float32(v.turns * 90))
					})
				})
				ui.Text(c, "拖动／方向键移动 · 滚轮／捏合缩放 · R 旋转 · 1 原尺寸 · 0 复位 · Esc 关闭").FontSize(11).TextColor(a.theme.TextMuted).SingleLine()
			})
		})
	})
}

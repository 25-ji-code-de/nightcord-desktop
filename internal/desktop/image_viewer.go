package desktop

import (
	"math"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
)

type imageViewState struct {
	media                       viewerMediaState
	returnTo                    ui.Handle
	returnScope                 string
	returnAuth                  *passSession
	more                        bool
	lastActive                  time.Time
	entryStarted                time.Time
	keyboard, dragging, mounted bool
	controlFocused, hidden      bool
	pointer                     ui.Point
	closeButton, downloadButton ui.Handle
	zoom                        float32
	width, height               float32
	turns                       int
	original                    bool
	animation                   *imageAnimation
	poster                      ui.ImageSource
	pan                         ui.Point
	auth                        *passSession
	source, id                  string
}

func (a *desktop) rotateImage(direction int) {
	a.imageView.turns = (a.imageView.turns + direction + 4) % 4
	// Main rotates around the existing pan position.
}

func (a *desktop) resetImageView() {
	a.imageView.turns = 0
	a.imageView.original = false
	a.setImageZoom(1)
}

func (a *desktop) openImage(url string, private bool, trigger ...ui.Handle) {
	a.clearImageAnimation()
	a.clearInlineAnimation()
	a.releaseViewerMedia()
	preview := mediaurl.Preview(url, 1600)
	a.imageURL, a.imageOpen = preview, true
	a.imageView = imageViewState{zoom: 1, returnScope: a.currentAlertScope(), returnAuth: a.pass, media: viewerMediaState{previewURL: preview, originalURL: mediaurl.Original(url), filename: viewerFilename(url)}}
	if len(trigger) > 0 {
		a.imageView.returnTo = trigger[0]
	}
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
		a.releaseViewerMedia()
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
	a.imageView.zoom = max(float32(.1), min(float32(8), zoom))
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
		v := &a.imageView
		if v.mounted {
			if v.returnAuth == a.pass && v.returnScope == a.currentAlertScope() && v.returnTo.Bounds(c).W > 0 {
				v.returnTo.Focus(c)
			}
			v.mounted = false
			// Release the closed viewer once. Releasing on every later frame
			// would discard the same private sticker as its chat row reloads it.
			a.releaseViewerMedia()
		}
		a.clearImageAnimation()
		a.imageView.poster = nil
	}
	a.pollViewerAnimation(c)
	v := &a.imageView
	if v.zoom == 0 {
		v.zoom = 1
	}

	a.dialog(c, "image-viewer", &a.imageOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .9))
		w, h := c.Size()
		panel.Label("图片预览").Width(w).Height(h).Padding(0).Background(ui.Transparent).ObserveInput(func(ev ui.InputEvent) {
			switch ev.Kind {
			case ui.InputKeyDown:
				v.keyboard = true
			case ui.InputPointerDown:
				v.keyboard = false
				v.dragging = true
			case ui.InputPointerUp:
				v.dragging = false
			case ui.InputScroll, ui.InputZoom:
				v.keyboard = false
			default:
				return
			}
			v.lastActive = c.Now()
		}).Children(func() {
			a.viewerShortcuts(c)
			viewport := ui.Box(c.Key("image-viewport:" + a.imageURL)).Label("图片查看区域").Fill().Clip().Center().TabStop(false)
			bounds := viewport.Bounds()
			a.viewerGestures(viewport, bounds)
			viewport.Children(func() {
				a.viewerContent(c, viewport, bounds)
			})
			viewport.Busy(v.media.loading)
			if v.media.pendingURL != "" {
				ui.Box(c.Key("original-loading-overlay")).Absolute().Fill().Center().Children(func() { a.viewerLoading(c) })
			}
			a.imageViewerChrome(c, panel)
		})
	})
}

func (a *desktop) viewerShortcuts(c *ui.Context) {
	v := &a.imageView
	c.OnShortcut(0, ui.KeyEscape, func() {
		if v.more {
			v.more = false
			v.closeButton.Focus(c)
		} else {
			a.imageOpen = false
		}
	})
	c.OnShortcut(0, ui.KeyEqual, func() { a.setImageZoom(v.zoom + .2) })
	c.OnShortcut(ui.Shift, ui.KeyEqual, func() { a.setImageZoom(v.zoom + .2) })
	c.OnShortcut(0, ui.KeyMinus, func() { a.setImageZoom(v.zoom - .2) })
	c.OnShortcut(ui.Shift, ui.KeyMinus, func() { a.setImageZoom(v.zoom - .2) })
	c.OnShortcut(0, ui.Key0, a.resetImageView)
	c.OnShortcut(0, ui.Key1, func() { v.original = true; a.setImageZoom(1) })
	c.OnShortcut(0, ui.KeyR, func() { a.rotateImage(1) })
	c.OnShortcut(ui.Shift, ui.KeyR, func() { a.rotateImage(-1) })
	c.OnShortcut(0, ui.KeyD, func() { a.saveViewerImage(c) })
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
}

func (a *desktop) viewerGestures(viewport ui.Element, bounds ui.Rect) {
	v := &a.imageView
	if v.zoom > 1 || v.original {
		if dx, dy, held := viewport.Dragged(); held {
			v.pan.X += dx
			v.pan.Y += dy
		}
	}
	if viewport.DoubleClicked() {
		if v.zoom > 1.1 {
			a.resetImageView()
		} else {
			a.setImageZoom(2.5)
		}
	}
	viewport.OnShortcut(0, ui.KeySpace, a.resetImageView)
	viewport.HandleInput(func(ev ui.InputEvent) bool {
		factor := float32(1)
		switch ev.Kind {
		case ui.InputScroll:
			factor = float32(math.Exp(float64(max(float32(-600), min(float32(600), -ev.DY))) * .001))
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
}

func (a *desktop) renderViewerPicture(c *ui.Context, viewport ui.Element, bounds ui.Rect, entry *imageMedia) {
	v := &a.imageView
	iw, ih := v.width, v.height
	w, h := c.Size()
	vw, vh := bounds.W, bounds.H
	if vw <= 0 || vh <= 0 {
		vw, vh = w, h
		c.Invalidate()
	}
	rw, rh := iw, ih
	if v.turns%2 != 0 {
		rw, rh = ih, iw
	}
	maxW, maxH := vw*.9, vh*.9
	if w <= 600 {
		maxW, maxH = vw*.95, vh*.85
	}
	fit := min(float32(1), maxW/max(iw, 1), maxH/max(ih, 1))
	if v.original {
		fit = 1
	}
	shownZoom := viewport.AnimateWith("scale", v.zoom, 200*time.Millisecond, ui.CubicBezier(.19, 1, .22, 1))
	shownAngle := viewport.AnimateWith("rotation", float32(v.turns*90), 200*time.Millisecond, ui.CubicBezier(.19, 1, .22, 1))
	if v.entryStarted.IsZero() {
		v.entryStarted = c.Now()
	}
	entrance := float32(1)
	if !c.Preferences().ReduceMotion {
		elapsed := c.Now().Sub(v.entryStarted)
		if elapsed < 400*time.Millisecond {
			entrance = ui.CubicBezier(.19, 1, .22, 1)(float32(elapsed) / float32(400*time.Millisecond))
			c.After(16 * time.Millisecond)
		}
	}
	dw, dh := iw*fit*shownZoom, ih*fit*shownZoom
	bw, bh := rw*fit*v.zoom, rh*fit*v.zoom
	pictureFrame := ui.Box(c.Key(a.imageURL)).Label("图片平移区域").Size(bw, bh).Shrink(0).Center().Translate(v.pan.X, v.pan.Y)
	pictureFrame.Children(func() {
		var picture ui.Element
		if v.animation != nil && v.animation.player != nil {
			picture = ui.Video(c, v.animation.player).Fit(ui.Contain)
		} else if v.poster != nil {
			picture = ui.Image(c, v.poster).Fit(ui.Contain)
		} else {
			picture = entry.picture(c)
		}
		picture.Label("查看中的图片").Size(dw, dh).Shrink(0).Rotate(shownAngle).Scale(.8+.2*entrance, .8+.2*entrance).Opacity(entrance)
	})
	pictureFrame.OnShortcut(0, ui.KeySpace, a.resetImageView)
}

func (a *desktop) viewerContent(c *ui.Context, viewport ui.Element, bounds ui.Rect) {
	v := &a.imageView
	if !a.imageOpen {
		return
	}
	entry := a.loadViewerImage(c)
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
			ui.Button(c, "重试加载图片").OnClick(a.retryViewerImage)
		})
		return
	}
	if src == nil && (v.animation == nil || v.animation.player == nil) {
		a.viewerLoading(c)
		return
	}
	iw, ih := ui.ImageSize(src)
	if v.animation != nil && v.animation.player != nil {
		aw, ah := v.animation.player.Size()
		iw, ih = float32(aw), float32(ah)
	}
	v.width, v.height = iw, ih
	a.renderViewerPicture(c, viewport, bounds, entry)
}

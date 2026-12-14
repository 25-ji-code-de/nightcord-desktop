package desktop

import (
	"fmt"
	"net/url"
	"path"
	"time"

	"github.com/egoist/mygo/ui"
)

func viewerFilename(source string) string {
	u, err := url.Parse(source)
	if err != nil {
		return "image.jpg"
	}
	name := path.Base(u.EscapedPath())
	if name == "." || name == "/" || name == "" {
		return "image.jpg"
	}
	return name
}

func (a *desktop) viewerDownloadScope() (*messageRenderScope, string) {
	v := &a.imageView
	if v.source == "room-chat" {
		return &messageRenderScope{auth: v.auth, room: v.id}, ""
	}
	if v.source == "dm" {
		return nil, v.id
	}
	return nil, ""
}

func (a *desktop) saveViewerImage(c *ui.Context) {
	if !a.imageOpen || !a.validPrivateImage() {
		return
	}
	scope, dmID := a.viewerDownloadScope()
	name := a.imageView.media.filename
	if name == "" {
		name = viewerFilename(a.imageURL)
	}
	a.chooseScopedDownload(c, a.viewerOriginalURL(), name, scope, dmID, true, a.imageView.downloadButton)
	a.imageView.media.downloadKey = a.scopedFileDownloadKey(a.viewerOriginalURL(), scope, dmID)
	a.imageView.media.downloadRevision = a.imageView.media.revision
}

func (a *desktop) imageViewerChrome(c *ui.Context, panel ui.Element) {
	status := a.updateViewerActivity(c, panel)
	opacity := float32(1)
	if a.imageView.hidden {
		opacity = 0
	}
	a.viewerInfo(c, opacity, status)
	a.viewerCornerButtons(c, opacity)
	a.viewerToolbar(c, opacity)
}

func (a *desktop) updateViewerActivity(c *ui.Context, panel ui.Element) string {
	v := &a.imageView
	now := c.Now()
	if !v.mounted {
		v.lastActive = now
	}
	x, y, over := panel.PointerPosition()
	pos := ui.Point{X: x, Y: y}
	if over && v.pointer != pos {
		v.pointer = pos
		v.lastActive = now
		v.keyboard = false
	}
	pinned := v.keyboard && v.controlFocused
	download, downloadStatus := a.viewerDownloadState()
	downloading := download != nil && (download.busy || download.choosing)
	if v.media.downloading && !downloading {
		v.lastActive = now
		if download != nil && download.saved && v.media.downloadRevision == v.media.revision {
			v.media.failed = false
		}
	}
	v.media.downloading = downloading
	busy := v.media.loading || v.media.failed || download != nil && (download.busy || download.choosing || downloadStatus == "原图下载失败，请重试。")
	hidden := now.Sub(v.lastActive) >= 3*time.Second && !pinned && !v.dragging && !v.more && !busy
	v.hidden = hidden
	v.controlFocused = false
	if !hidden && !pinned && !v.dragging && !v.more && !busy {
		c.After(max(time.Millisecond, 3*time.Second-now.Sub(v.lastActive)))
	}
	return downloadStatus
}

func (a *desktop) viewerInfo(c *ui.Context, opacity float32, downloadStatus string) {
	v := &a.imageView
	w, _ := c.Size()
	top, padX, padY, infoFont := float32(20), float32(20), float32(10), float32(14)
	if w <= 600 {
		top, padX, padY, infoFont = 15, 16, 8, 12
	}
	infoInset := float32(76)
	if w <= 600 {
		infoInset = 72
	}
	ui.Row(c.Key("image-info-row")).Absolute().Top(top).Left(infoInset).Right(infoInset).Justify(ui.Center).Children(func() {
		box := ui.Column(c.Key("image-info")).Label("图片文件信息").MaxWidth(min(w-2*infoInset, w/2)).MinWidth(0).Padding(padY, padX).Gap(6).AlignItems(ui.Center).Radius(a.radius(20)).Background(ui.RGBA(30, 25, 40, .8))
		visible := box.AnimateWith("visible", opacity, 300*time.Millisecond, ui.CubicBezier(.25, .1, .25, 1))
		box.Opacity(visible).Translate(0, -20*(1-visible)).Children(func() {
			filename := v.media.filename
			if filename == "" {
				filename = viewerFilename(a.imageURL)
			}
			ui.Text(c, filename).FontSize(infoFont).LineHeight(0).TextColor(ui.Hex("#FFFFFF")).SingleLine().MaxWidthPercent(100).MinWidth(0)
			status := v.media.status
			if downloadStatus != "" {
				status = downloadStatus
			}
			if status != "" {
				ui.Text(c, status).Role(ui.RoleStatus).FontSize(13).LineHeight(1.5).TextColor(ui.Hex("#FFFFFF")).TextAlign(ui.Center).Wrap().MaxWidthPercent(100)
			}
		})
	})
}

func (a *desktop) viewerCornerButtons(c *ui.Context, opacity float32) {
	v := &a.imageView
	hidden := v.hidden
	closeRight := float32(20)
	if a.window != nil {
		closeRight = 92
	}
	close := a.viewerButton(c, "关闭图片", "close", 44, 24, hidden).Bind(&v.closeButton).Absolute().Top(20).Right(closeRight).Background(ui.RGBA(30, 25, 40, .6)).OnClick(func() { a.imageOpen = false })
	if !v.mounted {
		close.Focus()
		v.mounted = true
	}
	closeVisible := close.Animate("visible", opacity, 200*time.Millisecond)
	close.Opacity(closeVisible)
	if hidden {
		close.Scale(.8, .8)
	}
	more := a.viewerButton(c, "图片选项", "more", 44, 20, hidden).Absolute().Top(20).Left(20).Background(ui.RGBA(30, 25, 40, .6)).OnClick(func() { v.more = !v.more; v.lastActive = c.Now() })
	more.Opacity(more.Animate("visible", opacity, 200*time.Millisecond))
	a.viewerOptions(c)
}

func (a *desktop) viewerToolbar(c *ui.Context, opacity float32) {
	v := &a.imageView
	hidden := v.hidden
	w, h := c.Size()
	size, glyph, gap, bottom, padding, scaleWidth, scaleFont := float32(40), float32(20), float32(8), float32(30), float32(20), float32(66), float32(14)
	if w <= 600 {
		size, glyph, gap, bottom, padding, scaleWidth, scaleFont = 44, 18, 4, 20, 8, 48, 12
	}
	originalVisible := v.media.originalURL != "" && v.media.previewURL != v.media.originalURL
	if originalVisible {
		left, originalBottom := float32(20), bottom+10
		if w <= 800 {
			originalBottom = bottom
			bottom += 56
		}
		if w <= 600 {
			left = 16
		}
		original := ui.ButtonBase(c.Key("view-original")).Label("查看原图").Tooltip("查看原图").ZIndex(1).Absolute().Left(left).Bottom(originalBottom).MinHeight(44).Padding(10, 4).Radius(a.radius(4)).Background(ui.Transparent).FocusRingColor(ui.Hex("#FFFFFF")).FocusRingOffset(3).Disabled(v.media.pendingURL != "" || v.media.loadedOriginal).OnClick(a.showOriginalImage)
		if original.Focused() {
			v.controlFocused = true
		}
		if hidden {
			original.HitTest(func(float32, float32, ui.Rect) bool { return false })
		}
		alpha := opacity
		if v.media.pendingURL != "" || v.media.loadedOriginal {
			alpha *= .65
		}
		original.Opacity(original.Animate("visible", alpha, 300*time.Millisecond)).Children(func() {
			label := ui.Text(c, "查看原图").FontSize(14).LineHeight(24.0 / 14).TextColor(ui.RGBA(255, 255, 255, .9))
			if original.Hovered() && v.media.pendingURL == "" && !v.media.loadedOriginal {
				label.Underline().TextColor(ui.Hex("#FFFFFF"))
			}
		})
	}
	barW := min(w, 6*size+6*gap+scaleWidth+2*padding)
	ui.Row(c.Key("viewer-toolbar-row")).Absolute().Left(0).Right(0).Bottom(bottom).Justify(ui.Center).Children(func() {
		bar := ui.Row(c.Key("viewer-toolbar")).Label("图片工具栏").Width(barW).Padding(map[bool]float32{true: 8, false: 12}[w <= 600], padding).Gap(gap).Wrap().Justify(ui.Center).AlignItems(ui.Center).Radius(a.radius(50)).Background(ui.RGBA(30, 25, 40, .9)).Shadow(0, 10, 40, 0, ui.RGBA(0, 0, 0, .5))
		visible := bar.AnimateWith("visible", opacity, 300*time.Millisecond, ui.CubicBezier(.25, .1, .25, 1))
		bar.Opacity(visible).Translate(0, 20*(1-visible)).Children(func() {
			a.viewerButton(c, "缩小图片", "zoom-out", size, glyph, hidden).OnClick(func() { a.setImageZoom(v.zoom - .2) })
			ui.Text(c, fmt.Sprintf("%.0f%%", v.zoom*100)).Label("图片缩放比例").Width(scaleWidth).Font(referenceMono()).FontSize(scaleFont).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).TextAlign(ui.Center)
			a.viewerButton(c, "放大图片", "zoom-in", size, glyph, hidden).OnClick(func() { a.setImageZoom(v.zoom + .2) })
			a.viewerButton(c, "旋转图片", "rotate", size, glyph, hidden).OnClick(func() { a.rotateImage(1) })
			a.viewerButton(c, "重置图片", "reset", size, glyph, hidden).OnClick(a.resetImageView)
			saving := v.media.downloading
			downloadButton := a.viewerButton(c, "下载原图", "download", size, glyph, hidden).Bind(&v.downloadButton).Disabled(saving).OnClick(func() { a.saveViewerImage(c) })
			if saving {
				downloadButton.Opacity(.65)
			}
			a.viewerButton(c, "关闭预览", "close", size, glyph, hidden).OnClick(func() { a.imageOpen = false })
		})
	})
	scope, dmID := a.viewerDownloadScope()
	if a.fileSaves.items[a.scopedFileDownloadKey(a.viewerOriginalURL(), scope, dmID)] != nil {
		ui.Column(c.Key("image-download-status")).Absolute().Left(12).Right(12).Bottom(bottom + size + 32).MaxHeight(max(float32(80), h/3)).AlignItems(ui.Center).Children(func() { a.scopedFileDownloadStatus(c, a.viewerOriginalURL(), scope, dmID) })
	}
}

func (a *desktop) viewerButton(c *ui.Context, label, icon string, size, glyph float32, hidden bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(label).Size(size, size).Shrink(0).Radius(a.radius(size / 2)).Background(ui.RGBA(255, 255, 255, .05)).FocusRingColor(ui.Hex("#FFFFFF")).FocusRingOffset(3).Center().Transition(hoverMotion(200))
	if b.Focused() {
		a.imageView.controlFocused = true
	}
	if hidden {
		b.HitTest(func(float32, float32, ui.Rect) bool { return false })
	}
	scale := float32(1)
	if b.Hovered() {
		b.Background(ui.RGBA(167, 139, 250, .3))
		scale = 1.1
	}
	if b.Pressed() {
		scale = .95
	}
	if c.Preferences().ReduceMotion {
		scale = 1
	}
	z := b.Animate("scale", scale, 200*time.Millisecond)
	b.Scale(z, z)
	angle := float32(0)
	if label == "关闭图片" && b.Hovered() && !c.Preferences().ReduceMotion {
		angle = 90
	}
	rotation := b.Animate("close-rotation", angle, 200*time.Millisecond)
	return b.Children(func() { ui.Icon(c, viewerIcons[icon]).Size(glyph, glyph).TextColor(ui.Hex("#FFFFFF")).Rotate(rotation) })
}

func (a *desktop) viewerOptions(c *ui.Context) {
	v := &a.imageView
	if !v.more {
		return
	}
	w, h := c.Size()
	ui.Column(c.Key("image-options")).Label("图片原生选项").Absolute().Top(72).Left(20).Width(min(float32(300), w-40)).MaxHeight(h-90).Padding(12).Radius(a.radius(12)).Background(ui.Hex("#1E1928")).Border(1, ui.RGBA(255, 255, 255, .12)).ZIndex(2).Children(func() {
		ui.Scroll(c).MaxHeight(h - 116).Children(func() {
			ui.Column(c).FillWidth().Gap(8).Children(func() {
				if v.width > 0 && v.height > 0 {
					ui.Text(c, fmt.Sprintf("%.0f × %.0f 像素", v.width, v.height)).FontSize(12).TextColor(a.theme.TextMuted)
				}
				ui.Button(c, "适应窗口").FillWidth().Selected(!v.original).OnClick(func() { v.original = false; a.setImageZoom(1) })
				ui.Button(c, "原尺寸").Label("图片原尺寸").FillWidth().Selected(v.original).OnClick(func() { v.original = true; a.setImageZoom(1) })
				a.webLink(c, "打开原图", a.viewerOriginalURL())
				ui.Column(c).FillWidth().Gap(6).Children(func() { a.imagePlaybackControls(c) })
				ui.Text(c, "拖动／方向键移动 · 滚轮／捏合缩放\nR 旋转 · 1 原尺寸 · 0 复位 · D 保存").FontSize(11).LineHeight(1.6).Wrap().TextColor(a.theme.TextMuted)
			})
		})
	})
}

var viewerIcons = func() map[string]*ui.SVG {
	paths := map[string]string{
		"close": `<path d="M18 6 6 18M6 6l12 12"/>`, "more": `<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`,
		"zoom-out": `<circle cx="11" cy="11" r="8"/><path d="m21 21-4.35-4.35M8 11h6"/>`, "zoom-in": `<circle cx="11" cy="11" r="8"/><path d="m21 21-4.35-4.35M8 11h6M11 8v6"/>`,
		"rotate": `<path d="M21.5 2v6h-6M2.5 22v-6h6M2 11.5a10 10 0 0 1 18.8-4.3M22 12.5a10 10 0 0 1-18.8 4.2"/>`, "reset": `<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8M3 3v5h5"/>`, "download": `<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V15M7 10l5 5 5-5M12 15V3"/>`,
	}
	out := map[string]*ui.SVG{}
	for name, p := range paths {
		out[name] = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">` + p + `</svg>`))
	}
	return out
}()

func (a *desktop) viewerLoading(c *ui.Context) {
	e := ui.Box(c.Key("image-spinner")).Label("正在加载图片…").Role(ui.RoleStatus).Size(58, 58).Center()
	angle := float32(0)
	if !c.Preferences().ReduceMotion {
		angle = e.Loop("spin", 800*time.Millisecond, ui.Linear) * 360
	}
	e.Children(func() {
		ui.Box(c).Size(58, 58).Radius(29).Border(4, ui.RGBA(255, 255, 255, .1))
		ui.Icon(c, viewerLoadingIcon).Absolute().Size(58, 58).Rotate(angle).TextColor(ui.Hex("#A78BFA"))
	})
}

var viewerLoadingIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 58 58" fill="none"><path d="M9.908 9.908A27 27 0 0 1 48.092 9.908" stroke="currentColor" stroke-width="4"/></svg>`))

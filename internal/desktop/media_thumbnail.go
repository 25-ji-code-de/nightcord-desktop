package desktop

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
)

// Picker/library previews have a separate four-animation budget so visible
// choices are not starved by chat. Each uses at most 300 frames at 128px.
const maxThumbnailAnimations = 4

type mediaThumbnail struct {
	source, hash, owner, panel, privateID, kind string
	auth                                        *passSession
	completion                                  bool
	library                                     bool
	seen                                        uint64
	cancel                                      context.CancelFunc
	pending                                     <-chan imageMediaResult
	imageMediaResult
	animation *textStickerAnimation
}

func (p *mediaThumbnail) valid(a *desktop) bool {
	if p.owner != a.localMediaOwner() || p.auth != a.pass || p.panel != a.panel {
		return false
	}
	if p.library {
		return a.settingsOpen && a.settingsPage == "local-media"
	}
	if p.privateID != "" {
		if p.completion {
			d := a.activePrivateDraft()
			id := a.managedChat.room.ID
			if a.panel == "dm" {
				id = a.dm.selected
			}
			return !a.settingsOpen && id == p.privateID && d != nil && d.complete.state.kind == p.kind
		}
		return !a.settingsOpen && a.privatePicker.open && a.privatePicker.id == p.privateID && a.privatePicker.state.kind == p.kind && a.pickerDraft() != nil
	}
	return !a.settingsOpen && a.panel == "chat" && a.completion.kind == p.kind
}

func (a *desktop) stopThumbnail(id uint64) {
	if p := a.thumbnails[id]; p != nil {
		p.cancel()
		if p.animation != nil {
			p.animation.cancel()
		}
		delete(a.thumbnails, id)
	}
}

func (a *desktop) clearThumbnails() {
	for id := range a.thumbnails {
		a.stopThumbnail(id)
	}
}

func (a *desktop) sweepThumbnails(c *ui.Context) {
	for id, p := range a.thumbnails {
		if p.seen+1 < a.mediaFrame || !p.valid(a) || a.windowAway || a.imageOpen {
			a.stopThumbnail(id)
		} else if c.Preferences().ReduceMotion && p.animation != nil {
			p.animation.cancel()
			p.animation = nil
		}
	}
}

// Read only the chosen representation. Imported files never become network
// addresses, and account-bound pickers never populate the public disk cache.
func (a *desktop) newThumbnail(source string, saved *localMediaEntry) *mediaThumbnail {
	p := &mediaThumbnail{source: source, owner: a.localMediaOwner(), auth: a.pass, panel: a.panel, library: saved != nil, kind: a.completion.kind}
	if saved == nil && a.privatePicker.open {
		p.privateID, p.kind = a.privatePicker.id, a.privatePicker.state.kind
	} else if saved == nil {
		if d := a.activePrivateDraft(); d != nil {
			p.privateID, p.kind, p.completion = a.managedChat.room.ID, d.complete.state.kind, true
			if a.panel == "dm" {
				p.privateID = a.dm.selected
			}
		}
	}
	if saved == nil {
		for _, e := range a.localMedia.entries {
			if mediaurl.CanReuse(e.URL, source) {
				copy := e
				saved = &copy
				break
			}
		}
	}
	path := ""
	if saved != nil {
		p.hash, path = saved.Hash, filepath.Join(a.localMedia.root, saved.Hash)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	p.cancel = cancel
	pending := make(chan imageMediaResult, 1)
	p.pending = pending
	client := *mediaClient
	client.Jar = nil
	root := imageCacheRoot()
	if p.privateID != "" {
		root = ""
	}
	hash := p.hash
	go func() {
		defer cancel()
		defer close(pending)
		select {
		case imageMediaWorkers <- struct{}{}:
			defer func() { <-imageMediaWorkers }()
		case <-ctx.Done():
			return
		}
		var raw []byte
		var store func()
		var err error
		if path != "" {
			raw, err = os.ReadFile(path)
			if err == nil && imageCacheName(string(raw)) != hash {
				err = errors.New("缓存校验失败")
			}
		} else {
			raw, store, err = fetchImageBytes(ctx, &client, source, root)
		}
		result := imageMediaResult{err: err}
		if err == nil {
			result = decodeThumbnail(raw)
			if result.err == nil && store != nil {
				store()
			}
		}
		select {
		case pending <- result:
		case <-ctx.Done():
		}
	}()
	return p
}

func decodeThumbnail(raw []byte) (result imageMediaResult) {
	defer func() {
		if recover() != nil {
			result = imageMediaResult{err: errors.New("缩略图解码失败")}
		}
	}()
	if err := validateLocalMedia(raw); err != nil {
		result.err = err
		return
	}
	result.poster, result.err = localMediaBitmap(raw)
	if format, err := animationFormat(raw); err == nil && result.err == nil {
		result.format, result.data = format, raw
	}
	return
}

func (a *desktop) mediaThumbnail(c *ui.Context, source string, saved *localMediaEntry, size float32, fallback string) {
	box := ui.Box(c).Size(size, size).Shrink(0)
	id := box.ID()
	box.OnUnmount(func() { a.stopThumbnail(id) })
	a.ensureLocalMedia()
	// The shipped official catalog consists of static originals. Keep its
	// synchronous offline path and bounded shared cache, including lite fallback.
	if saved == nil {
		if src, found, err := officialImage(source, 128); found {
			a.stopThumbnail(id)
			box.Children(func() { thumbnailPicture(c, src, err, fallback, size) })
			return
		}
	}
	p := a.thumbnails[id]
	if p != nil && (p.source != source || saved != nil && p.hash != saved.Hash || !p.valid(a)) {
		a.stopThumbnail(id)
		p = nil
	}
	if !box.InView() || a.windowAway || a.imageOpen {
		a.stopThumbnail(id)
		return
	}
	if p == nil {
		p = a.newThumbnail(source, saved)
		if !p.valid(a) {
			p.cancel()
			return
		}
		if a.thumbnails == nil {
			a.thumbnails = make(map[uint64]*mediaThumbnail)
		}
		a.thumbnails[id] = p
	}
	p.seen = a.mediaFrame
	if p.pending != nil {
		select {
		case result := <-p.pending:
			p.imageMediaResult, p.pending = result, nil
		default:
			c.After(50 * time.Millisecond)
		}
	}
	if c.Preferences().ReduceMotion && p.animation != nil {
		p.animation.cancel()
		p.animation = nil
	}
	if p.animation == nil && p.format != "" && !c.Preferences().ReduceMotion && p.valid(a) {
		playing := 0
		for _, item := range a.thumbnails {
			if item.animation != nil {
				playing++
			}
		}
		if playing < maxThumbnailAnimations {
			ctx, cancel := context.WithCancel(context.Background())
			pending := make(chan []textStickerFrame, 1)
			data := p.data
			go func() {
				defer close(pending)
				select {
				case imageMediaWorkers <- struct{}{}:
					defer func() { <-imageMediaWorkers }()
				case <-ctx.Done():
					return
				}
				frames, _ := decodeStickerFrames(ctx, data, 128)
				select {
				case pending <- frames:
				case <-ctx.Done():
				}
			}()
			p.animation = &textStickerAnimation{cancel: cancel, pending: pending}
		}
	}
	src := p.poster
	if p.animation != nil {
		if animated := p.animation.frame(c); animated != nil {
			src = animated
		}
	}
	box.Children(func() { thumbnailPicture(c, src, p.err, fallback, size) })
}

func thumbnailPicture(c *ui.Context, src ui.ImageSource, err error, fallback string, size float32) {
	if err != nil {
		font := size
		if fallback == "[贴纸]" || fallback == "[图片]" {
			font = 10
		}
		ui.Text(c, fallback).Fill().FontSize(font)
	} else if src != nil {
		ui.Image(c, src).Label("媒体缩略图").Fill().Fit(ui.Contain)
	}
}

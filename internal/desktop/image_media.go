package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

const imageMediaBytes = 64 << 20
const imageMediaPixels = 64 << 20

// Bound concurrent downloads and decodes, including work cancelled by a scope
// change. Results are delivered to the UI through a single-owner channel.
var imageMediaWorkers = make(chan struct{}, 2)

type imageMediaKey struct {
	source   string
	original bool
}
type imageMediaResult struct {
	poster ui.ImageSource
	data   []byte // Only playable, bounded animations retain their compressed data.
	format string
	err    error
	cost   int64
}
type imageMedia struct {
	imageMediaResult
	scope   *messageRenderScope
	cancel  context.CancelFunc
	pending chan imageMediaResult
	seen    uint64
	readyAt time.Time
}

func fetchImageMedia(ctx context.Context, client *http.Client, source string, original bool, root string) (result imageMediaResult) {
	defer func() {
		if recover() != nil {
			result = imageMediaResult{err: errors.New("图片解码失败，可打开原图查看。")}
		}
	}()
	data, store, err := fetchImageBytes(ctx, client, source, root)
	if err != nil {
		result.err = err
		return
	}
	if err = ctx.Err(); err != nil {
		result.err = err
		return
	}
	result = decodeImageMedia(data, original)
	if result.err == nil && store != nil {
		store()
	}
	return
}

func decodeImageMedia(data []byte, original bool) (result imageMediaResult) {
	var err error
	defer func() {
		if recover() != nil {
			result = imageMediaResult{err: errors.New("图片解码失败")}
		}
	}()
	result.format, err = animationFormat(data)
	if err == nil {
		result.data = data
	} else {
		result.format = ""
	}
	if result.format == "webp" {
		decoder, e := parseWebPAnimation(data)
		if e != nil {
			result.err = e
			return
		}
		frame, e := decoder.Next()
		if e != nil {
			result.err = e
			return
		}
		// The poster owns its pixels; a later player has its own decoder/canvas.
		result.poster = ui.NewBitmap(frame.Image)
	} else {
		if cfg, _, e := image.DecodeConfig(bytes.NewReader(data)); e == nil && (cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > imageMediaPixels) {
			result.err = errors.New("图片像素超过限制，可打开原图查看。")
			return
		}
		side := 2048
		if original {
			side = imageMediaPixels
		}
		result.poster, result.err = ui.DecodeBitmapScaled(data, side)
		if result.err != nil && bytes.Contains(data[:min(len(data), 4096)], []byte("<svg")) {
			result.poster, result.err = ui.DecodeImage(data)
		}
	}
	if result.err != nil {
		result.poster, result.data = nil, nil
		return
	}
	w, h := ui.ImageSize(result.poster)
	result.cost = int64(w)*int64(h)*4 + int64(len(result.data))
	return
}

func (a *desktop) loadImageMedia(c *ui.Context, source string, original bool) *imageMedia {
	a.ensureLocalMedia()
	scope := a.messageScope
	if scope == nil && a.imageOpen && a.imageView.source != "" {
		scope = &messageRenderScope{auth: a.imageView.auth}
		if a.imageView.source == "dm" {
			scope.dm = a.imageView.id
		} else {
			scope.room = a.imageView.id
		}
	}
	key := imageMediaKey{source, original}
	if a.imageMedia == nil {
		a.imageMedia = make(map[imageMediaKey]*imageMedia)
	}
	entry := a.imageMedia[key]
	if entry != nil && (!sameImageScope(entry.scope, scope) || !entry.scope.valid(a)) {
		entry.cancel()
		delete(a.imageMedia, key)
		entry = nil
	}
	if entry == nil {
		for _, saved := range a.localMedia.entries {
			if _, bundled := bundledMedia.manifest.Resources[source]; !bundled && reusableImageRepresentation(saved.URL, source) {
				raw, err := os.ReadFile(filepath.Join(a.localMedia.root, saved.Hash))
				if err == nil && imageCacheName(string(raw)) == saved.Hash && validateLocalMedia(raw) == nil {
					result := decodeImageMedia(raw, original)
					if result.err == nil {
						entry = &imageMedia{imageMediaResult: result, scope: scope, cancel: func() {}, seen: a.mediaFrame}
						a.imageMedia[key] = entry
						return entry
					}
				}
			}
		}
		// WebP posters already have full canvas dimensions. Other formats
		// may have been downscaled and still need an original-size decode.
		if original {
			if preview := a.imageMedia[imageMediaKey{source, false}]; preview != nil && preview.format == "webp" && sameImageScope(preview.scope, scope) {
				preview.seen = a.mediaFrame
				return preview
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		entry = &imageMedia{scope: scope, cancel: cancel, pending: make(chan imageMediaResult, 1)}
		a.imageMedia[key] = entry
		pending := entry.pending
		root := imageCacheRoot()
		if scope != nil {
			// Account-bound attachments must not populate the public disk cache.
			root = ""
		}
		client := mediaClient
		go func() {
			defer cancel()
			select {
			case imageMediaWorkers <- struct{}{}:
				defer func() { <-imageMediaWorkers }()
			case <-ctx.Done():
				pending <- imageMediaResult{err: ctx.Err()}
				return
			}
			pending <- fetchImageMedia(ctx, client, source, original, root)
		}()
	}
	entry.seen = a.mediaFrame
	if entry.pending != nil {
		select {
		case result := <-entry.pending:
			entry.imageMediaResult, entry.pending = result, nil
			entry.readyAt = c.Now()
		default:
			c.After(50 * time.Millisecond)
		}
	}
	return entry
}

// Message sequence numbers do not affect sharing within one conversation.
func sameImageScope(left, right *messageRenderScope) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.auth == right.auth && left.dm == right.dm && left.room == right.room
}

func (a *desktop) forgetImageMedia(source string) {
	for key, entry := range a.imageMedia {
		if key.source == source {
			entry.cancel()
			delete(a.imageMedia, key)
		}
	}
}
func (a *desktop) clearImageMedia() {
	a.clearInlineAnimation()
	for key, entry := range a.imageMedia {
		entry.cancel()
		delete(a.imageMedia, key)
	}
}

func (a *desktop) beginImageMediaFrame(c *ui.Context) {
	a.mediaFrame++
	for key, p := range a.textAnimations {
		if p.visibility.frame+1 < a.mediaFrame || !a.canAutoAnimate(c, p.scope) {
			a.stopTextAnimation(key)
		}
	}
	for id, p := range a.autoAnimations {
		if p.seen+1 < a.mediaFrame || !a.canAutoAnimate(c, p.scope) {
			a.stopAutoAnimation(id)
		}
	}
	if p := a.inlineAnimation; p != nil && (p.seen+1 < a.mediaFrame || p.scope != nil && !p.scope.valid(a) || p.scope == nil && a.panel != "chat" || a.imageOpen || a.windowAway || c.Preferences().ReduceMotion) {
		a.clearInlineAnimation()
	}
	// Retain recently visible previews. Under memory pressure evict oldest
	// offscreen entries first; visible rows must not evict each other forever.
	var held int64
	for key, entry := range a.imageMedia {
		if entry.scope != nil && !entry.scope.valid(a) || entry.pending != nil && entry.seen+1 < a.mediaFrame {
			entry.cancel()
			delete(a.imageMedia, key)
		} else {
			held += entry.cost
		}
	}
	for held > 96<<20 || len(a.imageMedia) > 32 {
		var oldest *imageMedia
		var oldestKey imageMediaKey
		for key, entry := range a.imageMedia {
			if entry.seen+1 < a.mediaFrame && (oldest == nil || entry.seen < oldest.seen) {
				oldest, oldestKey = entry, key
			}
		}
		if oldest == nil {
			break
		}
		held -= oldest.cost
		oldest.cancel()
		delete(a.imageMedia, oldestKey)
	}
}

func (entry *imageMedia) picture(c *ui.Context) ui.Element {
	e := ui.Image(c, entry.poster).Fit(ui.Contain)
	if elapsed := c.Now().Sub(entry.readyAt); !c.Preferences().ReduceMotion && elapsed >= 0 && elapsed < 180*time.Millisecond {
		e.Opacity(float32(elapsed) / float32(180*time.Millisecond))
		c.AnimationFrame()
	}
	return e
}

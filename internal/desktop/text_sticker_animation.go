package desktop

import (
	"context"
	"errors"
	"image"
	"io"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

type textAnimationKey struct {
	element uint64
	rune    int
}
type textStickerVisibility struct{ frame uint64 }
type textStickerFrame struct {
	pixels *image.RGBA
	end    time.Duration
}
type textStickerAnimation struct {
	source     string
	scope      *messageRenderScope
	visibility *textStickerVisibility
	cancel     context.CancelFunc
	pending    <-chan []textStickerFrame
	frames     []textStickerFrame
	bitmap     *ui.Bitmap
	started    time.Time
	current    int
}

// RichText's object painter accepts bitmaps, not Video elements. Keep bounded,
// scaled, immutable frames off the UI thread; only the UI updates its bitmap.
// The decoder retains GIF/APNG/WebP compositing and disposal semantics.
func decodeTextSticker(ctx context.Context, data []byte) ([]textStickerFrame, error) {
	return decodeStickerFrames(ctx, data, 256)
}

func decodeStickerFrames(ctx context.Context, data []byte, side int) (frames []textStickerFrame, err error) {
	defer func() {
		if recover() != nil {
			frames, err = nil, errors.New("行内贴纸解码失败")
		}
	}()
	decoder, err := imageAnimationDecoder(ctx, data)
	if err != nil {
		return nil, err
	}
	if closer, ok := decoder.(io.Closer); ok {
		defer closer.Close()
	}
	var used int
	var end time.Duration
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		frame, err := decoder.Next()
		if err == io.EOF {
			return frames, nil
		}
		if err != nil {
			return nil, err
		}
		bounds := frame.Image.Bounds()
		w, h := bounds.Dx(), bounds.Dy()
		if w <= 0 || h <= 0 {
			return nil, errors.New("行内贴纸尺寸无效")
		}
		scale := min(float64(1), float64(side)/float64(w), float64(side)/float64(h))
		w, h = max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
		used += w * h * 4
		if used > 32<<20 || len(frames) >= 300 {
			return nil, errors.New("行内贴纸超过播放限制")
		}
		pixels := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.ApproxBiLinear.Scale(pixels, pixels.Bounds(), frame.Image, bounds, draw.Src, nil)
		duration := frame.Duration
		if duration <= 0 {
			duration = 100 * time.Millisecond
		}
		end += duration
		frames = append(frames, textStickerFrame{pixels, end})
	}
}

func (a *desktop) stopTextAnimation(key textAnimationKey) {
	if p := a.textAnimations[key]; p != nil {
		p.cancel()
		delete(a.textAnimations, key)
	}
}

func (a *desktop) animateTextStickers(c *ui.Context, element ui.Element, r *renderedMessage) {
	id, scope := element.ID(), a.messageScope
	visible := ui.Local(element, "sticker-visibility", func() map[int]*textStickerVisibility {
		return make(map[int]*textStickerVisibility)
	})
	element.OnUnmount(func() {
		for key := range a.textAnimations {
			if key.element == id {
				a.stopTextAnimation(key)
			}
		}
	})
	// Stable text order decides which images receive the shared player slots.
	indices := make([]int, 0, len(r.objects))
	for at, obj := range r.objects {
		if obj.media != nil && obj.media.format != "" {
			indices = append(indices, at)
		}
	}
	slices.Sort(indices)
	for key, p := range a.textAnimations {
		if key.element == id {
			obj := r.objects[key.rune]
			if obj.media == nil || obj.media.format == "" || p.source != obj.url || !sameImageScope(p.scope, scope) {
				a.stopTextAnimation(key)
			}
		}
	}
	for _, at := range indices {
		obj := r.objects[at]
		v := (*visible)[at]
		if v == nil {
			v = &textStickerVisibility{}
			(*visible)[at] = v
		}
		obj.visibility, obj.frame = v, a.mediaFrame
		key := textAnimationKey{id, at}
		p := a.textAnimations[key]
		if !element.InView() || v.frame == 0 || v.frame+1 < a.mediaFrame || !a.canAutoAnimate(c, scope) {
			a.stopTextAnimation(key)
			p = nil
		} else if p == nil && len(a.autoAnimations)+len(a.textAnimations) < maxAutoAnimations {
			ctx, cancel := context.WithCancel(context.Background())
			pending := make(chan []textStickerFrame, 1)
			data := obj.media.data
			go func() {
				defer close(pending)
				select {
				case imageMediaWorkers <- struct{}{}:
					defer func() { <-imageMediaWorkers }()
				case <-ctx.Done():
					return
				}
				frames, _ := decodeTextSticker(ctx, data)
				select {
				case pending <- frames:
				case <-ctx.Done():
				}
			}()
			p = &textStickerAnimation{source: obj.url, scope: scope, visibility: v, cancel: cancel, pending: pending}
			if a.textAnimations == nil {
				a.textAnimations = make(map[textAnimationKey]*textStickerAnimation)
			}
			a.textAnimations[key] = p
		}
		if p != nil {
			if src := p.frame(c); src != nil {
				obj.source = src
			}
		}
		r.objects[at] = obj
	}
}

func (p *textStickerAnimation) frame(c *ui.Context) ui.ImageSource {
	if p.pending != nil {
		select {
		case frames := <-p.pending:
			p.frames, p.pending, p.started = frames, nil, c.Now()
			if len(frames) > 0 {
				p.bitmap = ui.NewBitmap(frames[0].pixels)
			}
		default:
			c.After(50 * time.Millisecond)
		}
	}
	if len(p.frames) > 0 {
		position := max(time.Duration(0), c.Now().Sub(p.started)) % p.frames[len(p.frames)-1].end
		index := 0
		for p.frames[index].end <= position {
			index++
		}
		if index != p.current {
			p.bitmap.Update(p.frames[index].pixels)
			p.current = index
		}

		if len(p.frames) > 1 {
			c.After(p.frames[index].end - position)
		}
	}
	if p.bitmap == nil {
		return nil
	}
	return p.bitmap
}

package desktop

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"
)

// Each player owns its decoder and frame buffers. Limit simultaneous list
// players, including pending decodes; unmounted/offscreen rows release slots.
const maxAutoAnimations = 4

func (a *desktop) stopAutoAnimation(id uint64) {
	if p := a.autoAnimations[id]; p != nil {
		closeImageAnimation(p.animation)
		delete(a.autoAnimations, id)
	}
}

func (a *desktop) canAutoAnimate(c *ui.Context, scope *messageRenderScope) bool {
	return !a.windowAway && !a.imageOpen && !c.Preferences().ReduceMotion &&
		a.inlineAnimation == nil && scope.valid(a) && (scope != nil || a.panel == "chat")
}

func (a *desktop) autoImageAnimation(c *ui.Context, element ui.Element, source string, entry *imageMedia, stopped bool) *inlineImageAnimation {
	id, scope := element.ID(), a.messageScope
	p := a.autoAnimations[id]
	if p != nil && (p.source != source || !p.scope.valid(a)) {
		a.stopAutoAnimation(id)
		p = nil
	}
	element.OnUnmount(func() { a.stopAutoAnimation(id) })
	if stopped || !element.InView() || !a.canAutoAnimate(c, scope) {
		a.stopAutoAnimation(id)
		return nil
	}
	if p == nil && entry.format != "" && entry.data != nil && len(a.autoAnimations)+len(a.textAnimations) < maxAutoAnimations {
		// Autoplay must never turn a static compressed preview into an original
		// download, nor reread a public cache for an account-bound attachment.
		ctx, cancel := context.WithCancel(context.Background())
		anim := &imageAnimation{cancel: cancel, pending: make(chan imageAnimationResult, 1)}
		data, pending := entry.data, anim.pending
		go func() {
			defer close(pending)
			select {
			case imageMediaWorkers <- struct{}{}:
				defer func() { <-imageMediaWorkers }()
			case <-ctx.Done():
				return
			}
			player, err := decodeImageAnimation(ctx, data)
			select {
			case pending <- imageAnimationResult{player: player, err: err}:
			case <-ctx.Done():
				if player != nil {
					player.Close()
				}
			}
		}()
		p = &inlineImageAnimation{scope: scope, id: id, source: source, animation: anim}
		if a.autoAnimations == nil {
			a.autoAnimations = make(map[uint64]*inlineImageAnimation)
		}
		a.autoAnimations[id] = p
	}
	if p != nil {
		p.seen = a.mediaFrame
		p.animation.pollInline(c)
	}
	return p
}

func (anim *imageAnimation) pollInline(c *ui.Context) {
	if anim.pending == nil {
		return
	}
	select {
	case result := <-anim.pending:
		anim.player, anim.pending = result.player, nil
		if result.err != nil {
			anim.problem = result.err.Error()
		}
	default:
		c.After(50 * time.Millisecond)
	}
}

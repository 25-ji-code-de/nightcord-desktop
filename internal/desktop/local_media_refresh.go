package desktop

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo/ui/netimage"
)

// Only run after the new blob and index are committed. Failed/cancelled updates
// leave both the offline copy and currently displayed images untouched.
func (a *desktop) invalidateLocalMedia(source string) {
	if source == "" {
		return
	}
	for id, p := range a.thumbnails {
		if sameImageResource(source, p.source) {
			a.stopThumbnail(id)
		}
	}
	sources := map[string]bool{source: true}
	for _, width := range []int{480, 960, 1600} {
		sources[mediaURL(source, "", width, false)] = true
	}
	sources[mediaURL(source, "", 0, true)] = true
	for _, original := range originalCacheSources(source) {
		sources[original] = true
	}
	for key := range a.imageMedia {
		if sameImageResource(source, key.source) {
			sources[key.source] = true
			a.forgetImageMedia(key.source)
		}
	}
	for id, p := range a.autoAnimations {
		if sameImageResource(source, p.source) {
			a.stopAutoAnimation(id)
		}
	}
	for key, p := range a.textAnimations {
		if sameImageResource(source, p.source) {
			a.stopTextAnimation(key)
		}
	}
	if p := a.inlineAnimation; p != nil && sameImageResource(source, p.source) {
		closeImageAnimation(p.animation)
		a.inlineAnimation = nil
	}
	if a.imageOpen && sameImageResource(source, a.imageURL) {
		a.clearImageAnimation()
		a.imageView.poster = nil
	}
	for url := range sources {
		// Includes selector thumbnails and the legacy toolkit disk cache.
		netimage.Forget(url)
		forgetImageDisk(url, imageCacheRoot())
	}
}

func (a *desktop) savedImageBytes(source string) []byte {
	if _, bundled := bundledMedia.manifest.Resources[source]; bundled {
		return nil
	}
	for _, saved := range a.localMedia.entries {
		if reusableImageRepresentation(saved.URL, source) {
			raw, err := os.ReadFile(filepath.Join(a.localMedia.root, saved.Hash))
			if err == nil && imageCacheName(string(raw)) == saved.Hash && validateLocalMedia(raw) == nil {
				return raw
			}
		}
	}
	return nil
}

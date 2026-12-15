package desktop

import (
	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
	"github.com/egoist/mygo/ui"
)

// Loading the original is independent of the native 1:1 pixel zoom mode.
// Keep the displayed preview until the replacement has downloaded AND decoded.
type viewerMediaState struct {
	previewURL, originalURL, filename string
	pendingURL, status                string
	downloadKey                       string
	revision, downloadRevision        uint64
	downloading                       bool
	loadedOriginal, failed, loading   bool
}

func (a *desktop) viewerOriginalURL() string {
	if a.imageView.media.originalURL != "" {
		return a.imageView.media.originalURL
	}
	return mediaurl.Original(a.imageURL)
}

func (a *desktop) showOriginalImage() {
	v := &a.imageView
	m := &v.media
	if !a.imageOpen || !a.validPrivateImage() || m.originalURL == "" || m.pendingURL != "" || m.loadedOriginal || m.previewURL == m.originalURL {
		return
	}
	m.revision++
	// Failed bytes are never cached, but clear an earlier failed decode entry.
	a.forgetImageMedia(m.originalURL)
	m.pendingURL, m.status, m.failed, m.loading = m.originalURL, "正在加载原图…", false, true
}

func (a *desktop) loadViewerImage(c *ui.Context) *imageMedia {
	v := &a.imageView
	m := &v.media
	entry := a.loadImageMedia(c, a.imageURL, v.original || m.loadedOriginal)
	if m.pendingURL != "" {
		next := a.loadImageMedia(c, m.pendingURL, true)
		if next.pending != nil {
			return entry
		}
		if next.err != nil {
			m.status, m.failed = "原图暂时无法显示，可重试或下载原图。", true
		} else {
			a.clearImageAnimation()
			v.poster = nil
			a.imageURL = m.pendingURL
			m.loadedOriginal, m.failed, m.status = true, false, ""
			a.resetImageView()
			entry = next
		}
		m.pendingURL, m.loading = "", false
		v.lastActive = c.Now()
		return entry
	}
	wasLoading := m.loading
	m.loading = entry.pending != nil
	if wasLoading && !m.loading {
		v.lastActive = c.Now()
	}
	if !m.failed {
		switch {
		case entry.err != nil:
			m.status, m.failed = "图片加载失败，可查看或下载原图。", true
		case m.loading:
			m.status = "正在加载图片…"
		default:
			m.status = ""
		}
	}
	return entry
}

func (a *desktop) retryViewerImage() {
	a.forgetImageMedia(a.imageURL)
	forgetImageDisk(a.imageURL, imageCacheRoot())
	a.imageView.media.failed = false
	a.imageView.media.revision++
}

// Cancel before dropping view state. Private previews and originals both belong
// to the account/room; public completed images retain the normal bounded cache.
func (a *desktop) releaseViewerMedia() {
	v := &a.imageView
	for _, source := range []string{a.imageURL, v.media.previewURL, v.media.originalURL} {
		for key, entry := range a.imageMedia {
			if key.source == source && (v.source != "" || entry.pending != nil) {
				entry.cancel()
				delete(a.imageMedia, key)
			}
		}
	}
	v.media.pendingURL, v.media.loading = "", false
}

// Existing scoped transfer state also drives the main viewer's status line.
func (a *desktop) viewerDownloadState() (*fileDownload, string) {
	d := a.fileSaves.items[a.imageView.media.downloadKey]
	if d == nil {
		return nil, ""
	}
	if a.imageView.media.downloadRevision != a.imageView.media.revision {
		return d, ""
	}
	if d.choosing || d.busy {
		return d, "正在下载原图…"
	}
	if d.problem != "" {
		return d, "原图下载失败，请重试。"
	}
	if d.saved {
		return d, "原图已下载"
	}
	return d, ""
}

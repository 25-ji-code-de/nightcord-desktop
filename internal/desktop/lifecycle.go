package desktop

import (
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

type uiUpdates struct {
	updates    chan func()
	services   ui.Services
	servicesMu sync.RWMutex
	stop       chan struct{}
	stopOnce   sync.Once
}

func (a *uiUpdates) post(fn func()) {
	select {
	case <-a.stop:
		return
	case a.updates <- fn:
	}
	a.servicesMu.RLock()
	services := a.services
	a.servicesMu.RUnlock()
	services.Invalidate()
}

func (queue *uiUpdates) drain(services ui.Services) {
	queue.servicesMu.Lock()
	queue.services = services
	queue.servicesMu.Unlock()
	for {
		select {
		case update := <-queue.updates:
			update()
		default:
			return
		}
	}
}

func (a *desktop) shutdown() {
	if a.dmConfig.cancel != nil {
		a.dmConfig.cancel()
	}
	a.stopOnce.Do(func() {
		a.background.quitting = true
		a.closeDesktopIntegration()
		if a.localMedia.cancel != nil {
			a.localMedia.cancel()
		}
		if a.background.tray != nil {
			a.background.tray.Destroy()
			a.background.tray = nil
		}
		a.systemNotices.closing = true
		a.resetSystemNoticeDelivery()
		a.clearUpload()
		a.clearFileDownloads()
		a.clearImageAnimation()
		a.clearImageMedia()
		audio := a.attachmentAudio
		a.clearAttachmentAudio()
		if audio != nil {
			select {
			case <-audio.done:
			case <-time.After(2 * time.Second):
			}
		}
		a.resetAlertFeedback()
		a.drainDMReads()
		a.cancelOAuth()
		a.closeAccountFeatures()
		if a.browser != nil {
			a.browser.close()
			a.browser = nil
		}
		a.captureReading()
		a.persist()
		close(a.stop)
		if a.aiCancel != nil {
			a.aiCancel()
		}
		if a.voice != nil {
			a.voice.close()
		}
		if a.client != nil {
			a.client.close()
		}
	})
}

package desktop

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

type fileSaveState struct {
	items  map[string]*fileDownload
	picker func(string) (string, error)
	client *http.Client
	reveal func(string) error
}
type fileDownload struct {
	dmID                                    string
	key, source, name, public, room, server string
	auth                                    *passSession
	scope                                   *messageRenderScope
	target, problem                         string
	trigger                                 ui.Handle
	choosing, busy, saved                   bool
	cancel                                  context.CancelFunc
	done                                    chan struct{}
	mu                                      sync.Mutex
	received, total                         int64
	staged                                  string
	err                                     error
	inferName, preparing                    bool
	response                                *http.Response // guarded by mu until consumed by the worker
	responseContext                         context.Context
}

func (d *fileDownload) valid(a *desktop) bool {
	if d.auth != a.pass || d.server != a.serverURL {
		return false
	}
	if d.dmID != "" {
		cv := a.dmSelected()
		return a.dm.auth == d.auth && cv != nil && !cv.Hidden && cv.ID == d.dmID
	}
	if d.scope != nil {
		return a.managedChat.auth == d.auth && a.managedChat.room.ID == d.room && !a.managedChat.blocked && !a.managedChat.visibilityRequired
	}
	return a.activeScope == d.public && a.roomName == d.room
}
func (d *fileDownload) discard() {
	if d.cancel != nil {
		d.cancel()
	}
	d.mu.Lock()
	staged := d.staged
	d.staged = ""
	response := d.response
	d.response = nil
	d.mu.Unlock()
	if response != nil {
		response.Body.Close()
	}
	if staged != "" {
		_ = os.Remove(staged)
	}
}
func (a *desktop) clearFileDownloads() {
	for _, d := range a.fileSaves.items {
		d.discard()
	}
	a.fileSaves.items = nil
}
func (a *desktop) clearManagedFileDownloads() {
	for key, d := range a.fileSaves.items {
		if d.scope != nil {
			d.discard()
			delete(a.fileSaves.items, key)
		}
	}
}
func (a *desktop) prepareImageDownload(d *fileDownload, picker func(string) (string, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	d.cancel, d.responseContext, d.preparing = cancel, ctx, true
	client, source, name := imageDownloadClient(a.fileSaves.client), d.source, d.name
	go func() {
		res, err := openFileDownload(ctx, client, source)
		if err == nil {
			name = originalDownloadName(name, res.Header.Get("Content-Disposition"), res.Header.Get("Content-Type"))
			d.mu.Lock()
			if ctx.Err() != nil {
				res.Body.Close()
				err = ctx.Err()
			} else {
				d.response = res
			}
			d.mu.Unlock()
		}
		a.post(func() {
			if a.fileSaves.items[d.key] != d || !d.valid(a) {
				d.discard()
				return
			}
			d.preparing = false
			if err != nil {
				d.discard()
				d.choosing, d.problem = false, err.Error()
				return
			}
			d.name = name
			a.pickDownloadTarget(d, picker)
		})
	}()
}

func (a *desktop) startFileDownload(d *fileDownload) {
	if a.fileSaves.items[d.key] != d || !d.valid(a) || d.target == "" {
		return
	}

	busy := 0
	for _, other := range a.fileSaves.items {
		if other != d && (other.busy || other.choosing) {
			busy++
			if other.target != "" && filepath.Clean(other.target) == filepath.Clean(d.target) {
				d.discard()
				d.problem = "已有下载正在写入此位置，请选择其它文件名。"
				return
			}
		}
	}
	if busy >= 4 {
		d.discard()
		d.problem = "已有 4 个文件正在保存，请稍后重试。"
		return
	}
	d.mu.Lock()
	response := d.response
	d.response = nil
	d.mu.Unlock()
	ctx, cancel := d.responseContext, d.cancel
	if response == nil {
		d.discard()
		ctx, cancel = context.WithTimeout(context.Background(), 30*time.Minute)
	}
	d.responseContext = nil
	d.cancel, d.done, d.busy, d.saved, d.problem = cancel, make(chan struct{}), true, false, ""
	d.mu.Lock()
	d.received, d.total, d.err = 0, -1, nil
	d.mu.Unlock()
	client := fileDownloadClient(a.fileSaves.client)
	if d.inferName {
		client = imageDownloadClient(a.fileSaves.client)
	}
	go func() {
		defer close(d.done)
		progress := func(received, total int64) { d.mu.Lock(); d.received, d.total = received, total; d.mu.Unlock() }
		var staged string
		var err error
		if response != nil {
			defer response.Body.Close()
			staged, err = downloadResponseStage(ctx, response, d.target, progress)
		} else {
			staged, err = downloadFileStage(ctx, client, d.source, d.target, progress)
		}
		d.mu.Lock()
		// Cancel and publication share this lock. Neither a queued result nor a
		// late network response can orphan a temporary file after leaving the room.
		if ctx.Err() != nil {
			if staged != "" {
				_ = os.Remove(staged)
			}
			d.err = ctx.Err()
		} else {
			d.staged, d.err = staged, err
		}
		d.mu.Unlock()
		a.servicesMu.RLock()
		services := a.services
		a.servicesMu.RUnlock()
		services.Invalidate()
	}()
}
func (a *desktop) pollFileDownloads(c *ui.Context) {
	for key, d := range a.fileSaves.items {
		if !d.valid(a) {
			d.discard()
			delete(a.fileSaves.items, key)
			continue
		}
		if !d.busy {
			continue
		}
		select {
		case <-d.done:
			d.busy = false
			d.mu.Lock()
			staged, err := d.staged, d.err
			d.staged = ""
			d.mu.Unlock()
			if d.cancel != nil {
				d.cancel()
			}
			if err == nil && staged != "" {
				err = os.Rename(staged, d.target)
				_ = os.Remove(staged)
			}
			if err != nil {
				d.problem = "下载未完成，已有文件未被覆盖，可重试。"
				if staged == "" && !errors.Is(err, context.Canceled) {
					d.problem = err.Error()
				}
				continue
			}
			d.saved = true
			if c != nil {
				c.Toast("已保存：" + filepath.Base(d.target))
			}
		default:
			schedulePoll(c, 100*time.Millisecond)
		}
	}
}

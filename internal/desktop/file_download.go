package desktop

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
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
func fileSaveName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.Trim(name, " .")
	if name == "" {
		return "文件"
	}
	// Windows device names remain reserved even when they have an extension.
	stem := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" || len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9' {
		name = "_" + name
	}
	if len(name) > 220 {
		ext := filepath.Ext(name)
		if len(ext) > 32 {
			ext = ""
		}
		base := strings.TrimSuffix(name, ext)
		for len(base)+len(ext) > 220 {
			_, size := utf8.DecodeLastRuneInString(base)
			base = base[:len(base)-size]
		}
		name = base + ext
	}
	return name
}
func (a *desktop) fileDownloadKey(source string, scope *messageRenderScope) string {
	room, owner := a.roomName, a.activeScope
	if scope != nil {
		room = scope.room
		if scope.auth != nil {
			owner = scope.auth.profile.ID
		}
	}
	return scopeKey(a.serverURL, "download:"+room+":"+source, owner)
}
func (a *desktop) chooseFileDownload(c *ui.Context, source, name string, scope *messageRenderScope, trigger ...ui.Handle) {
	a.chooseScopedFileDownload(c, source, name, scope, "", trigger...)
}
func (a *desktop) scopedFileDownloadKey(source string, scope *messageRenderScope, dmID string) string {
	if dmID != "" && a.pass != nil {
		return scopeKey(a.serverURL, "dm-download:"+dmID+":"+source, a.pass.profile.ID)
	}
	return a.fileDownloadKey(source, scope)
}
func (a *desktop) chooseScopedFileDownload(c *ui.Context, source, name string, scope *messageRenderScope, dmID string, trigger ...ui.Handle) {
	a.chooseScopedDownload(c, source, name, scope, dmID, false, trigger...)
}

func (a *desktop) chooseScopedDownload(c *ui.Context, source, name string, scope *messageRenderScope, dmID string, inferName bool, trigger ...ui.Handle) {
	if dmID != "" {
		cv := a.dmSelected()
		if a.pass == nil || a.dm.auth != a.pass || cv == nil || cv.Hidden || cv.ID != dmID {
			return
		}
	}
	if !scope.valid(a) {
		return
	}
	if _, err := browserURL(source); err != nil {
		c.Toast("文件地址无效")
		return
	}
	key := a.scopedFileDownloadKey(source, scope, dmID)
	if old := a.fileSaves.items[key]; old != nil && (old.busy || old.choosing) {
		return
	}
	busy := 0
	for _, d := range a.fileSaves.items {
		if d.busy || d.choosing {
			busy++
		}
	}
	if busy >= 4 {
		c.Toast("已有 4 个文件正在保存，请稍后再试。")
		return
	}
	picker := a.fileSaves.picker
	if picker == nil {
		parent, ok := a.window.(*mygo.Window)
		if !ok {
			c.Toast("保存窗口尚未准备好")
			return
		}
		picker = func(name string) (string, error) {
			return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: parent, Title: "保存文件", DefaultPath: name, ButtonLabel: "保存"})
		}
	}
	if a.fileSaves.items == nil {
		a.fileSaves.items = map[string]*fileDownload{}
	}
	if len(a.fileSaves.items) >= 32 {
		for k, d := range a.fileSaves.items {
			if !d.busy && !d.choosing {
				delete(a.fileSaves.items, k)
			}
		}
	}
	if old := a.fileSaves.items[key]; old != nil {
		old.discard()
	}
	d := &fileDownload{inferName: inferName, dmID: dmID, key: key, source: source, name: name, auth: a.pass, server: a.serverURL, scope: scope, room: a.roomName, public: a.activeScope, choosing: true}
	if scope != nil {
		d.room = scope.room
	}
	if len(trigger) > 0 {
		d.trigger = trigger[0]
	}
	a.fileSaves.items[key] = d
	if inferName {
		a.prepareImageDownload(d, picker)
	} else {
		a.pickDownloadTarget(d, picker)
	}
}

func (a *desktop) pickDownloadTarget(d *fileDownload, picker func(string) (string, error)) {
	name := d.name
	go func() {
		target, err := picker(fileSaveName(name))
		a.post(func() {
			if a.fileSaves.items[d.key] != d || !d.valid(a) {
				d.discard()
				return
			}
			d.choosing = false
			if err != nil {
				d.discard()
				d.problem = "无法选择保存位置，请重试。"
				return
			}
			if target == "" {
				d.discard()
				delete(a.fileSaves.items, d.key)
				d.trigger.Focus()
				return
			}
			d.target = target
			a.startFileDownload(d)
		})
	}()
}

// Fetch headers only once, then let the existing scoped download machinery
// stream the unchanged original bytes into its atomic destination staging file.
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
func (a *desktop) fileDownloadStatus(c *ui.Context, source string, scope *messageRenderScope) {
	a.scopedFileDownloadStatus(c, source, scope, "")
}
func (a *desktop) scopedFileDownloadStatus(c *ui.Context, source string, scope *messageRenderScope, dmID string) {
	d := a.fileSaves.items[a.scopedFileDownloadKey(source, scope, dmID)]
	if d == nil {
		return
	}
	ui.Column(c.Key("download-state")).Label("文件保存状态 "+d.name).FillWidth().MaxWidth(476).MinWidth(0).Gap(6).Padding(8, 10).Margin(0, 0, 6, 0).Radius(a.radius(6)).Background(a.settingsPanelColor()).Children(func() {
		label := "等待选择保存位置…"
		if d.preparing {
			label = "正在获取原文件信息…"
		}
		d.mu.Lock()
		received, total := d.received, d.total
		d.mu.Unlock()
		if d.busy {
			label = "已下载 " + humanBytes(received)
			if total >= 0 {
				label += " / " + humanBytes(total)
			}
		}
		if d.saved {
			label = "已保存：" + filepath.Base(d.target)
		}
		if d.problem != "" {
			label = d.problem
		}
		ui.Text(c, label).Role(ui.RoleStatus).FontSize(12).LineHeight(1.6).Wrap().TextColor(a.theme.TextMuted)
		if d.busy {
			value := float64(-1)
			if total > 0 {
				value = min(1, float64(received)/float64(total))
			}
			ui.Progress(c, value).Label("文件下载进度").Height(4).FillWidth()
		}
		ui.Row(c).Wrap().Gap(6).Children(func() {
			if d.busy || d.choosing {
				ui.Button(c, "取消下载").Label("取消下载 " + d.name).Height(28).OnClick(func() { a.dismissFileDownload(c, d) })
			} else {
				if d.problem != "" {
					if d.target != "" {
						ui.Button(c, "重试").Label("重试下载 " + d.name).Height(28).OnClick(func() { a.startFileDownload(d) })
					}
					ui.Button(c, "重新选择位置").Label("重新选择保存位置 " + d.name).Height(28).OnClick(func() { a.chooseScopedDownload(c, source, d.name, scope, d.dmID, d.inferName, d.trigger) })
				}
				if d.saved {
					ui.Button(c, "在文件夹中显示").Label("显示已保存文件 " + d.name).Height(28).OnClick(func() {
						reveal := a.fileSaves.reveal
						if reveal == nil {
							reveal = func(path string) error { mygo.Shell.ShowItemInFolder(path); return nil }
						}
						if err := reveal(d.target); err != nil {
							c.Toast("无法打开保存位置。")
						}
					})
				}
				ui.Button(c, "关闭").Label("关闭下载提示 " + d.name).Height(28).OnClick(func() { a.dismissFileDownload(c, d) })
			}
		})
	})
}

func (a *desktop) dismissFileDownload(c *ui.Context, d *fileDownload) {
	d.discard()
	delete(a.fileSaves.items, d.key)
	if d.valid(a) {
		d.trigger.Focus(c)
	}
}

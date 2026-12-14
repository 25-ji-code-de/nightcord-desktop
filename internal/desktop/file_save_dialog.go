package desktop

import (
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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

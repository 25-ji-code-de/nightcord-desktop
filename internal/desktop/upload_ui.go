package desktop

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type attachmentUpload struct {
	client                                          *http.Client
	base                                            string
	done                                            chan struct{}
	cancel                                          context.CancelFunc
	scope, path, kind, name, draft, result, problem string
	start, end                                      int
	busy, inserted                                  bool
	mu                                              sync.Mutex
	progress                                        uploadProgress
	clipboardPNG                                    []byte // immutable; retained for an explicit retry
	placeholder, placeholderDraft, replaced         string
}

func (a *desktop) clearUpload() {
	a.attachmentInput = nil
	a.attachmentInputNotice = ""
	if a.upload != nil {
		a.upload.cancel()
		a.removeUploadPlaceholder(a.upload)
		a.upload = nil
	}
}

func (a *desktop) newUpload(kind string) *attachmentUpload {
	a.clearUpload()
	u := &attachmentUpload{scope: a.activeScope, kind: kind, draft: a.draft, start: a.completionStart, end: a.completionEnd, busy: true, cancel: func() {}, progress: uploadProgress{stage: "choose"}}
	a.upload = u
	return u
}

func (a *desktop) pickAttachment(kind string) {
	a.attachmentOpen = false
	if a.uploadOccupied() {
		return
	}
	u := a.newUpload(kind)
	go func() {
		filter := []mygo.FileFilter(nil)
		if kind == "图片" {
			filter = []mygo.FileFilter{{Name: "图片", MIMETypes: []string{"image/*"}}}
		}
		if kind == "音乐" {
			filter = []mygo.FileFilter{{Name: "音乐", MIMETypes: []string{"audio/*"}}}
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择" + kind, Filters: filter})
		a.post(func() {
			if a.upload != u || a.activeScope != u.scope {
				return
			}
			if err != nil {
				u.busy, u.problem = false, "选择文件失败："+err.Error()
				return
			}
			if len(paths) == 0 {
				a.clearUpload()
				return
			}
			a.startUpload(u, paths[0], &http.Client{Timeout: 15 * time.Minute}, "https://storage.nightcord.de5.net")
		})
	}()
}

func (a *desktop) startUpload(u *attachmentUpload, path string, client *http.Client, base string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	u.cancel, u.path, u.name, u.busy = cancel, path, filepath.Base(path), true
	u.client, u.base, u.done = client, base, make(chan struct{})
	u.progress = uploadProgress{stage: "prepare"}
	a.beginUploadPlaceholder(u)
	token, oauth := a.accessToken, a.oauth
	go func() {
		defer close(u.done)
		defer cancel()
		var err error
		if oauth != nil {
			token, err = oauth.access(ctx)
		}
		var result string
		if err == nil {
			result, err = uploadAttachmentSource(ctx, client, base, path, u.kind, token, u.clipboardPNG, func(p uploadProgress) { u.mu.Lock(); u.progress = p; u.mu.Unlock() })
		}
		a.post(func() {
			if a.upload != u || a.activeScope != u.scope {
				return
			}
			u.busy = false
			if err != nil {
				a.removeUploadPlaceholder(u)
				u.problem = "上传未完成，可重新上传。"
				return
			}
			u.result = result
			u.clipboardPNG = nil
			// Replace the live marker even when the surrounding draft changed.
			// Deleted or duplicated markers require an explicit insertion.
			if u.placeholder != "" || a.draft == u.draft {
				a.insertUploaded(u, false, nil)
			}
		})
	}()
}

func (a *desktop) insertUploaded(u *attachmentUpload, current bool, c *ui.Context) {
	if a.upload != u || a.activeScope != u.scope || u.result == "" || u.inserted {
		return
	}
	if u.placeholder != "" {
		if start, end, ok := u.placeholderRange(a.draft); ok {
			if !a.replaceUploadPlaceholder(u.result, start, end) {
				u.problem = "插入后超过 256 字符，请缩短草稿或复制附件代码。"
				return
			}
			u.inserted, u.problem, u.placeholder = true, "", ""
			a.persist()
			if c != nil {
				a.composer.Focus(c)
			}
			return
		}
		if !current {
			return
		}
		if strings.Contains(a.draft, u.placeholder) {
			u.problem = "上传占位文本重复，请只保留一处，或删除后插入附件。"
			return
		}
	}
	start, end := u.start, u.end
	if current {
		start, end = a.completionStart, a.completionEnd
	}
	r := []rune(a.draft)
	start, end = max(0, min(start, len(r))), max(0, min(end, len(r)))
	end = max(start, end)
	next := string(r[:start]) + u.result + string(r[end:])
	if utf16Length(next) > 256 {
		u.problem = "插入后超过 256 字符，请缩短草稿或复制附件代码。"
		return
	}
	a.draft = next
	caret := start + len([]rune(u.result))
	a.pendingCaret = &caret
	a.pendingSelection = nil
	u.inserted, u.problem, u.placeholder = true, "", ""
	if a.connectionError == uploadPendingNotice {
		a.connectionError = ""
	}
	a.persist()
	if c != nil {
		a.composer.Focus(c)
	}
}

func (a *desktop) uploadPanel(c *ui.Context) {
	u := a.upload
	if u == nil {
		return
	}
	if a.activeScope != u.scope {
		a.clearUpload()
		return
	}
	u.mu.Lock()
	p := u.progress
	u.mu.Unlock()
	if u.busy {
		c.After(100 * time.Millisecond)
	}
	ui.Column(c.Key("upload-status")).Label("附件上传状态").FillWidth().Padding(8, 12).Gap(6).Radius(a.radius(8)).Background(a.colors.navigation).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			name := u.name
			if name == "" {
				name = "选择附件…"
			}
			ui.Text(c, name).FontSize(12).SingleLine().Tooltip(name).Grow(1).MinWidth(0)
			if u.busy {
				ui.Button(c, "取消上传").Height(28).OnClick(func() { a.clearUpload(); a.composer.Focus(c) })
			} else {
				if u.result != "" {
					if !u.inserted {
						ui.Button(c, "插入附件").Height(28).OnClick(func() { a.insertUploaded(u, true, c) })
					}
					ui.Button(c, "复制附件代码").Height(28).OnClick(func() { c.Services().WriteClipboard(u.result); c.Toast("已复制附件代码") })
				} else if u.path != "" {
					ui.Button(c, "重新上传").Height(28).OnClick(func() {
						next := a.newUpload(u.kind)
						next.clipboardPNG = u.clipboardPNG
						a.startUpload(next, u.path, u.client, u.base)
					})
				}
				ui.Button(c, "关闭上传提示").Height(28).OnClick(a.clearUpload)
			}
		})
		label := map[string]string{"choose": "等待选择文件", "prepare": "正在准备上传…", "transfer": "正在传输…", "finalize": "传输完成，正在确认保存…", "done": "上传完成"}[p.stage]
		value := float64(-1)
		if p.total > 0 && p.stage == "transfer" {
			value = min(.92, float64(p.sent)/float64(p.total)*.92)
			label = fmt.Sprintf("已传输 %s / %s", humanBytes(p.sent), humanBytes(p.total))
		}
		if p.stage == "finalize" {
			value = .92
		}
		if u.result != "" {
			value = 1
			label = "已上传，可插入当前草稿"
			if u.inserted {
				label = "已插入草稿，尚未发送"
			}
		}
		if u.problem != "" {
			label = u.problem
		}
		ui.Text(c, label).FontSize(11).Wrap().TextColor(a.theme.TextMuted)
		if u.busy || u.result != "" {
			ui.Progress(c, value).Label("上传进度").FillWidth().Height(4)
		}
	})
}

func humanBytes(n int64) string {
	if n >= 1<<30 {
		return fmt.Sprintf("%.1f GiB", float64(n)/(1<<30))
	}
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

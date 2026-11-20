package desktop

import (
	"context"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (a *desktop) composerTools(c *ui.Context) {
	if a.attachmentOpen {
		ui.Column(c.Key("attachment-tools")).Label("上传附件").Width(180).AlignSelf(ui.End).Padding(6).Radius(a.radius(6)).Background(a.colors.navigation).Children(func() {
			for _, kind := range []string{"图片", "音乐", "文件"} {
				ui.Button(c, kind).Height(40).OnClick(func() { a.pickAttachment(kind) })
			}
		})
	}
	if a.uploading {
		ui.Text(c, "正在上传附件…").FontSize(12).TextColor(a.theme.TextMuted)
	}
}
func (a *desktop) insertDraft(value string, c *ui.Context) {
	r := []rune(a.draft)
	start, end := min(a.completionStart, len(r)), min(a.completionEnd, len(r))
	start = max(0, start)
	end = max(start, end)
	next := string(r[:start]) + value + string(r[end:])
	if utf16Length(next) > 256 {
		a.connectionError = "插入后会超过 256 个字符，草稿未修改。"
		return
	}
	a.draft = next
	caret := start + len([]rune(value))
	a.pendingCaret = &caret
	a.composer.Focus(c)
}
func (a *desktop) pickAttachment(kind string) {
	a.attachmentOpen = false
	if a.uploading {
		return
	}
	token, oauth, scope := a.accessToken, a.oauth, a.activeScope
	a.uploading = true
	go func() {
		filter := []mygo.FileFilter(nil)
		if kind == "图片" {
			filter = []mygo.FileFilter{{Name: "图片", MIMETypes: []string{"image/*"}}}
		}
		if kind == "音乐" {
			filter = []mygo.FileFilter{{Name: "音乐", MIMETypes: []string{"audio/*"}}}
		}
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择" + kind, Filters: filter})
		if err != nil {
			a.post(func() { a.uploading = false; a.connectionError = err.Error() })
			return
		}
		if len(paths) == 0 {
			a.post(func() { a.uploading = false })
			return
		}
		if oauth != nil {
			token, err = oauth.access(context.Background())
			if err != nil {
				a.post(func() { a.uploading = false; a.connectionError = err.Error() })
				return
			}
		}
		result, err := uploadAttachment(paths[0], kind, token)
		a.post(func() {
			a.uploading = false
			if err != nil {
				a.connectionError = "上传失败：" + err.Error()
				return
			}
			if a.activeScope != scope {
				a.connectionError = "上传已完成，已复制附件代码；当前身份已切换。"
				a.services.WriteClipboard(result)
				return
			}
			if utf16Length(a.draft+result) > 256 {
				a.connectionError = "附件已上传，已复制附件代码；请缩短草稿后粘贴。"
				a.services.WriteClipboard(result)
				return
			}
			a.draft += result
			a.persist()
		})
	}()
}

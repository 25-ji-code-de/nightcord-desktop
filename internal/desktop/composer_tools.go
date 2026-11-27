package desktop

import (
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
	a.uploadPanel(c)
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

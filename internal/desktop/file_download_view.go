package desktop

import (
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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

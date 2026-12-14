package desktop

import (
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) localMediaSettings(c *ui.Context) {
	a.ensureLocalMedia()
	l := &a.localMedia
	ui.Text(c, "按服务器与用户隔离。选用的表情和贴纸自动保存离线副本；已有代码按原协议发送。本地导入图片仅保存在设备，分享前需明确上传。单文件 8 MiB，每用户 128 MiB，全部用户合计 512 MiB，最多 512 项。删除只影响本地副本。").Wrap().FontSize(13).LineHeight(1.6)
	ui.TextInput(c, &l.query).Label("搜索本地媒体").Placeholder("搜索名称或分组").FillWidth().Margin(12, 0)
	ui.TextInput(c, &l.group).Label("本地媒体分组").Placeholder("导入／移动到分组").FillWidth()
	ui.Row(c).Wrap().Gap(8).Margin(12, 0).Children(func() {
		ui.Button(c, "导入图片").Disabled(l.busy).OnClick(a.importLocalMedia)
		if l.busy {
			ui.Button(c, "取消缓存").OnClick(a.cancelLocalMediaJob)
		}
	})
	if l.problem != "" {
		ui.Text(c, l.problem).Wrap().FontSize(13)
	}
	if l.status != "" {
		ui.Text(c, l.status).Wrap().FontSize(13).Role(ui.RoleStatus)
	}
	rows := append([]localMediaEntry{}, l.entries...)
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Group < rows[j].Group })
	for _, e := range rows {
		if !strings.Contains(strings.ToLower(e.Name+e.Group), strings.ToLower(l.query)) {
			continue
		}
		key := e.ID
		if e.URL != "" {
			// Updating bytes changes their hash, not the row's keyboard identity.
			key = e.URL
		}
		ui.Column(c.Key(key)).FillWidth().Padding(12).Gap(8).Border(1, a.settingsDividerColor()).Margin(0, 0, 8, 0).Children(func() {
			ui.Row(c).Gap(12).Children(func() {
				a.mediaThumbnail(c, e.URL, &e, 56, "[图片]")
				ui.Text(c, e.Name+" · "+e.Group).Wrap().Grow(1).MinWidth(0)
			})
			ui.Row(c).Wrap().Gap(8).Children(func() {
				if e.Token != "" {
					ui.Button(c, "插入草稿").OnClick(func() { a.insertLocalMedia(e) })
				} else {
					ui.Button(c, "上传到当前聊天").Disabled(a.panel != "chat" || a.managedChat.auth != nil || a.upload != nil).OnClick(func() {
						u := a.newUpload("图片")
						a.startUpload(u, filepath.Join(l.root, e.Hash), &http.Client{Timeout: 15 * time.Minute}, "https://storage.nightcord.de5.net")
						a.settingsOpen = false
					})
				}
				if e.URL != "" {
					label := "更新离线副本"
					if _, bundled := bundledMedia.manifest.Resources[e.URL]; bundled {
						label = "恢复内置副本"
					}
					ui.Button(c, label).Disabled(l.busy).OnClick(func() { a.refreshLocalMedia(e) })
				}
				ui.Button(c, "移动分组").OnClick(func() {
					group := strings.TrimSpace(l.group)
					if group == "" || utf16Length(group) > 32 {
						l.problem = "分组名称需为 1–32 字符"
						return
					}
					rows := append([]localMediaEntry{}, l.entries...)
					for i := range rows {
						if rows[i].ID == e.ID {
							rows[i].Group = group
						}
					}
					if err := l.saveIndex(rows); err != nil {
						l.problem = err.Error()
					}
				})
				ui.Button(c, "删除本地副本").OnClick(func() {
					if err := l.remove(e.ID); err != nil {
						l.problem = err.Error()
					} else {
						a.invalidateLocalMedia(e.URL)
					}
				})
			})
		})
	}
}

package desktop

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func fileCardMeta(desc map[string]string, name string) string {
	var parts []string
	ext := strings.TrimPrefix(strings.ToUpper(path.Ext(name)), ".")
	if ext != "" && len([]rune(ext)) <= 10 {
		parts = append(parts, ext)
	}
	if size, err := strconv.ParseFloat(desc["size"], 64); err == nil && size >= 0 && !math.IsInf(size, 0) && !math.IsNaN(size) {
		if size >= 1024*1024 {
			parts = append(parts, fmt.Sprintf("%.1f GB", size/(1024*1024)))
		} else if size >= 1024 {
			parts = append(parts, fmt.Sprintf("%.1f MB", size/1024))
		} else {
			parts = append(parts, fmt.Sprintf("%g kB", size))
		}
	}
	if len(parts) == 0 {
		return "文件"
	}
	return strings.Join(parts, " · ")
}

func (a *desktop) fileCard(c *ui.Context, p sekaiPart) {
	source := safeResource(p.text, "files")
	if source == "" {
		ui.Text(c, p.raw)
		return
	}
	title := p.desc["name"]
	if title == "" {
		if u, err := url.Parse(source); err == nil {
			title = path.Base(u.Path)
		}
		if title == "" || title == "/" || title == "." {
			title = "文件"
		}
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(p.desc["type"])), "audio/") {
		a.audioCard(c, p, source, title)
		return
	}
	ui.Column(c).Label("文件附件 "+title).MaxWidth(400).FillWidth().Padding(12).Gap(8).Radius(a.radius(8)).Background(alpha(a.colors.navigation, .4)).Border(1, alpha(a.theme.Text, .1)).Transition(hoverMotion(140)).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Box(c).Size(36, 40).Shrink(0).Radius(a.radius(5)).Background(alpha(a.theme.Accent, .15)).Center().Children(func() { ui.Icon(c, icons["attachment"]).Size(22, 22).TextColor(a.theme.Accent) })
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				a.webLink(c, title, source).Tooltip(title).FontSize(14).FontWeight(600).TextColor(a.theme.Accent).MaxWidthPercent(100).SingleLine()
				ui.Text(c, fileCardMeta(p.desc, title)).Tooltip(p.desc["type"]).FontSize(11).TextColor(a.theme.TextMuted)
			})
		})
		if p.desc["desc"] != "" {
			ui.Text(c, p.desc["desc"]).FontSize(12).Wrap().MaxLines(3).TextColor(a.theme.TextMuted)
		}
		ui.Row(c).Gap(8).Children(func() {
			a.webLink(c, "打开", source).FontSize(12)
			ui.Button(c, "复制链接").Label("复制文件链接 " + title).Height(28).FontSize(12).OnClick(func() { c.Services().WriteClipboard(source); c.Toast("已复制文件链接") })
		})
	})
}

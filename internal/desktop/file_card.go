package desktop

import (
	"fmt"
	"math"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func fileCardMeta(desc map[string]string, name string) string {
	if size, err := strconv.ParseFloat(desc["size"], 64); err == nil && size >= 0 && !math.IsInf(size, 0) && !math.IsNaN(size) {
		if size >= 1024 {
			return fmt.Sprintf("%.1f MB", size/1024)
		}
		return fmt.Sprintf("%g kB", size)
	}
	return strings.ToUpper(fileExtension(name))
}

func fileExtension(name string) string {
	parts := strings.Split(name, ".")
	return strings.ToLower(parts[len(parts)-1])
}
func fileCardIcon(name string) *ui.SVG {
	ext := fileExtension(name)
	for _, group := range []struct{ kind, extensions string }{
		{"audio", "mp3 wav ogg flac m4a aac"}, {"image", "jpg jpeg png gif webp bmp svg"},
		{"code", "json js html css py cpp c java ts txt md"}, {"archive", "zip rar 7z tar gz"},
	} {
		for _, match := range strings.Fields(group.extensions) {
			if ext == match {
				return icons["file-"+group.kind]
			}
		}
	}
	return icons["file-default"]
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

	ui.Column(c).FillWidth().MinWidth(0).Children(func() {
		a.fileAttachmentCard(c, p, source, title)
		a.fileDownloadStatus(c, source, a.messageScope)
	})
}
func (a *desktop) fileAttachmentCard(c *ui.Context, p sekaiPart, source, title string) {
	scope := a.messageScope
	width, _ := c.Size()
	optIn := a.paletteName == "indigo" || a.paletteName == "plum-orchid"
	iconBG, iconInk := ui.RGBA(167, 139, 250, .15), ui.Hex("#A78BFA")
	nameInk, metaInk, actionInk := ui.Hex("#EEEEEE"), ui.RGBA(136, 136, 136, .55), ui.RGBA(136, 136, 136, .33)
	attachment := ui.Hex("#515687")
	if optIn {
		iconBG, iconInk = alpha(a.settingsPanelColor(), .25), a.colors.icon
		nameInk, metaInk = a.theme.Text, ui.Hex("#D0D5ED")
		if a.paletteName == "plum-orchid" {
			attachment, metaInk = ui.Hex("#362B47"), ui.Hex("#C2B8D3")
		}
		actionInk = metaInk
	}
	nameWidth, _ := c.MeasureText(0, ui.Span{Text: title, Font: a.theme.Font, Size: messageFontSize(c) * .95, Weight: 600})
	card := ui.Row(c).Label("文件附件 "+title).AlignSelf(ui.Start).Width(min(float32(476), max(float32(326), nameWidth+130))).MinWidth(0).MaxWidthPercent(100).Padding(12).Margin(0, 0, 6, 0).Gap(14).AlignItems(ui.Center).Radius(a.radius(8)).Gradient(ui.RGBA(255, 255, 255, .06), ui.RGBA(255, 255, 255, .02), 100).Border(1, ui.RGBA(255, 255, 255, .1)).Transition(hoverMotion(200)).OnClick(func() { a.openLink(c, source) })
	if width <= 600 {
		card.FillWidth().MinWidth(0).MaxWidthPercent(100)
	}
	card.ContextMenu(func(menu *ui.Menu) {
		if menu.Item("打开原文件").Chosen() {
			a.openLink(c, source)
		}
		if menu.Item("复制文件链接 " + title).Chosen() {
			c.Services().WriteClipboard(source)
			c.Toast("已复制文件链接")
		}
	})
	if card.Hovered() {
		card.Gradient(ui.RGBA(255, 255, 255, .1), ui.RGBA(255, 255, 255, .04), 100).BorderColor(ui.RGBA(255, 255, 255, .2))
	}
	if optIn {
		card.Background(attachment)
		if card.Hovered() {
			card.Background(alpha(attachment, .85))
		}
	}
	lift := float32(0)
	if card.Hovered() && !c.Preferences().ReduceMotion {
		lift = -1
	}
	card.Translate(0, card.Animate("lift", lift, 200*time.Millisecond))
	card.Children(func() {
		ui.Box(c).Size(48, 48).Shrink(0).Radius(a.radius(8)).Background(iconBG).Center().Children(func() { ui.Icon(c, fileCardIcon(title)).Size(24, 24).TextColor(iconInk) })
		ui.ButtonBase(c).Label("打开文件 " + title).Tooltip(title).Grow(1).MinWidth(0).Padding(0).FocusRingColor(ui.Hex("#D1C1F2")).FocusRingOffset(3).OnClick(func() { a.openLink(c, source) }).Children(func() {
			ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, title).FontSize(messageFontSize(c) * .95).LineHeight(0).FontWeight(600).TextColor(nameInk).SingleLine().MinWidth(0)
				ui.Text(c, fileCardMeta(p.desc, title)).Margin(2, 0, 0, 0).Tooltip(p.desc["type"]).Font(referenceMono()).FontSize(messageFontSize(c) * .75).LineHeight(0).TextColor(metaInk).SingleLine().MinWidth(0)
			})
		})
		saveTrigger := ui.Local(card, "download-focus", func() ui.Handle { return ui.Handle{} })
		download := ui.ButtonBase(c).Bind(saveTrigger).Label("下载 "+title).Tooltip("下载").Shrink(0).Padding(4).Size(28, 28).OnClick(func() { a.chooseFileDownload(c, source, title, scope, *saveTrigger) }).TextColor(actionInk).Transition(hoverMotion(200))
		if download.Hovered() && !optIn {
			download.TextColor(ui.Hex("#FFFFFF"))
		}
		download.Children(func() { ui.Icon(c, icons["file-download"]).Size(20, 20) })
	})
}

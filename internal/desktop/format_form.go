package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type formatForm struct {
	app        *desktop
	context    *ui.Context
	inputColor ui.Color
	fieldLine  float32
}

func (a *desktop) formatFields(c *ui.Context, inputColor ui.Color) {
	// Browser single-line controls size from the primary font, rather than
	// the current input's fallback glyphs. Keep that font-derived box and
	// let the native editor center its full line in the available height.
	_, fieldLine := c.MeasureText(0, ui.Span{Text: "M", Font: a.theme.Font, Size: 14})
	form := formatForm{app: a, context: c, inputColor: inputColor, fieldLine: fieldLine}
	ui.Column(c.Key("form:"+a.format.kind)).Padding(2, 6, 6, 6).Gap(12).Children(func() {
		form.fields()
		form.footer()
	})
}

func (form formatForm) field(label string, value *string, multi bool, placeholder string) {
	a, c := form.app, form.context
	f := &a.format
	ui.Column(c.Key(label)).Gap(5).Children(func() {
		var input ui.Element
		ui.Text(c, label).FontSize(12).TextColor(a.theme.TextMuted).OnClick(func() { input.Focus() })
		if multi {
			input = ui.TextAreaBase(c, value).Lines(2, 4).MinHeight(52).MaxHeight(120)
		} else {
			input = ui.TextInputBase(c, value)
		}
		input.Label(label+"输入框").Placeholder(placeholder).PlaceholderColor(ui.Hex("#757575")).FontSize(14).Padding(8, 10).Radius(a.radius(5)).Background(form.inputColor).Border(1, ui.RGBA(255, 255, 255, .15)).FocusRing(false).FillWidth()
		if !multi {
			// 16 DIP vertical padding + 2 DIP border, as in the web form.
			// The editor owns the vertical centering; zero inner padding
			// leaves taller fallback glyphs and IME preedit unclipped.
			input.Height(form.fieldLine+18).Padding(0, 10)
		}
		// Text fields show focus for pointer entry too, like :focus-visible
		// in Chromium. Painting the inset ring leaves layout unchanged.
		if input.Focused() {
			input.DrawOver(func(p *ui.Painter, r ui.Rect) { p.Stroke(r, a.theme.Accent, a.radius(5), 2) })
		}
		if input.Changed() {
			f.error = ""
		}
		if f.error != "" && f.focusTarget == label {
			input.Description(f.error)
		}
		if f.focusPending && (f.focusTarget == "" || f.focusTarget == label) {
			input.Focus()
			f.focusPending = false
		}
	})
}

func (form formatForm) check(label string, value *bool) {
	a, c, inputColor := form.app, form.context, form.inputColor
	f := &a.format
	checkbox := ui.CheckboxBase(c.Key(label), value).Label(label).FocusRing(false).MinHeight(formatTargetHeight(c, 28)).Gap(8).AlignItems(ui.Center)
	checkbox.Children(func() {
		box := ui.Box(c).Size(16, 16).Radius(a.radius(4)).Border(1, alpha(a.theme.TextMuted, .7)).Background(inputColor).Center()
		if checkbox.FocusVisible() {
			box.DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Stroke(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.theme.Accent, a.radius(8), 2)
			})
		}
		if *value {
			box.Background(a.theme.Accent).BorderColor(a.theme.Accent).Children(func() { ui.Icon(c, icons["check"]).Size(12, 12).TextColor(inputColor) })
		}
		if label == "原色模式" {
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "◆").FontSize(9).TextColor(a.theme.Accent)
				ui.Text(c, "TrueColor").FontSize(13).FontWeight(600)
			})
		}
		ui.Text(c, label).FontSize(12).TextColor(a.theme.TextMuted)
	})
	if checkbox.Changed() {
		f.error = ""
	}
	if label == "原色模式" {
		a.formatTrueColorTip(c, checkbox)
	}
}

func (form formatForm) color(label string, value *ui.Color, disabled bool) {
	a, c := form.app, form.context
	f := &a.format
	button := a.formatButton(c, label).Disabled(disabled).Size(32, 28).Padding(3).OnClick(func() { f.colorOpen = !f.colorOpen }).Children(func() { ui.Box(c).Fill().Background(*value).Border(1, alpha(a.theme.TextMuted, .5)) })
	if disabled {
		f.colorOpen = false
		button.Opacity(.5)
	}
	ui.PopoverBase(c.Key(label+"-popover"), button, &f.colorOpen, func(panel ui.Element) {
		panel.Padding(10).Width(270).MaxWidthPercent(100).Background(a.colors.navigation).Border(1, a.theme.TextMuted).Radius(a.radius(5))
		picker := ui.ColorPicker(c, value).Label(label + "选择器").FillWidth()
		if picker.Changed() {
			f.error = ""
		}
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			f.colorOpen = false
			button.Focus()
		}
	})
}

func (form formatForm) fields() {
	a, c, inputColor := form.app, form.context, form.inputColor
	f := &a.format
	field, check, color := form.field, form.check, form.color
	switch f.kind {
	case "color":
		field("文字", &f.content, true, "")
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "颜色").FontSize(12).TextColor(a.theme.TextMuted)
			color("文字颜色选择", &f.ink, false)
			ui.Spacer(c)
			check("原色模式", &f.preserve)
		})
	case "code":
		field("代码", &f.content, true, "")
		field("语言（可选）", &f.language, false, "JavaScript")
		check("默认折叠", &f.collapse)
	case "link":
		field("网址", &f.url, false, "https://")
		field("标题（可选）", &f.caption, false, "")
	case "media":
		ui.Column(c).Gap(5).Children(func() {
			var selector ui.Element
			ui.Text(c, "媒体类型").FontSize(12).TextColor(a.theme.TextMuted).OnClick(func() { selector.Focus() })
			selector = ui.Select(c.Key("media-kind"), &f.media, []string{"图片", "自定义贴纸", "文件", "音频", "音乐"}).Label("选择媒体类型").FocusRingColor(a.theme.Accent).FocusRingOffset(-2).FillWidth().MinHeight(38).Background(inputColor).Border(1, ui.RGBA(255, 255, 255, .15)).Radius(a.radius(5))
			if selector.Changed() {
				f.error = ""
				f.focusPending = false
			}
		})
		field("资源网址或资源 ID", &f.resource, false, "https:// 或已上传的资源 ID")
		switch f.media {
		case "图片":
			field("图片说明（可选）", &f.alt, false, "")
			check("点击后显示图片", &f.hideImage)
		case "文件":
			field("文件名称（可选）", &f.filename, false, "")
		case "音乐":
			field("曲名", &f.track, false, "")
			field("艺术家（可选）", &f.artist, false, "")
		}
	}
}

func (form formatForm) footer() {
	a, c := form.app, form.context
	f := &a.format
	ui.Column(c.Key("format-footer")).Padding(8, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .1)).Children(func() {
		showOptions := !(f.kind == "media" && f.media == "自定义贴纸")
		if showOptions {
			row := ui.Row(c).AlignItems(ui.Center)
			row.Children(func() {
				options := a.formatButton(c, "更多选项").MinHeight(formatTargetHeight(c, 32)).Padding(0, 4).Margin(0, 0, 0, -4).OnClick(func() { f.options = !f.options })
				ink := a.theme.TextMuted
				if f.options {
					ink = a.theme.Accent
				} else if options.Hovered() || options.FocusVisible() {
					ink = a.theme.Text
				}
				options.Children(func() {
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "更多选项").FontSize(12).TextColor(ink)
						angle := float32(90)
						if f.options {
							angle = -90
						}
						angle = options.AnimateWith("options-angle", angle, 120*time.Millisecond, ui.CubicBezier(.25, .1, .25, 1))
						ui.Icon(c, icons["format-chevron-right"]).Label("更多选项箭头").Size(13, 13).Rotate(angle).TextColor(ink)
					})
				})
				ui.Spacer(c)
				if !f.options {
					a.applyFormatButton(c)
				}
			})
		}
		if f.options && showOptions {
			ui.Column(c).Padding(4, 0, 0, 0).Gap(12).Children(form.options)
		} else if !showOptions {
			a.applyFormatButton(c)
		}
	})
}

func (form formatForm) options() {
	a, c := form.app, form.context
	f := &a.format
	field, check, color := form.field, form.check, form.color
	switch f.kind {
	case "color":
		check("隐藏为剧透", &f.spoiler)
	case "code":
		field("代码名称", &f.codeName, false, "例如 main.js")
	case "link":
		field("卡片简介", &f.description, true, "")
		field("来源名称", &f.source, false, "默认显示网址域名")
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			check("自定义强调色", &f.tint)
			ui.Spacer(c)
			color("卡片强调色", &f.accent, !f.tint)
		})
	case "media":
		switch f.media {
		case "图片":
			ui.Row(c).Gap(8).Children(func() {
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { field("宽度（像素）", &f.width, false, "") })
				ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(func() { field("高度（像素）", &f.height, false, "") })
			})
		case "文件":
			field("大小（kB）", &f.size, false, "")
		case "音频", "音乐":
			field("时长（秒）", &f.duration, false, "")
		}
	}
	a.applyFormatButton(c)
}

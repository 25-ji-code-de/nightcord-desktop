package desktop

import (
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
)

var formatKinds = []struct{ kind, label, icon string }{{"color", "文字颜色", "baseline"}, {"code", "代码块", "square-code"}, {"link", "链接卡片", "link-2"}, {"media", "媒体卡片", "images"}}

func (a *desktop) formatButton(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).Radius(a.radius(4)).TextColor(a.theme.Text).FocusRingColor(a.theme.Accent).FocusRingOffset(-2).Transition(hoverMotion(120))
	if c.Preferences().Pointer == ui.PointerCoarse && (label == "返回文本格式" || label == "关闭文本格式" || label == "插入草稿") {
		b.MinHeight(44)
		if label != "插入草稿" {
			b.MinWidth(44)
		}
	}
	if b.Hovered() {
		b.Background(a.theme.SurfaceHover)
	}
	if a.format.homeFocus == label && a.format.kind == "" {
		b.Focus()
		a.format.homeFocus = ""
	}
	return b
}

func (a *desktop) formatPanel(c *ui.Context, trigger, anchor ui.Element) {
	if a.panel != "chat" && (a.devFeatures || a.panel != "room-chat") {
		a.formatOpen, a.format.colorOpen = false, false
	}
	if !a.formatOpen {
		return
	}
	width, height := c.Size()
	// CSS width:min(324px,100%) uses the composer box as its containing block.
	panelWidth := min(float32(324), width-2*a.mobileSize(16, 12))
	if width <= 480 {
		panelWidth = min(float32(324), width-16)
	}
	if bounds := anchor.Bounds(); bounds.W > 0 {
		panelWidth = min(panelWidth, bounds.W)
	}
	panelColor, inputColor := a.formatColors()
	ui.PopoverBase(c.Key("format-popover"), trigger, &a.formatOpen, func(panel ui.Element) {
		panel.AttachTo(anchor, ui.AnchorTopRight, ui.AnchorBottomRight).Bottom(8).Width(panelWidth).Label("文本格式面板").Padding(10).Radius(a.radius(8)).Border(1, ui.RGBA(255, 255, 255, .14)).Background(panelColor).Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, .267))
		ui.Scroll(c.Key("format-scroll:" + a.format.kind)).MaxHeight(min(float32(420), height*.55) - 22).Children(func() {
			ui.Row(c).Padding(0, 2, 6, 6).Gap(4).AlignItems(ui.Center).Children(func() {
				if a.format.kind != "" {
					a.formatButton(c, "返回文本格式").Size(32, 32).Center().OnClick(func() {
						for _, kind := range formatKinds {
							if kind.kind == a.format.kind {
								a.format.homeFocus = kind.label
								break
							}
						}
						a.format.kind = ""
						a.format.error = ""
						a.format.colorOpen = false
					}).Children(func() { ui.Icon(c, icons["format-chevron-left"]).Size(16, 16).TextColor(a.theme.TextMuted) })
				}
				title := "文本格式"
				for _, kind := range formatKinds {
					if kind.kind == a.format.kind {
						title = kind.label
					}
				}
				ui.Text(c, title).FontSize(14).FontWeight(600).LineHeight(20.0 / 14).Grow(1)
				a.formatButton(c, "关闭文本格式").Size(32, 32).Center().OnClick(func() { a.formatOpen = false; trigger.Focus() }).Children(func() { ui.Icon(c, icons["format-x"]).Size(16, 16).TextColor(a.theme.TextMuted) })
			})
			if a.format.kind == "" {
				ui.Row(c).Children(func() {
					for _, mark := range []struct{ label, mark, icon string }{{"加粗", "**", "bold"}, {"斜体", "*", "italic"}, {"删除线", "~~", "strikethrough"}, {"剧透", "||", "eye-off"}, {"行内代码", "`", "code"}, {"引用", "> ", "quote"}} {
						a.formatButton(c, mark.label).Grow(1).Basis(0).MinWidth(0).MinHeight(52).Padding(2, 0).Center().OnClick(func() { a.wrapDraft(mark.mark, c) }).Children(func() {
							ui.Column(c).AlignItems(ui.Center).Gap(5).Children(func() {
								ui.Icon(c, icons["format-"+mark.icon]).Size(18, 18).TextColor(a.colors.icon)
								ui.Text(c, mark.label).FontSize(11).LineHeight(16.0 / 11).TextColor(a.theme.TextMuted)
							})
						})
					}
				})
				ui.Column(c).Margin(8, 0, 0, 0).Padding(6, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(ui.RGBA(255, 255, 255, .12)).Children(func() {
					for _, kind := range formatKinds {
						a.formatButton(c, kind.label).MinHeight(formatTargetHeight(c, 38)).Padding(0, 8).OnClick(func() { a.openFormatEditor(kind.kind) }).Children(func() {
							ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
								ui.Icon(c, icons["format-"+kind.icon]).Size(18, 18).TextColor(a.colors.icon)
								ui.Text(c, kind.label).FontSize(13).Grow(1)
								ui.Icon(c, icons["format-chevron-right"]).Size(14, 14).TextColor(a.theme.TextMuted)
							})
						})
					}
				})
			} else {
				a.formatFields(c, inputColor)
			}
			if a.format.error != "" {
				ui.Text(c, a.format.error).FontSize(12).Margin(8, 6, 2, 6)
			}
		})
		if panel.OverlayShortcut(0, ui.KeyEscape) {
			a.formatOpen = false
			trigger.Focus()
		}
		// Clicking a label inside the panel can briefly clear keyboard focus.
		// Only a focus move without an inside press dismisses the editor.
		if panel.FocusLeft() && !panel.PressedInside() {
			a.formatOpen = false
		}
	})
}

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

func (a *desktop) applyFormatButton(c *ui.Context) {
	b := a.formatButton(c, "插入草稿").AlignSelf(ui.End).Padding(7, 12).Background(alpha(a.theme.Accent, .16)).OnClick(func() {
		value, err := formatToken(a.format)
		if err != nil {
			a.format.error = err.Error()
			var target *formatFieldError
			if errors.As(err, &target) {
				a.format.focusTarget, a.format.focusPending = target.field, true
				if target.options {
					a.format.options = true
				}
			}
			return
		}
		a.insertFormat(value, len([]rune(value)), c)
	})
	if b.Hovered() {
		b.Background(alpha(a.theme.Accent, .28))
	}
	b.Children(func() { ui.Text(c, "插入草稿").FontSize(13) })
}

func formatTargetHeight(c *ui.Context, height float32) float32 {
	if c.Preferences().Pointer == ui.PointerCoarse {
		return max(height, 44)
	}
	return height
}

func (a *desktop) formatColors() (ui.Color, ui.Color) {
	switch a.paletteName {
	case "indigo":
		return ui.Hex("#242642"), ui.Hex("#1E203C")
	case "plum-orchid":
		return ui.Hex("#261D33"), ui.Hex("#332844")
	default:
		return ui.Hex("#2B2633"), ui.Hex("#1E1B24")
	}
}

const trueColorDescription = "TrueColor 保留你选定的文字色值，即使在深色背景上，深色文字也按原色显示。"

func (a *desktop) formatTrueColorTip(c *ui.Context, checkbox ui.Element) {
	checkbox.Description(trueColorDescription)
	panelColor, _ := a.formatColors()
	width, _ := c.Size()
	ui.TooltipBase(c.Key("truecolor-tip"), checkbox, func(tip ui.Element) {
		tip.Label("原色模式说明").AttachTo(checkbox, ui.AnchorTopRight, ui.AnchorBottomRight).
			Width(min(float32(252), width*.72)).Padding(7, 10).Border(1, ui.RGBA(255, 255, 255, .2)).Radius(a.radius(5)).
			Background(panelColor).TextColor(a.theme.Text).Shadow(0, 3, 12, 0, ui.RGBA(0, 0, 0, .267)).Children(func() {
			ui.Text(c, trueColorDescription).FontSize(12).LineHeight(1.5)
		})
	})
}

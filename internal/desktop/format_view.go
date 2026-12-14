package desktop

import (
	"errors"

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

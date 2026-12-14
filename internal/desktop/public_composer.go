package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type completionState struct {
	kind, query          string
	start, end, selected int // rune offsets into the original draft
}

type composerState struct {
	draft                          string
	draftMentions                  map[string]string
	composer                       ui.Handle
	completion                     completionState
	completionReveal               bool
	completionText                 string
	completionStart, completionEnd int
	pendingCaret                   *int
	pendingSelection               *[2]int
	pickerCategory                 string
	pickerList                     ui.ListState
	mentionPicker                  bool
	mentionQuery                   string
	mentionInput                   ui.Handle
	formatOpen, attachmentOpen     bool
	format                         formatEditor
	upload                         *attachmentUpload
	attachmentInput                *attachmentInput
	attachmentInputNotice          string
}

func (a *desktop) messageComposer(c *ui.Context) {
	width, height := c.Size()
	outerY, outerX, innerY, innerX, gap, minHeight, font := float32(16), float32(16), float32(12), float32(16), float32(12), float32(61), float32(15)
	if width <= 768 {
		outerY, outerX, innerY, innerX, minHeight, font = 12, 12, 10, 12, 60, 16
	}
	if width <= 480 {
		outerY, outerX, innerY, innerX, gap, minHeight = 8, 8, 6, 10, 8, 56
	}
	if width <= 768 && width > height {
		outerY, outerX, innerY, innerX = 8, 12, 8, 12
	}
	buttonSize, buttonGap, buttonTop := float32(32), float32(8), float32(5)
	if width <= 768 || c.Preferences().Pointer == ui.PointerCoarse {
		font, buttonSize, buttonGap, buttonTop = 16, 44, 0, 0
	}
	areaGap := float32(6)
	if a.roleplayVisible() {
		areaGap = 0 // The identity bar includes the web's composer spacing.
	}
	ui.Column(c.Key("composer-area")).Bind(&a.alerts.composer).Label("输入栏").Shrink(0).Padding(outerY, outerX).Gap(areaGap).Children(func() {
		if a.connectionError != "" {
			ui.Text(c, a.connectionError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
		}
		a.composerTools(c)
		if a.panel == "chat" && a.completion.kind != "" {
			a.completionPanel(c)
		}
		a.roleplayBar(c)
		var formatTrigger ui.Element
		composerFocused := false
		composerRow := ui.Row(c.Key("composer-row")).Label("输入框容器").MinHeight(minHeight).Padding(innerY, innerX).Gap(gap).AlignItems(ui.Center).Radius(a.radius(12)).Background(a.colors.composer).Children(func() {
			input := ui.TextArea(c.Key("draft"), &a.draft).Bind(&a.composer).Label("消息输入框").
				Placeholder(a.roleplayPlaceholder()).Grow(1).MinWidth(0).MinHeight(font*1.5).MaxHeight(140).Lines(1, 7).FontSize(font).LineHeight(1.5).FocusRing(false).
				Background(ui.Transparent).Border(0, ui.Transparent).Padding(0).OnClick(func() { a.formatOpen = false }).OnTextKey(func(k ui.TextKey) bool {
				return a.handleComposerKey(c, k)
			})
			composerFocused = a.bindComposerInput(c, input)
			ui.Row(c).Gap(buttonGap).Margin(buttonTop, 0, 0, 0).Children(func() {
				a.composerButton(c, "composer-mention", "composer-at", "插入提及", buttonSize).OnClick(func() { a.openCompletion("mention", c) })
				formatTrigger = a.composerButton(c, "composer-format", "format", "文本格式", buttonSize).OnClick(a.toggleFormat)
				if a.formatOpen {
					formatTrigger.Background(a.theme.SurfaceHover).TextColor(a.theme.Text)
				}
				a.composerButton(c, "emoji-button", "emoji", "选择表情", buttonSize).Tooltip("选择贴纸；输入 :: 选择表情").OnClick(func() { a.openCompletion("sticker", c) })
				a.composerButton(c, "composer-attachment", "attachment", "附件", buttonSize).OnClick(func() { a.attachmentOpen = !a.attachmentOpen })
			})
		})
		if composerFocused {
			// :has(.input:focus-visible) outlines the entire composer, without
			// changing its padding or the text editor's selection/IME geometry.
			composerRow.DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Stroke(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.theme.Accent, a.radius(16), 2)
			})
		}
		a.formatPanel(c, formatTrigger, composerRow)
	})
}

func (a *desktop) handleComposerKey(c *ui.Context, k ui.TextKey) bool {
	if a.completion.kind != "" && k.Mods == 0 {
		switch k.Key {
		case ui.KeyEscape:
			a.completion = completionState{}
			return true
		case ui.KeyDown, ui.KeyUp:
			n := len(a.completionOptions())
			if n > 0 {
				delta := 1
				if k.Key == ui.KeyUp {
					delta = -1
				}
				a.completion.selected = (a.completion.selected + delta + n) % n
				a.completionReveal = true
			}
			return true
		case ui.KeyEnter, ui.KeyTab:
			options := a.completionOptions()
			if len(options) > 0 {
				a.chooseCompletion(options[a.completion.selected%len(options)], c)
				k.SetText(a.draft)
				return true
			}
			// With no candidate, Enter sends the literal draft and
			// Tab keeps its normal focus-navigation behavior.
			a.completion = completionState{}
		}
	}
	if k.Key != ui.KeyEnter || k.Mods != 0 {
		return false
	}
	if a.send(k.Text()) {
		k.SetText("")
	}
	return true
}

func (a *desktop) bindComposerInput(c *ui.Context, input ui.Element) bool {
	svc := c.Services()
	input.OnPaste(func(string) bool { return a.pasteAttachment(svc) })
	if a.pendingCaret != nil {
		input.SetTextSelection(*a.pendingCaret, *a.pendingCaret)
		a.pendingCaret = nil
		a.pendingSelection = nil
	} else if a.pendingSelection != nil {
		input.SetTextSelection(a.pendingSelection[0], a.pendingSelection[1])
		a.pendingSelection = nil
	}
	if a.composer.Focused(c) && a.panel == "chat" {
		start, end := input.TextSelection()
		if a.syncCompletion(start, end) {
			c.Invalidate()
		}
		return true
	}
	return false
}

func (a *desktop) composerButton(c *ui.Context, key, icon, label string, size float32) ui.Element {
	b := a.iconButton(c, key, icon, label, size, 20).FocusRingColor(a.theme.Accent).FocusRingOffset(2).Transition(hoverMotion(150))
	opacity := float32(1)
	if b.Pressed() {
		opacity = .65
	}
	b.Opacity(b.AnimateWith("pressed-opacity", opacity, 150*time.Millisecond, ui.CubicBezier(.25, .1, .25, 1)))
	return b
}

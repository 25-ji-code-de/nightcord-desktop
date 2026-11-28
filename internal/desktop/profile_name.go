package desktop

import (
	"github.com/egoist/mygo/ui"
	"math"
	"time"
)

type guestNameMotion struct {
	started, failed time.Time
	failure         int
}

func guestNameShake(elapsed time.Duration) float32 {
	if elapsed < 0 || elapsed >= 400*time.Millisecond {
		return 0
	}
	p := ui.CubicBezier(.42, 0, .58, 1)(float32(elapsed)/float32(400*time.Millisecond)) * 5
	key := []float32{0, -10, 10, -10, 10, 0}
	i := min(4, int(p))
	return key[i] + (key[i+1]-key[i])*(p-float32(i))
}
func (a *desktop) guestNameDialog(c *ui.Context) {
	p := &a.profileView
	if p.nameWasOpen && !p.nameOpen {
		a.composer.Focus(c)
	}
	p.nameWasOpen = p.nameOpen
	a.dialog(c, "guest-name-dialog", &p.nameOpen, func(backdrop, panel ui.Element) {
		width, height := c.Size()
		compact := width <= 480
		padY, padX, logo, title, font, subtitle, gap, inputH := float32(48), float32(48), float32(60), float32(24), float32(16), float32(14), float32(32), float32(54)
		if width <= 768 {
			padY, padX = 36, 24
		}
		if compact {
			padY, padX, logo, title, font, subtitle, gap, inputH = 24, 20, 48, 20, 15, 13, 24, 49
		}
		p.nameFocusInput = width > 768
		backdrop.Background(ui.RGBA(20, 20, 25, .92))
		panel.Label("修改昵称").Focusable().TabStop(false).Width(min(float32(478), width-32)).MaxHeight(height-32).Radius(a.radius(24)).Border(1, ui.RGBA(255, 255, 255, .08)).Background(a.settingsPanelColor()).Shadow(0, 25, 50, -12, ui.RGBA(0, 0, 0, .5)).Transition(ui.ElementTransition{Duration: 400 * time.Millisecond, Ease: ui.CubicBezier(.2, .8, .2, 1), Enter: &ui.Motion{Y: 20}})
		motion := ui.Local(panel, "name-motion", func() guestNameMotion { return guestNameMotion{started: c.Now()} })
		if motion.failure != p.nameErrorSequence {
			motion.failure = p.nameErrorSequence
			motion.failed = c.Now()
		}
		if !c.Preferences().ReduceMotion && !motion.failed.IsZero() && c.Now().Sub(motion.failed) < 400*time.Millisecond {
			panel.Translate(guestNameShake(c.Now().Sub(motion.failed)), 0)
			c.After(16 * time.Millisecond)
		}
		panel.Children(func() {
			ui.Scroll(c.Key("name-scroll")).Label("昵称表单内容").FillWidth().MaxHeight(height - 34).Children(func() {
				ui.Column(c).FillWidth().Padding(padY, padX).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.Center).Margin(0, 0, 24, 0).Children(func() {
						mark := ui.Icon(c, icons["channel"]).Label("昵称弹层标志").Size(logo, logo).Opacity(.9)
						if !c.Preferences().ReduceMotion {
							phase := float64(c.Now().Sub(motion.started)%(6*time.Second)) / float64(6*time.Second)
							mark.Translate(0, float32(-3+3*math.Cos(phase*2*math.Pi)))
							c.After(16 * time.Millisecond)
						}
					})
					ui.Text(c, "修改昵称").Label("昵称弹层标题").FillWidth().FontSize(title).FontWeight(700).LetterSpacing(.5).LineHeight(0).TextColor(ui.Hex("#FFFFFF")).TextAlign(ui.Center).Margin(0, 0, 8, 0)
					ui.Text(c, "想要换个新名字吗？").FillWidth().FontSize(subtitle).LineHeight(0).TextColor(ui.Hex("#B9BBBE")).TextAlign(ui.Center).Margin(0, 0, gap, 0)
					ui.Column(c.Key("name-input-group")).FillWidth().Margin(0, 0, 24, 0).Children(func() {
						padding := float32(20)
						if compact {
							padding = 16
						}
						input := ui.TextInput(c.Key("guest-name"), &p.name).Label("新访客昵称").MaxLength(32).Bind(&p.nameInput).Placeholder("昵称").FillWidth().Height(inputH).Padding(0, padding).FontSize(font).LineHeight(0).Background(a.settingsInputColor()).Border(2, ui.Transparent).Radius(a.radius(12)).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Invalid(p.nameError != "").OnSubmit(a.saveGuestName).OnChange(func() { p.nameError = "" })
						if input.Focused() {
							input.BorderColor(ui.Hex("#7289DA")).Shadow(0, 0, 0, 3, ui.RGBA(114, 137, 218, .15))
						}
						if p.nameError != "" {
							input.BorderColor(ui.Hex("#E57373")).Shadow(0, 0, 0, 3, ui.RGBA(229, 115, 115, .15))
						}
						mounted := ui.Local(input, "mounted", func() bool { return false })
						if !*mounted {
							if p.nameFocusInput {
								input.Focus()
							} else {
								panel.Focus()
							}
							*mounted = true
						}
						text := p.nameError
						if text == "" {
							text = " "
						}
						ui.Text(c, text).Label("昵称错误").Role(ui.RoleStatus).FillWidth().MinHeight(20).Margin(8, 0, 0, 0).FontSize(13).FontWeight(500).LineHeight(0).TextColor(ui.Hex("#E57373")).Wrap()
					})
					a.guestNameSubmit(c, font, compact)
					ui.Row(c).FillWidth().AlignItems(ui.Center).Margin(24, 0).Children(func() {
						stops := []ui.GradientStop{{Color: ui.Transparent, At: 0}, {Color: ui.RGBA(255, 255, 255, .1), At: .5}, {Color: ui.Transparent, At: 1}}
						ui.Box(c).Grow(1).Height(1).LinearGradient(ui.LinearGradient{Angle: 90, Stops: stops})
						ui.Text(c, "OR").FontSize(12).FontWeight(500).LetterSpacing(.6).LineHeight(0).Padding(0, 12).TextColor(ui.RGBA(255, 255, 255, .3))
						ui.Box(c).Grow(1).Height(1).LinearGradient(ui.LinearGradient{Angle: 90, Stops: stops})
					})
					a.guestNameLogin(c)
				})
				close := ui.ButtonBase(c.Key("name-close")).Label("取消修改").Tooltip("关闭").Absolute().Top(16).Right(16).Size(32, 32).Padding(4).Radius(a.radius(16)).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Transition(hoverMotion(200)).OnClick(func() { p.nameOpen = false })
				ink := ui.Hex("#B9BBBE")
				if close.Hovered() {
					close.Background(ui.RGBA(255, 255, 255, .1))
					ink = ui.Hex("#FFFFFF")
				}
				close.Children(func() { ui.Icon(c, icons["close"]).Size(24, 24).TextColor(ink) })
			})
		})
	})
}
func (a *desktop) guestNameSubmit(c *ui.Context, font float32, compact bool) {
	pad := float32(16)
	if compact {
		pad = 14
	}
	b := ui.ButtonBase(c.Key("name-submit")).Label("确认修改").FillWidth().Padding(pad).Radius(a.radius(12)).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Disabled(a.connecting).Transition(hoverMotion(200)).OnClick(a.saveGuestName)
	bg, lift := ui.Hex("#5865F2"), float32(0)
	if b.Hovered() {
		bg, lift = ui.Hex("#4752C4"), -2
		b.Shadow(0, 8, 15, 0, ui.RGBA(88, 101, 242, .3))
	}
	if b.Pressed() {
		bg, lift = ui.Hex("#3C45A5"), 0
	}
	b.Background(bg).Translate(0, b.AnimateWith("lift", lift, 200*time.Millisecond, ui.CubicBezier(.2, .8, .2, 1))).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Text(c, "确认修改").Font("Arial").FontSize(font).FontWeight(600).LineHeight(0).TextColor(ui.Hex("#FFFFFF"))
			ui.Icon(c, guestNameArrow).Size(16, 16).TextColor(ui.Hex("#FFFFFF"))
		})
	})
}
func (a *desktop) guestNameLogin(c *ui.Context) {
	b := ui.ButtonBase(c.Key("name-login")).Label("使用 SEKAI Pass 登录").FillWidth().Padding(14).Radius(a.radius(12)).Border(1, ui.RGBA(88, 101, 242, .3)).FocusRingColor(a.theme.Accent).FocusRingOffset(3).Disabled(a.authBusy).Transition(hoverMotion(300)).OnClick(func() { a.profileView.nameOpen = false; a.loginOpen = true; a.startOAuth(c) })
	bg, ink, icon, scale := ui.RGBA(35, 39, 42, .6), ui.Hex("#E0E0E0"), ui.Hex("#5865F2"), float32(1)
	if b.Hovered() {
		bg, ink, icon, scale = ui.RGBA(88, 101, 242, .15), ui.Hex("#FFFFFF"), ui.Hex("#FFFFFF"), 1.1
		b.BorderColor(ui.Hex("#5865F2")).Shadow(0, 4, 25, 0, ui.RGBA(88, 101, 242, .35))
	}
	pressed := float32(1)
	if b.Pressed() {
		pressed = .98
		bg = ui.RGBA(88, 101, 242, .1)
	}
	b.Background(bg).Scale(pressed, pressed).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			z := b.Animate("icon-scale", scale, 300*time.Millisecond)
			ui.Icon(c, guestNamePass).Size(20, 20).Shrink(0).TextColor(icon).Scale(z, z)
			ui.Text(c, "使用 SEKAI Pass 登录").Font("Arial").FontSize(15).FontWeight(500).LineHeight(0).MinWidth(0).Wrap().TextColor(ink)
		})
	})
}

var guestNameArrow = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"><polyline points="9 18 15 12 9 6"/></svg>`))
var guestNamePass = ui.MustParseSVG([]byte(`<svg width="20" height="20" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" focusable="false">
          <path d="M19 3H5c-1.11 0-2 .9-2 2v14c0 1.1.89 2 2 2h14c1.11 0 2-.9 2-2V5c0-1.1-.89-2-2-2zm0 16H5V5h14v14zm-7-2h-3v-1h3v1zm5 0h-1v-1h1v1zm0-2h-1v-1h1v1zm0-2h-1v-1h1v1zm0-2h-1v-1h1v1zM8 12c1.66 0 3-1.34 3-3s-1.34-3-3-3-3 1.34-3 3 1.34 3 3 3zm0 1.5c-2.33 0-4.31 1.46-5.11 3.5h10.22c-.8-2.04-2.78-3.5-5.11-3.5z"/>
        </svg>`))

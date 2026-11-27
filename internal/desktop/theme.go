package desktop

import "github.com/egoist/mygo/ui"

type palette struct {
	navigation, sidebar, canvas, header, composer, icon, online ui.Color
}

// Colors follow Nightcord's upstream css/palettes.css.
func (a *desktop) applyAppearance() {
	t := ui.DarkTheme()
	a.colors = palette{ui.Hex("#2B2633"), ui.Hex("#3F355B"), ui.Hex("#50476A"), ui.RGBA(78, 72, 104, .8), ui.Hex("#3F355B"), ui.Hex("#DEDAEA"), ui.Hex("#B2F7EF")}
	t.Text, t.TextMuted = ui.Hex("#FFFFFF"), ui.Hex("#BDBDBD")
	t.SurfaceHover = ui.Hex("#3D3750")
	t.Accent, t.AccentHover, t.AccentPressed = ui.Hex("#A78BFA"), ui.Hex("#C4B5FD"), ui.Hex("#7C6FAC")
	if a.paletteName == "indigo" {
		a.colors = palette{ui.Hex("#151629"), ui.Hex("#2E2F5B"), ui.Hex("#3D4070"), ui.Hex("#3D4070"), ui.Hex("#33365B"), ui.Hex("#D3DCF8"), ui.Hex("#47B85F")}
		t.Text, t.TextMuted = ui.Hex("#EEF2FF"), ui.Hex("#BEC5E3")
		t.SurfaceHover = ui.Hex("#363761")
		t.Accent, t.AccentHover, t.AccentPressed = ui.Hex("#B5BDF5"), ui.Hex("#D3DCF8"), ui.Hex("#545A95")
	}
	if a.paletteName == "plum-orchid" {
		a.colors = palette{ui.Hex("#211A2C"), ui.Hex("#2E243D"), ui.Hex("#3F3352"), ui.Hex("#3F3352"), ui.Hex("#332844"), ui.Hex("#DCD7E5"), ui.Hex("#82D18F")}
		t.Text, t.TextMuted = ui.Hex("#EFEBF5"), ui.Hex("#B2A8C0")
		t.SurfaceHover = ui.Hex("#3A2D50")
		t.Accent, t.AccentHover, t.AccentPressed = ui.Hex("#D2A3E8"), ui.Hex("#E7CDF8"), ui.Hex("#7B5C95")
	}
	t.Background, t.Surface = a.colors.canvas, a.colors.sidebar
	t.SurfacePressed, t.Border, t.AccentText = a.colors.navigation, a.colors.navigation, a.colors.navigation
	t.InactiveAccent, t.Focus, t.Selection = t.Accent, t.Accent, t.AccentPressed
	t.Radius, t.FontSize = a.radius(6), 14
	// Match the web family order; Arial is Chromium's default sans-serif
	// fallback when neither Segoe UI nor Noto Sans JP is installed.
	t.Font = `"Segoe UI", "Noto Sans JP", Arial, sans-serif`
	t.TooltipDelay = -1
	t.DisableAutoDimming = true
	a.theme = t
}

func (a *desktop) radius(r float32) float32 {
	if !a.rounded {
		return 0
	}
	return r
}

package desktop

import "github.com/egoist/mygo/ui"

// Authentication is a server assertion, never inferred from an ID or nickname.
func verifiedBadge(c *ui.Context, profile serverUser) {
	if !profile.Authenticated {
		return
	}
	ui.Icon(c, icons["identity-verified"]).Label("身份已由 SEKAI Pass 验证").Tooltip("身份已由 SEKAI Pass 验证").
		Size(11, 11).Shrink(0).AlignSelf(ui.Center).Translate(0, 1).TextColor(ui.Hex("#FFFFFF"))
}

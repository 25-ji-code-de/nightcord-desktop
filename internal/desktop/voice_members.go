package desktop

import (
	"net/url"
	"slices"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func voiceIdentity(user serverUser) (string, ui.Color) {
	key := user.ID
	if key == "" {
		key = user.Name
	}
	hash := uint32(2166136261)
	for _, character := range key {
		hash = (hash ^ uint32(character)) * 16777619
	}
	colors := []string{"#D42F85", "#8062CD", "#00B8A5", "#E362A6", "#7C3AED", "#00B453", "#DD3135", "#9A559B"}
	initial := "?"
	if user.Name != "" {
		character, _ := utf8.DecodeRuneInString(user.Name)
		initial = cases.Upper(language.Und).String(string(character))
	}
	return initial, ui.Hex(colors[hash%8])
}

func (a *desktop) voiceMemberRow(c *ui.Context, member voiceMember) {
	self := member.MemberID == a.voiceState.SelfID
	on := member.Microphone
	if self {
		on = a.voiceState.Microphone
	}
	speaking := a.voiceState.Joined && on && slices.Contains(a.voiceState.Speaking, member.MemberID)
	var row ui.Element
	if !self {
		row = ui.ButtonBase(c.Key(member.MemberID)).Row().Label(member.User.Name + "，调整收听音量").FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).OnClick(func() {
			if !a.voiceState.Joined {
				return
			}
			a.voiceMember, a.voiceScreen = member.MemberID, "member"
			a.voiceMemberFocus = "slider"
		})
		if a.voiceMemberFocus == member.MemberID {
			row.Focus()
			a.voiceMemberFocus = ""
		}
		if row.Hovered() {
			row.Background(alpha(a.theme.Text, .05))
		}
	} else {
		row = ui.Row(c.Key(member.MemberID)).Label("语音成员 " + member.MemberID)
	}
	row.MinHeight(44).Shrink(0).Padding(4).Gap(8).AlignItems(ui.Center).Radius(a.radius(4)).Children(func() {
		initial, color := voiceIdentity(member.User)
		face := ui.Box(c).Label("语音头像 "+member.MemberID).Size(28, 28).Shrink(0).Radius(a.radius(14)).Background(color).Center()
		if speaking {
			face.Shadow(0, 0, 0, 3, ui.RGBA(255, 85, 0, .7)).Shadow(0, 0, 0, 2, ui.Hex("#0A0A0C"))
		}
		face.Children(func() {
			if u, err := url.Parse(member.User.AvatarURL); err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil {
				if src, err := netimage.Load(c, u.String(), netimage.Options{MaxSide: 256}); src != nil && err == nil {
					ui.Image(c, src).Size(28, 28).Fit(ui.Cover).Radius(a.radius(14))
					return
				}
			}
			ui.Text(c, initial).FontSize(12).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
		})
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			name := member.User.Name
			if self {
				name += "（您）"
			}
			ui.Text(c, name).FontSize(13).LineHeight(1.5).FontWeight(500).SingleLine().Tooltip(name)
			label, ink := "仅收听模式", ui.Hex("#9C9C9C")
			if on {
				label = "麦克风已开启"
			}
			if speaking {
				label, ink = "正在说话", a.theme.Text
			}
			ui.Text(c, label).FontSize(12).LineHeight(1.5).TextColor(ink)
		})
		if !self {
			ui.Icon(c, icons["voice-chevron"]).Size(14, 14).Shrink(0).TextColor(ui.Hex("#9C9C9C"))
		}
	})
}

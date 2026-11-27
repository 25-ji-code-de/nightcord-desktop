package desktop

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type mentionCandidate struct {
	member              member
	kind, detail, title string
	online              bool
}
type mentionGroup struct {
	label   string
	members []mentionCandidate
}

func (a *desktop) mentionCandidates() []mentionCandidate {
	result := []mentionCandidate{{member: member{id: "everyone", name: "everyone"}, kind: "all", detail: "所有人", title: "所有人"}}
	for _, ai := range aiPersonas {
		result = append(result, mentionCandidate{member: member{id: ai.id, name: ai.name}, kind: "ai", detail: "AI", title: ai.name})
	}
	seen := map[string]bool{}
	add := func(m member, online bool) {
		if m.id == "" || seen[m.id] {
			return
		}
		seen[m.id] = true
		kind := "成员"
		if m.profile.ID != "" {
			kind = "访客"
			if m.profile.Authenticated {
				kind = "账号"
			}
		}
		id := ""
		if _, suffix, ok := strings.Cut(m.profile.ID, ":"); ok {
			id = suffix
		}
		short := id
		if r := []rune(short); len(r) > 8 {
			short = string(r[len(r)-8:])
		}
		if m.profile.Username != "" {
			id = "@" + m.profile.Username
			short = id
		}
		detail, title := kind, kind
		if short != "" {
			detail += " · " + short
		}
		if id != "" {
			title += " · " + id
		}
		if online {
			title += " · 在线"
		} else {
			title += " · 离线"
		}
		result = append(result, mentionCandidate{member: m, kind: "user", detail: detail, title: title, online: online})
	}
	for _, m := range a.visibleOnlineMembers() {
		add(m, true)
	}
	for _, m := range a.offlineRoomMembers() {
		add(m, false)
	}
	for i := len(a.messages) - 1; i >= 0; i-- {
		m := a.messages[i].author
		if m.profile.ID != "" && m.name != "系统" && aiName(m.id) == "" && !strings.HasPrefix(m.id, "ai:") {
			add(m, false)
		}
	}
	return result
}

func (a *desktop) mentionGroups(query string) []mentionGroup {
	groups := []mentionGroup{{label: "所有人"}, {label: "AI 助手"}, {label: "在线成员"}, {label: "离线成员"}}
	query = strings.ToLower(strings.TrimSpace(query))
	for _, candidate := range a.mentionCandidates() {
		if !strings.Contains(strings.ToLower(candidate.member.name), query) {
			continue
		}
		i := 2
		switch candidate.kind {
		case "all":
			i = 0
		case "ai":
			i = 1
		default:
			if !candidate.online {
				i = 3
			}
		}
		groups[i].members = append(groups[i].members, candidate)
	}
	compare := collate.New(language.SimplifiedChinese)
	var result []mentionGroup
	for _, group := range groups {
		if len(group.members) == 0 {
			continue
		}
		sort.SliceStable(group.members, func(i, j int) bool {
			left, right := group.members[i].member.name, group.members[j].member.name
			// Intl's Chinese locale places Han names before Latin and kana.
			l, _ := utf8.DecodeRuneInString(left)
			r, _ := utf8.DecodeRuneInString(right)
			lh, rh := unicode.Is(unicode.Han, l), unicode.Is(unicode.Han, r)
			if lh != rh {
				return lh
			}
			return compare.CompareString(left, right) < 0
		})
		result = append(result, group)
	}
	return result
}

func (a *desktop) mentionAvatar(c *ui.Context, candidate mentionCandidate, size float32) {
	if candidate.kind == "user" {
		a.avatar(c, candidate.member, size)
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Radius(a.radius(6)).Background(alpha(ui.Hex("#A78BFA"), .12)).Center().Children(func() {
		ui.Icon(c, icons["mention-"+candidate.kind]).Size(18, 18).TextColor(ui.Hex("#A78BFA"))
	})
}

func (a *desktop) mentionPanel(c *ui.Context) {
	groups := a.mentionGroups(a.mentionQuery)
	inputColor := ui.Hex("#1E1B24")
	subtleColor := ui.Hex("#888888")
	if a.paletteName == "indigo" {
		inputColor = ui.Hex("#1E203C")
		subtleColor = ui.Hex("#9FA9CD")
	}
	var rows []ui.Element
	closePicker := func() { a.mentionPicker = false; a.composer.Focus(c) }
	ui.Column(c.Key("mention-picker")).Label("提及选择器").Grow(1).MinHeight(0).Transition(pickerMotion()).Children(func() {
		ui.Row(c).Padding(14, 10, 4, 16).Gap(8).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
				ui.Text(c, "提及成员").Label("提及成员标题").FontSize(14).FontWeight(600).LineHeight(20.0 / 14)
				ui.Text(c, "选中后插入到输入框光标处").FontSize(12).LineHeight(16.0 / 12).TextColor(a.theme.TextMuted)
			})
			a.iconButton(c, "close-mentions", "close", "关闭提及成员", a.mobileSize(28, 44), 16).OnClick(closePicker)
		})
		search := ui.Row(c).Height(a.mobileSize(36, 46)).Shrink(0).Margin(8, 10, 6, 10).Padding(0, 9).Gap(6).AlignItems(ui.Center).
			Radius(a.radius(6)).Border(1, ui.RGBA(255, 255, 255, .14)).Background(alpha(inputColor, .55))
		if a.mentionInput.Focused(c) {
			search.BorderColor(alpha(a.theme.Accent, .75)).Background(alpha(inputColor, .8)).Shadow(0, 0, 0, 2, alpha(a.theme.Accent, .28))
		}
		search.Children(func() {
			ui.Icon(c, icons["search"]).Size(16, 16).Shrink(0).TextColor(a.colors.icon)
			input := ui.TextInput(c, &a.mentionQuery).Bind(&a.mentionInput).Label("筛选成员").Placeholder("搜索成员").Grow(1).MinWidth(0).Height(32).
				FontSize(a.mobileSize(13, 16)).Padding(0).Border(0, ui.Transparent).Background(ui.Transparent).FocusRingColor(ui.Transparent).PlaceholderColor(a.theme.TextMuted)
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && len(groups) > 0 {
					a.insertMention(groups[0].members[0].member, c)
					return true
				}
				return false
			})
		})
		ui.Scroll(c.Key("mention-list")).Grow(1).MinHeight(0).Padding(2, 10, 14, 10).Children(func() {
			if len(groups) == 0 {
				ui.Column(c).Margin(36, 8).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons["search"]).Size(22, 22).Opacity(.7).TextColor(a.theme.TextMuted)
					ui.Text(c, "没有找到匹配的成员").FontSize(13).TextColor(a.theme.TextMuted)
				})
			}
			for i, group := range groups {
				container := ui.Column(c.Key(group.label)).FillWidth().Shrink(0)
				if i > 0 {
					container.Margin(0)
				} // Adjacent CSS margins collapse into the heading's 10px.
				container.Children(func() {
					ui.Text(c, group.label).Margin(10, 6, 3, 6).FontSize(12).LineHeight(16.0 / 12).FontWeight(600).TextColor(a.theme.TextMuted)
					for _, candidate := range group.members {
						m := candidate.member
						b := ui.ButtonBase(c.Key(candidate.kind + ":" + m.id)).Label("提及 " + m.name).Tooltip(candidate.title).FillWidth().Height(46).Shrink(0).
							Padding(6).Radius(a.radius(4)).Transition(hoverMotion(120)).OnClick(func() { a.insertMention(m, c) })
						rows = append(rows, b)
						muted := a.theme.TextMuted
						if b.Hovered() || b.Focused() {
							b.Background(ui.RGBA(255, 255, 255, .1))
							muted = a.theme.Text
						}
						b.Children(func() {
							ui.Row(c).FillWidth().Gap(9).AlignItems(ui.Center).Children(func() {
								a.mentionAvatar(c, candidate, 32)
								ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Stretch).Children(func() {
									ui.Text(c, m.name).Label("提及名称 " + m.id).FontSize(14).Height(18).LineHeight(18.0 / 14).FontWeight(500).SingleLine().TextAlign(ui.Start)
									ui.Text(c, candidate.detail).Label("提及身份 " + m.id).FontSize(12).Height(16).LineHeight(16.0 / 12).TextColor(muted).SingleLine().TextAlign(ui.Start)
								})
								if candidate.kind == "user" {
									color := alpha(subtleColor, .5)
									if candidate.online {
										color = a.colors.online
									}
									ui.Box(c).Label("提及状态 "+m.id).Size(8, 8).Shrink(0).Radius(4).Background(color)
								}
							})
						})
					}
				})
			}
		})
	})
	active := a.mentionInput.Focused(c)
	current := -1
	for i, row := range rows {
		if row.Focused() {
			active = true
			current = i
			break
		}
	}
	if !active {
		return
	}
	c.OnShortcut(0, ui.KeyEscape, closePicker)
	if len(rows) == 0 {
		return
	}
	focus := func(i int) { rows[i].Focus(); rows[i].ScrollIntoView() }
	c.OnShortcut(0, ui.KeyDown, func() { focus((current + 1) % len(rows)) })
	c.OnShortcut(0, ui.KeyUp, func() {
		if current < 0 {
			focus(len(rows) - 1)
		} else {
			focus((current + len(rows) - 1) % len(rows))
		}
	})
	if current >= 0 {
		c.OnShortcut(0, ui.KeyHome, func() { focus(0) })
		c.OnShortcut(0, ui.KeyEnd, func() { focus(len(rows) - 1) })
	}
}

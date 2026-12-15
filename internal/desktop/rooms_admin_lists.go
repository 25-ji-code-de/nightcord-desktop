package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) roomAdminMembers(c *ui.Context) {
	r := &a.rooms
	room := r.current
	if room == nil {
		return
	}
	a.roomMemberFilters(c)
	query := strings.ToLower(strings.TrimSpace(r.admin.memberQuery))
	matches := r.matchingMembers(query)
	label := "成员"
	if r.admin.banned {
		label = "禁止加入的用户"
	}
	prefix := "共 "
	if r.memberCursor != "" {
		prefix = "已加载 "
	}
	ui.Text(c, fmt.Sprintf(prefix+"%d 位%s", len(matches), label)).Margin(0, 0, -16, 0).FontSize(12).TextColor(a.theme.TextMuted)
	ui.Column(c).FillWidth().BorderWidth(1, 0, 0, 0).BorderColor(alpha(a.theme.Text, .12)).Children(func() {
		for _, m := range matches {
			a.roomAdminMember(c, m)
		}
		if len(matches) == 0 {
			empty := "暂无成员。"
			if query != "" {
				empty = "没有找到匹配的成员。"
			} else if r.admin.banned {
				empty = "暂无禁止加入的用户。"
			}
			ui.Text(c, empty).FontSize(14).Padding(24, 0).TextColor(a.theme.TextMuted)
		}
	})
	// A removed/filtered row must not steal focus when it reappears later.
	r.admin.focusMember = ""
	if r.memberCursor != "" {
		a.roomButton(c, "加载更多成员", false).MinHeight(44).Disabled(r.job != nil).OnClick(func() { a.roomsDo("members-more", r.current.ID, nil) })
	}
}

func (a *desktop) roomMemberFilters(c *ui.Context) {
	r := &a.rooms
	bar := ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).Justify(ui.SpaceBetween)
	if a.mobile {
		bar.Column().Gap(12).AlignItems(ui.Stretch)
	}
	bar.Children(func() {
		ui.Row(c).Gap(28).Children(func() {
			for _, banned := range []bool{false, true} {
				if banned && r.role != "owner" {
					continue
				}
				label := "当前成员"
				if banned {
					label = "禁止加入"
				}
				selected := r.admin.banned == banned
				b := a.roomButton(c, label, false).MinHeight(44).Padding(10, 0).Radius(0).Background(ui.Transparent).TextColor(a.theme.TextMuted).AccessSelected(selected).OnClick(func() { r.admin.banned = banned; r.admin.memberMenu = "" })
				if selected {
					b.BorderWidth(0, 0, 2, 0).BorderColor(a.theme.Accent).TextColor(a.theme.Text).FontWeight(600)
				}
			}
		})
		input := ui.TextInput(c, &r.admin.memberQuery).Label("搜索成员").Placeholder("搜索昵称或账号").MinWidth(0).MinHeight(44).Padding(10, 12).FontSize(a.mobileSize(14, 16)).Background(a.colors.composer).Border(1, alpha(a.theme.Text, .16)).Radius(a.radius(6))
		if a.mobile {
			input.FillWidth()
		} else {
			input.Width(260)
		}
	})
	if r.role != "owner" {
		r.admin.banned = false
	}

}

func (r *roomsState) matchingMembers(query string) []managedMember {
	matches := []managedMember{}
	for _, m := range r.members {
		if (m.Status == "banned") == r.admin.banned && (query == "" || strings.Contains(strings.ToLower(m.DisplayName+" "+m.Username+" "+m.ID), query)) {
			matches = append(matches, m)
		}
	}
	return matches
}

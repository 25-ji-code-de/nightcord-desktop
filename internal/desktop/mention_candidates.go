package desktop

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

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
		result = append(result, memberMentionCandidate(m, online))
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

func memberMentionCandidate(m member, online bool) mentionCandidate {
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
	return mentionCandidate{member: m, kind: "user", detail: detail, title: title, online: online}
}

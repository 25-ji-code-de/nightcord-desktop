package desktop

import (
	"errors"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const roleplayRoom = "nightcord-roleplay"

var defaultRoles = []string{"K", "雪", "えななん", "Amia"}

type roleplaySettings struct {
	Custom []string `json:"custom,omitempty"`
	Active string   `json:"active,omitempty"`
}
type roleplayState struct {
	roleplaySettings
	open, adding       bool
	name, error, focus string
}

func validateRole(name string, existing []string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("请输入角色名称。")
	}
	if utf8.RuneCountInString(name) > 16 {
		return "", errors.New("角色名称不能超过 16 个字符。")
	}
	for _, r := range name {
		if r == '[' || r == ']' || unicode.IsControl(r) {
			return "", errors.New("角色名称不能包含方括号或控制字符。")
		}
	}
	if name == "系统" {
		return "", errors.New("该名称已被系统或 AI 使用。")
	}
	for _, p := range aiPersonas {
		if strings.EqualFold(name, p.name) {
			return "", errors.New("该名称已被系统或 AI 使用。")
		}
	}
	for _, old := range existing {
		if strings.EqualFold(old, name) {
			return "", errors.New("已经有同名角色。")
		}
	}
	return name, nil
}
func (p *roleplayState) roles() []string { return append(slices.Clone(defaultRoles), p.Custom...) }
func (p *roleplayState) restore(saved roleplaySettings) {
	*p = roleplayState{}
	for _, value := range saved.Custom {
		if name, err := validateRole(value, p.roles()); err == nil && len(p.Custom) < 16 {
			p.Custom = append(p.Custom, name)
		}
	}
	active := saved.Active
	if !slices.Contains(p.roles(), active) {
		if active == "Yuki" {
			active = "雪"
		} else if active == "Enanan" {
			active = "えななん"
		}
	}
	if slices.Contains(p.roles(), active) {
		p.Active = active
	}
}
func (a *desktop) roleplayVisible() bool {
	return a.panel == "chat" && a.roomName == roleplayRoom && a.managedChat.auth == nil
}
func (a *desktop) roleplayEncode(text string) string {
	if a.roleplayVisible() && slices.Contains(a.roleplay.roles(), a.roleplay.Active) {
		return "[角色:" + a.roleplay.Active + "]" + text
	}
	return text
}
func decodeRoleplay(room, text string) (name, body string, ok bool) {
	if room != roleplayRoom || !strings.HasPrefix(text, "[角色:") {
		return
	}
	name, body, ok = strings.Cut(strings.TrimPrefix(text, "[角色:"), "]")
	if !ok || body == "" {
		return "", "", false
	}
	checked, err := validateRole(name, nil)
	if err != nil || checked != name {
		return "", "", false
	}
	return name, body, true
}
func (a *desktop) selectRole(name string) {
	p := &a.roleplay
	p.Active = ""
	if slices.Contains(p.roles(), name) {
		p.Active = name
	}
	p.open, p.adding, p.name, p.error, p.focus = false, false, "", "", "trigger"
	a.persist()
}
func (a *desktop) addRole() {
	p := &a.roleplay
	if len(p.Custom) >= 16 {
		p.error = "最多添加 16 个自定义角色。"
		return
	}
	name, err := validateRole(p.name, p.roles())
	if err != nil {
		p.error, p.focus = err.Error(), "input"
		return
	}
	p.Custom = append(p.Custom, name)
	a.selectRole(name)
}
func (a *desktop) removeRole(name string) {
	p := &a.roleplay
	i := slices.Index(p.Custom, name)
	if i < 0 {
		return
	}
	p.Custom = slices.Delete(p.Custom, i, i+1)
	if p.Active == name {
		p.Active = ""
	}
	p.focus = "add"
	if len(p.Custom) > 0 {
		p.focus = "role:" + p.Custom[min(i, len(p.Custom)-1)]
	}
	a.persist()
}

// Preserve the real sender separately from the displayed character. Role names
// never become account identities, and AI prefixes take precedence.
func (a *desktop) decodePublicMessage(user serverUser, text string) (member, string, *serverUser, string) {
	for _, p := range aiPersonas {
		if body, ok := strings.CutPrefix(text, "["+p.name+"]"); ok {
			return memberFor(serverUser{ID: "ai:" + p.id, Name: p.name}), body, &user, ""
		}
	}
	if name, body, ok := decodeRoleplay(a.roomName, text); ok {
		return memberFor(serverUser{Name: name}), body, &user, name
	}
	return memberFor(user), text, nil, ""
}

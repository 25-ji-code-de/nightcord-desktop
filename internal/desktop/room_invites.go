package desktop

import (
	"errors"
	"github.com/egoist/mygo/ui"
	"net/url"
	"strconv"
	"strings"
)

func parseRoomInvite(input string) (id, secret string, err error) {
	invalid := errors.New("请输入房间 ID、房间 ID 加密钥，或 Nightcord 邀请链接")
	parts := strings.Fields(input)
	if len(parts) == 1 && strings.Contains(parts[0], "://") {
		u, e := url.Parse(parts[0])
		if e != nil || u.Scheme != "https" || u.Host != "nightcord.de5.net" || u.User != nil || (u.Path != "" && u.Path != "/") {
			return "", "", invalid
		}
		q, e := url.ParseQuery(u.RawQuery)
		f, fe := url.ParseQuery(u.Fragment)
		if e != nil || fe != nil || len(q) != 1 || len(q["room"]) != 1 || len(f) > 1 || len(f["invite"]) > 1 {
			return "", "", invalid
		}
		id, secret = q.Get("room"), f.Get("invite")
		if u.Fragment != "" && (len(f["invite"]) != 1 || secret == "") {
			return "", "", invalid
		}
	} else {
		if len(parts) < 1 || len(parts) > 2 {
			return "", "", invalid
		}
		id = parts[0]
		if len(parts) == 2 {
			secret = parts[1]
		}
	}
	if !managedRoomID.MatchString(id) || secret != "" && !roomSecret.MatchString(secret) {
		return "", "", invalid
	}
	return id, secret, nil
}
func roomInviteLink(id, secret string) string {
	return accountOrigin + "/?room=" + id + "#invite=" + secret
}
func roomInviteParameters(hours, uses string) (map[string]int, error) {
	h, he := strconv.Atoi(strings.TrimSpace(hours))
	n, ne := strconv.Atoi(strings.TrimSpace(uses))
	if he != nil || ne != nil || h < 1 || h > 168 || n < 1 || n > 50 {
		return nil, errors.New("有效期须为 1–168 小时，使用次数须为 1–50 的整数")
	}
	return map[string]int{"expiresIn": h * 3600, "maxUses": n}, nil
}
func (a *desktop) roomInviteControls(c *ui.Context, disabled bool) {
	r := &a.rooms
	if r.inviteHours == "" {
		r.inviteHours = "24"
	}
	if r.inviteUses == "" {
		r.inviteUses = "1"
	}
	ui.Text(c, "创建邀请").Bold().Margin(12, 0, 4, 0)
	ui.Row(c).Gap(8).Wrap().Children(func() {
		ui.Column(c).Width(180).Gap(4).Children(func() {
			ui.Text(c, "有效期（1–168 小时）").FontSize(12)
			ui.TextInput(c, &r.inviteHours).Label("邀请有效期").Disabled(disabled).FillWidth()
		})
		ui.Column(c).Width(180).Gap(4).Children(func() {
			ui.Text(c, "使用次数（1–50 次）").FontSize(12)
			ui.TextInput(c, &r.inviteUses).Label("邀请使用次数").Disabled(disabled).FillWidth()
		})
	})
	ui.Button(c, "生成邀请链接").Disabled(disabled).OnClick(func() {
		body, err := roomInviteParameters(r.inviteHours, r.inviteUses)
		if err != nil {
			r.problem = err.Error()
			return
		}
		a.roomsDo("invite", r.current.ID, body)
	})
	if r.generatedSecret != "" {
		a.muted(c, "邀请链接仅此时可复制；密钥不会随网页地址发送到服务器。")
		ui.Button(c, "复制房间邀请").OnClick(func() { c.Services().WriteClipboard(roomInviteLink(r.current.ID, r.generatedSecret)) })
	}
}

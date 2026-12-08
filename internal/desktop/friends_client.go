package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type friendPerson struct {
	Profile   roomProfile `json:"profile"`
	State     string      `json:"state"`
	RequestID string      `json:"requestId"`
}
type friendsResponse struct {
	People    []friendPerson `json:"people"`
	Profile   *roomProfile   `json:"profile"`
	State     string         `json:"state"`
	RequestID string         `json:"requestId"`
	Next      string         `json:"next"`
	More      bool           `json:"more"`
	Code      string         `json:"code"`
}

func socialID(id string) bool {
	return strings.HasPrefix(id, "sekai:") && len(id) > 6 && len(id) <= 134 && !strings.ContainsAny(id, "\r\n\x00")
}
func friendError(code string) error {
	labels := map[string]string{
		"login_required": "请重新登录 SEKAI Pass。", "rate_limited": "请求过于频繁，请稍后再试。",
		"not_found": "未找到该账号。请检查 ID，并确认对方是否曾登录过 Nightcord。", "invalid_query": "请输入 SEKAI ID、用户名或昵称。",
		"same_account": "这是您自己的账号。", "friends_full": "您（或对方）现有的好友人数与待处理的好友请求数量之和已达到上限。",
		"request_cooldown": "好友请求被拒绝后，需等待 24 小时方可再次发送请求。", "relationship_changed": "好友状态已变更，请刷新后重试。",
	}
	if label := labels[code]; label != "" {
		return errors.New(label)
	}
	return errors.New("好友功能暂时不可用，请稍后再试。")
}

// Every request has its own deadline; the parent is canceled when its account or view changes.
func friendsRequest(ctx context.Context, session *passSession, server, path string, body any, public bool) (friendsResponse, error) {
	var result friendsResponse
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if !strings.HasPrefix(path, "/api/social/") || strings.ContainsAny(path, "\r\n#") {
		return result, friendError("")
	}
	token := ""
	if !public {
		var err error
		token, err = session.access(ctx)
		if err != nil {
			return result, err
		}
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	data, err := json.Marshal(body)
	if err != nil {
		return result, err
	}
	method := "GET"
	if body != nil {
		method = "POST"
	} else {
		data = nil
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(server, "/")+path, bytes.NewReader(data))
	if err != nil {
		return result, friendError("")
	}
	req.Header.Set("Origin", accountOrigin)
	req.Header.Set("Cache-Control", "no-store")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := passHTTP()
	client.Timeout = 15 * time.Second
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return result, ctx.Err()
		}
		return result, errors.New("好友网络请求失败，请稍后重试。")
	}
	defer res.Body.Close()
	if res.StatusCode == 401 {
		return result, errLoginExpired
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(raw) > 1<<20 || json.Unmarshal(raw, &result) != nil {
		return friendsResponse{}, friendError("")
	}
	if res.StatusCode != 200 {
		return friendsResponse{}, friendError(result.Code)
	}
	for _, p := range result.People {
		if !socialID(p.Profile.ID) || !p.Profile.Authenticated || !validFriendState(p.State) {
			return friendsResponse{}, friendError("")
		}
	}
	if result.Profile != nil && (!socialID(result.Profile.ID) || !result.Profile.Authenticated) {
		return friendsResponse{}, friendError("")
	}
	if result.Next != "" && !socialID(result.Next) {
		return friendsResponse{}, friendError("")
	}
	return result, nil
}
func validFriendState(s string) bool {
	return s == "none" || s == "friends" || s == "incoming" || s == "outgoing"
}
func profileCardLink(p roomProfile) string {
	return accountOrigin + "/?profile=" + url.QueryEscape(p.ID)
}
func sharedProfileID(raw string) string {
	target, err := browserURL(raw)
	if err != nil {
		return ""
	}
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Host != "nightcord.de5.net" || u.User != nil || (u.Path != "" && u.Path != "/") || u.Fragment != "" {
		return ""
	}
	q, err := url.ParseQuery(u.RawQuery)
	id := q.Get("profile")
	if err != nil || len(q) != 1 || len(q["profile"]) != 1 || !socialID(id) {
		return ""
	}
	return id
}

package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf16"
)

type managedRoom struct {
	VisibilityPolicy string `json:"visibilityPolicy"`
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Discoverability  string `json:"discoverability"`
	JoinPolicy       string `json:"joinPolicy"`
	OwnerID          string `json:"ownerId"`
	Status           string `json:"status"`
	Revision         int64  `json:"revision"`
}
type roomSettings struct {
	VisibilityPolicy string `json:"visibilityPolicy,omitempty"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Discoverability  string `json:"discoverability"`
	JoinPolicy       string `json:"joinPolicy"`
}
type roomCreation struct {
	roomSettings
	RequestID string `json:"requestId"`
}
type managedMember struct {
	roomProfile
	Status string `json:"status"`
}
type roomInvite struct {
	ID        string `json:"id"`
	ExpiresAt int64  `json:"expires_at"`
	MaxUses   int    `json:"max_uses"`
	Uses      int    `json:"uses"`
}
type roomsResponse struct {
	Official  []managedRoom   `json:"official"`
	Mode      string          `json:"mode"`
	Create    bool            `json:"create"`
	Discovery bool            `json:"discovery"`
	Rooms     []managedRoom   `json:"rooms"`
	Room      *managedRoom    `json:"room"`
	RoomID    string          `json:"roomId"`
	Role      string          `json:"role"`
	Cursor    string          `json:"cursor"`
	Members   []managedMember `json:"members"`
	Invites   []roomInvite    `json:"invites"`
	Secret    string          `json:"secret"`
	InviteID  string          `json:"inviteId"`
	ExpiresAt int64           `json:"expiresAt"`
	Syncing   bool            `json:"syncing"`
	Code      string          `json:"code"`
}

var managedRoomID = regexp.MustCompile(`^r_[a-f0-9]{32}$`)
var roomSecret = regexp.MustCompile(`^[a-f0-9]{64}$`)

type roomsError struct {
	Code   string
	Status int
}

func (e *roomsError) Error() string {
	names := map[string]string{
		"visibility_confirmation_required": "房间显示规则已变更，请确认允许的状态后继续",
		"visibility_not_allowed":           "房间规则不允许使用此显示状态",
		"invalid_visibility_policy":        "请选择有效的成员显示规则",
		"invalid_visibility":               "请选择有效的显示状态",
		"invalid_reply":                    "回复的消息已不可用，请取消回复后重试",
		"room_archived":                    "房间已归档，不能发送新消息",
		"daily_limit":                      "房间今日消息额度已用完",
		"room_capacity":                    "房间消息存储已满",
		"message_id_conflict":              "消息编号与原文不一致，请先核对历史",
		"auth_pending":                     "身份正在续期，请稍后沿用原编号重试",
		"connection_limit":                 "此账号的房间连接已达上限",
		"rooms_disabled":                   "服务器尚未启用用户房",
		"rooms_read_only":                  "用户房当前只读",
		"creation_paused":                  "服务器暂停创建房间",
		"discovery_paused":                 "服务器暂停公开目录",
		"creation_quota":                   "创建房间额度已用完",
		"request_id_conflict":              "创建请求编号与原参数不一致",
		"not_found":                        "房间不存在或你无权访问",
		"owner_required":                   "仅房主可执行此操作",
		"invite_unavailable":               "邀请已失效、用尽或不适用于此账号",
		"room_full":                        "房间成员已满",
		"transfer_required":                "房主需先转让房间才能退出",
		"rate_limited":                     "操作过快，请稍后重试",
		"login_required":                   "登录已失效，请重新登录",
		"invalid_room":                     "房间资料或模式无效",
		"invite_limit":                     "有效邀请已达上限",
	}
	if value, ok := names[e.Code]; ok {
		return value
	}
	return "用户房请求失败，请稍后刷新重试"
}
func validateRoomSettings(s roomSettings) error {
	if s.VisibilityPolicy != "" && !validVisibility(s.VisibilityPolicy) {
		return errors.New("请选择有效的成员显示规则")
	}
	if strings.TrimSpace(s.Name) == "" || len(utf16.Encode([]rune(s.Name))) > 60 || len(utf16.Encode([]rune(s.Description))) > 280 {
		return errors.New("房名需为 1–60 个 UTF-16 单位，简介最多 280 个")
	}
	if (s.Discoverability != "listed" && s.Discoverability != "unlisted") || (s.JoinPolicy != "open" && s.JoinPolicy != "invite") || (s.Discoverability == "listed" && s.JoinPolicy != "open") {
		return errors.New("房间加入方式无效")
	}
	return nil
}
func managedPath(id, suffix string) string { return "/api/rooms/" + id + suffix }
func roomsRequest(ctx context.Context, s *passSession, origin, method, path string, body any) (roomsResponse, error) {
	var result roomsResponse
	if s == nil {
		return result, errLoginExpired
	}
	u, err := url.Parse(path)
	if err != nil || u.IsAbs() || u.Host != "" || u.Fragment != "" || !(u.Path == "/api/rooms" || strings.HasPrefix(u.Path, "/api/rooms/") || u.Path == "/api/me/rooms") || strings.ContainsAny(path, "\r\n") {
		return result, errors.New("用户房请求地址无效")
	}
	// The current main exposes capabilities and discovery to guests, without
	// sending the account token. All other endpoints still require authentication.
	public := method == "GET" && (u.Path == "/api/rooms/config" || u.Path == "/api/rooms")
	token := ""
	if !public {
		token, err = s.access(ctx)
		if err != nil {
			return result, err
		}
	}
	endpoint := accountRequest{method: method, address: s.server + path, origin: origin, token: token}
	req, err := endpoint.request(ctx, body, errors.New("用户房服务器地址无效"))
	if err != nil {
		return result, err
	}
	res, err := passHTTP().Do(req)
	if err != nil {
		return result, errors.New("用户房网络请求失败；创建请沿用原编号重试，其他操作先刷新核对结果")
	}
	defer res.Body.Close()
	if !decodeAccountResponse(res.Body, &result) {
		return roomsResponse{}, errors.New("用户房服务响应无效")
	}
	if res.StatusCode != 200 && res.StatusCode != 202 {
		return roomsResponse{}, &roomsError{Code: result.Code, Status: res.StatusCode}
	}
	if res.StatusCode == 202 {
		result.Syncing = true
	}
	if err := result.validate(s.profile.ID, u.Path); err != nil {
		return roomsResponse{}, err
	}
	return result, nil
}

func (result roomsResponse) validate(owner, path string) error {
	if result.Room != nil {
		if !managedRoomID.MatchString(result.Room.ID) || !strings.HasPrefix(result.Room.OwnerID, "sekai:") || (result.Role == "owner" && result.Room.OwnerID != owner) {
			return errors.New("房间身份响应不一致")
		}
		if strings.HasPrefix(path, "/api/rooms/r_") && strings.Split(strings.TrimPrefix(path, "/api/rooms/"), "/")[0] != result.Room.ID {
			return errors.New("房间响应目标不一致")
		}
	}
	if result.Role != "" && result.Role != "owner" && result.Role != "member" {
		return errors.New("房间角色响应无效")
	}
	for _, r := range result.Rooms {
		if !managedRoomID.MatchString(r.ID) {
			return errors.New("用户房列表标识无效")
		}
	}
	if result.RoomID != "" && !managedRoomID.MatchString(result.RoomID) {
		return errors.New("创建结果标识无效")
	}
	if result.Secret != "" && !roomSecret.MatchString(result.Secret) {
		return errors.New("邀请响应无效")
	}
	return nil
}

func roomPages(ctx context.Context, s *passSession, origin, path string) ([]managedRoom, error) {
	var rows []managedRoom
	cursor := ""
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		r, err := roomsRequest(ctx, s, origin, "GET", path+"?cursor="+url.QueryEscape(cursor), nil)
		if err != nil {
			return nil, err
		}
		rows = append(rows, r.Rooms...)
		if r.Cursor == "" {
			return rows, nil
		}
		if seen[r.Cursor] || len(r.Cursor) > 200 {
			return nil, errors.New("用户房分页游标未前进")
		}
		seen[r.Cursor] = true
		cursor = r.Cursor
	}
	return nil, fmt.Errorf("用户房列表超过本次同步上限，请稍后重试")
}

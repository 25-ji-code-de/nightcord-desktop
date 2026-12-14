package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
)

type dmConversation struct {
	Revision       int64       `json:"-"`
	Incoming       int64       `json:"incoming"`
	ReadIncoming   int64       `json:"readIncoming"`
	ID             string      `json:"id"`
	OwnerID        string      `json:"ownerId"`
	Peer           roomProfile `json:"peer"`
	Version        int64       `json:"version"`
	State          string      `json:"state"`
	Initiator      string      `json:"initiator"`
	RefuseIncoming bool        `json:"refuseIncoming"`
	LastSeq        int64       `json:"lastSeq"`
	UpdatedAt      int64       `json:"updatedAt"`
	ReadSeq        int64       `json:"readSeq"`
	Unread         int         `json:"unread"`
	Hidden         bool        `json:"hidden"`
}
type dmMessage struct {
	Seq       int64  `json:"seq"`
	SenderID  string `json:"senderId"`
	ClientID  string `json:"clientMessageId"`
	Timestamp int64  `json:"timestamp"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	ReplyTo   int64  `json:"replyTo,omitempty"`
}
type dmResponse struct {
	Mode          string           `json:"mode"`
	Enabled       bool             `json:"enabled"`
	Conversations []dmConversation `json:"conversations"`
	Conversation  *dmConversation  `json:"conversation"`
	Messages      []dmMessage      `json:"messages"`
	Message       *dmMessage       `json:"message"`
	Next          string           `json:"next"`
	More          bool             `json:"more"`
	Revision      int64            `json:"revision"`
	Code          string           `json:"code"`
}

var dmID = regexp.MustCompile(`^[a-f0-9]{64}$`)

func dmError(code string) error {
	descriptions := map[string]string{
		"invalid_reply":        "回复的消息已不可用，请取消回复后重试",
		"dm_disabled":          "服务器未开放私信",
		"dm_read_only":         "服务器私信当前只读",
		"login_required":       "登录已失效，请重新登录",
		"peer_unavailable":     "无法从当前房间联系此账号",
		"request_pending":      "等待对方接受申请",
		"request_rejected":     "私信申请已被拒绝",
		"recipient_refused":    "对方已拒收私信",
		"rate_limited":         "操作过快，请稍后重试",
		"request_rate_limited": "新私信申请已达限额",
		"conversation_full":    "会话存储已满",
		"not_found":            "会话不存在或无访问权限",
		"message_id_conflict":  "重试内容与原消息不一致",
		"auth_unavailable":     "身份服务暂时不可用",
	}
	if text, ok := descriptions[code]; ok {
		return errors.New(text)
	}
	return errors.New("私信请求未完成，请刷新或稍后重试")
}
func dmRequest(ctx context.Context, session *passSession, origin, method, path string, body any) (dmResponse, error) {
	var result dmResponse
	if session == nil {
		return result, errLoginExpired
	}
	if !strings.HasPrefix(path, "/api/dm/") || strings.ContainsAny(path, "\r\n#") {
		return result, errors.New("私信请求地址无效")
	}
	var token string
	var err error
	if method != "GET" || path != "/api/dm/config" {
		token, err = session.access(ctx)
		if err != nil {
			return result, err
		}
	}
	var data []byte
	if body != nil {
		data, err = json.Marshal(body)
		if err != nil {
			return result, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, session.server+path, bytes.NewReader(data))
	if err != nil {
		return result, errors.New("私信服务器地址无效")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Origin", origin)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := passHTTP().Do(req)
	if err != nil {
		return result, errors.New("私信网络请求失败；消息仍保留，可使用原消息编号重试")
	}
	defer res.Body.Close()
	data, err = io.ReadAll(io.LimitReader(res.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 || json.Unmarshal(data, &result) != nil {
		return dmResponse{}, errors.New("私信服务响应无效")
	}
	if res.StatusCode == 401 {
		return dmResponse{}, errLoginExpired
	}
	if res.StatusCode != 200 {
		return dmResponse{}, dmError(result.Code)
	}
	if err := result.validate(session.profile.ID, path); err != nil {
		return dmResponse{}, err
	}
	return result, nil
}

func (c dmConversation) validFor(owner string) bool {
	return dmID.MatchString(c.ID) && c.OwnerID == owner && strings.HasPrefix(c.Peer.ID, "sekai:") && c.Peer.ID != owner
}

func (result dmResponse) validate(owner, path string) error {
	if result.Conversation != nil && !result.Conversation.validFor(owner) {
		return errors.New("私信会话身份不一致")
	}
	for _, c := range result.Conversations {
		if !c.validFor(owner) {
			return errors.New("私信列表身份不一致")
		}
	}
	if result.Next != "" && !dmID.MatchString(result.Next) {
		return errors.New("私信分页游标无效")
	}
	if cv := result.Conversation; cv != nil {
		if strings.HasPrefix(path, "/api/dm/conversations/") && !strings.HasPrefix(path, dmPath(cv.ID, "")) {
			return errors.New("私信响应会话不匹配")
		}
		messages := append([]dmMessage(nil), result.Messages...)
		if result.Message != nil {
			messages = append(messages, *result.Message)
		}
		for _, m := range messages {
			if m.Seq <= 0 || m.Seq > cv.LastSeq || (m.SenderID != cv.OwnerID && m.SenderID != cv.Peer.ID) {
				return errors.New("私信消息身份或序号无效")
			}
		}
	}
	return nil
}

func dmPath(id, action string) string { return fmt.Sprintf("/api/dm/conversations/%s%s", id, action) }

package desktop

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"
)

type roomsResult struct {
	memberCursor string
	response     roomsResponse
	config       roomsResponse
	mine, public []managedRoom
	members      []managedMember
	invites      []roomInvite
	notice       string
	err          error
}

type roomsJob struct {
	noticeAfterLoad    string
	directoryKey       roomDirectoryKey
	cancel             context.CancelFunc
	result             chan roomsResult
	action, id, secret string
}

func (a *desktop) roomsDo(action, id string, body any) {
	r := &a.rooms
	if !a.devFeatures && action == "list" {
		a.loadRoomDirectory(r.directoryMine, "", true)
		return
	}
	if (r.auth == nil && action != "list") || r.job != nil {
		return
	}
	if action != "list" && action != "config" && action != "create" && !managedRoomID.MatchString(id) {
		r.problem = "请输入有效的 r_ 房间 ID"
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	job := &roomsJob{cancel: cancel, result: make(chan roomsResult, 1), action: action, id: id}
	if action == "preview" {
		job.secret = r.joinSecret
		if !roomSecret.MatchString(job.secret) {
			cancel()
			r.problem = "请输入邀请中的 64 位密钥"
			return
		}
		body = map[string]string{"secret": job.secret}
	}
	if action == "get" || action == "list" {
		r.confirm = nil
	}
	r.job = job
	r.problem = ""
	r.notice = ""
	s, origin := r.auth, r.origin
	mainMembers := !a.devFeatures
	memberCursor := r.memberCursor
	if mainMembers && (action == "members" || action == "members-more" || action == "invites") {
		r.admin.loadAction = action
	}
	if s == nil {
		s = &passSession{server: strings.TrimRight(a.serverURL, "/")}
	}
	if origin == "" {
		origin = accountOrigin
	}
	go job.run(ctx, s, origin, body, mainMembers, memberCursor)
}

func (job *roomsJob) run(ctx context.Context, session *passSession, origin string, body any, mainMembers bool, memberCursor string) {
	action, id := job.action, job.id
	var out roomsResult
	request := func(method, path string, body any) roomsResponse {
		if out.err != nil {
			return roomsResponse{}
		}
		value, err := roomsRequest(ctx, session, origin, method, path, body)
		out.err = err
		return value
	}
	switch action {
	case "config":
		out.config = request("GET", "/api/rooms/config", nil)
	case "list":
		out.config = request("GET", "/api/rooms/config", nil)
		if out.err == nil && (out.config.Mode == "on" || out.config.Mode == "read-only") {
			if session.oauth != nil {
				out.mine, out.err = roomPages(ctx, session, origin, "/api/me/rooms")
			}
			if out.err == nil && out.config.Discovery {
				out.public, out.err = roomPages(ctx, session, origin, "/api/rooms")
				if out.err != nil {
					out.notice = "公开目录读取失败；我的房间已更新"
					out.err = nil
				}
			}
		}
	case "get":
		out.response = request("GET", managedPath(id, ""), nil)
	case "create":
		out.response = request("POST", "/api/rooms", body)
	case "update":
		out.response = request("PATCH", managedPath(id, ""), body)
	case "members", "members-more":
		if action != "members-more" || !mainMembers {
			memberCursor = ""
		}
		out = job.loadMembers(ctx, session, origin, memberCursor, mainMembers)
	case "invites":
		out.response = request("GET", managedPath(id, "/invites"), nil)
		out.invites = out.response.Invites
	case "preview":
		out.response = request("POST", managedPath(id, "/invites/preview"), body)
	case "accept":
		out.response = request("POST", managedPath(id, "/invites/accept"), body)
	case "invite":
		out.response = request("POST", managedPath(id, "/invites"), body)
	default:
		out.response = request("POST", managedPath(id, "/"+action), body)
	}
	job.result <- out
}

func (job *roomsJob) loadMembers(ctx context.Context, session *passSession, origin, cursor string, singlePage bool) roomsResult {
	var out roomsResult
	seen := map[string]bool{}
	for index := range 100 {
		page, err := roomsRequest(ctx, session, origin, "GET", managedPath(job.id, "/members?cursor="+url.QueryEscape(cursor)), nil)
		out.err = err
		if singlePage {
			out.members, out.memberCursor = page.Members, page.Cursor
			if page.Cursor != "" && (page.Cursor == cursor || len(page.Cursor) > 200) {
				out.err = errors.New("成员分页无法继续")
			}
			return out
		}
		out.members = append(out.members, page.Members...)
		if err != nil || page.Cursor == "" {
			break
		}
		if seen[page.Cursor] || index == 99 {
			out.err = errors.New("成员分页无法继续")
			break
		}
		seen[page.Cursor] = true
		cursor = page.Cursor
	}
	return out
}

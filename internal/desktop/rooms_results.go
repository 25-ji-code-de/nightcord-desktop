package desktop

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) pollRooms(c *ui.Context) {
	a.resumeRoomDestination()
	r := &a.rooms
	if r.auth == nil && r.job == nil {
		return
	}
	if r.auth != a.pass {
		a.closeRooms()
		return
	}
	if r.job == nil {
		return
	}
	select {
	case result := <-r.job.result:
		job := r.job
		job.cancel()
		r.job = nil
		a.finishRoomJob(job, result)
	default:
		schedulePoll(c, 50*time.Millisecond)
	}
}

func (a *desktop) finishRoomJob(job *roomsJob, result roomsResult) {
	r := &a.rooms
	if job.action == "directory" {
		a.finishRoomDirectory(job, result)
		return
	}
	if !a.devFeatures && result.err == nil && !roomReadAction(job.action) {
		// Even an incomplete success payload may have changed the directory.
		// Dynamic member/invitation endpoint IDs are writes as well.
		r.directory.cache = nil
	}
	if !a.devFeatures && result.err == nil && result.response.Room == nil && (job.action == "update" || job.action == "create" && result.response.RoomID == "") {
		result.err = errors.New("操作结果尚未确认，请保留当前资料并重试。")
	}
	if result.err != nil {
		a.failRoomJob(job, result.err)
		return
	}
	r.notice = result.notice
	if job.noticeAfterLoad != "" {
		r.notice = job.noticeAfterLoad
		r.admin.focusTitle = true
	}
	if !a.devFeatures {
		r.confirm = nil
	}
	switch job.action {
	case "config":
		r.config = result.config
		a.resumeRoomDestination()
	case "leave":
		a.clearRoomMembership(job.id)
		a.roomsDo("list", "", nil)
	default:
		a.applyRoomScreen(job, result)
		a.applyRoomResponse(job, result.response)
		a.refreshRoomAdmin(job, result.response)
	}
}

func (a *desktop) clearRoomMembership(id string) {
	if a.managedChat.room.ID == id {
		a.closeManagedChat()
	}
	r := &a.rooms
	r.current = nil
	r.role = ""
	r.generatedSecret, r.generatedInviteID, r.previewSecret = "", "", ""
	r.members = nil
	r.invites = nil
	a.roomsEpoch++
}

func (a *desktop) failRoomJob(job *roomsJob, err error) {
	r := &a.rooms
	if job.action == "config" {
		a.roomDestination = nil
	}
	r.problem = err.Error()
	var denied *roomsError
	if errors.As(err, &denied) && (denied.Status == 401 || denied.Status == 403 || denied.Status == 404) {
		a.clearRoomMembership(job.id)
		r.confirm = nil
		r.joinSecret = ""
		r.joinID = ""
		r.form = roomSettings{}
		r.screen = "list"
		r.admin = roomAdminState{}
	}
}

func (a *desktop) applyRoomScreen(job *roomsJob, result roomsResult) {
	r := &a.rooms
	switch job.action {
	case "list":
		r.config = result.config
		r.mine = result.mine
		r.public = result.public
		r.screen = "list"
	case "members", "members-more":
		if job.action == "members" {
			r.members = nil
		}
		for _, m := range result.members {
			found := false
			for i, old := range r.members {
				if old.ID == m.ID {
					r.members[i] = m
					found = true
					break
				}
			}
			if !found {
				r.members = append(r.members, m)
			}
		}
		r.memberCursor = result.memberCursor
		r.admin.loadAction = ""
		r.screen = "members"
	case "invites":
		r.admin.loadAction = ""
		r.invites = result.invites
		r.screen = "invites"
	case "update":
		if !a.devFeatures {
			r.screen = "settings"
			r.admin.savedNotice = true
			r.notice = "房间设置已保存。"
		} else {
			r.screen = "detail"
		}
	case "preview":
		r.previewSecret = job.secret
		r.joinID = job.id
		r.joinSecret = ""
		a.roomsEpoch++
		r.screen = "preview"
	default:
		r.screen = "detail"
	}
}

func (a *desktop) applyRoomResponse(job *roomsJob, response roomsResponse) {
	r := &a.rooms
	if response.Room != nil {
		room := a.acceptRoomMetadata(*response.Room)
		r.current = &room
		if response.Room.Revision >= room.Revision {
			r.role = response.Role
		}
		if r.role != "" && r.auth != nil {
			r.role = "member"
			if room.OwnerID == r.auth.profile.ID {
				r.role = "owner"
			}
		}
		r.form = settingsForRoom(room)
	}
	if !a.devFeatures && job.action == "update" {
		r.admin.saved = r.form
	}
	if !a.devFeatures && job.action == "create" && response.Room != nil && r.current != nil && r.role != "" {
		r.enterID = ""
		a.openManagedChat(*r.current)
	}
	if r.current != nil && r.role != "" && r.enterID == r.current.ID && (job.action == "get" || job.action == "preview" || job.action == "join" || job.action == "accept") {
		r.enterID = ""
		r.joinSecret, r.previewSecret = "", ""
		a.openManagedChat(*r.current)
	}
	if job.action != "list" && job.action != "members" {
		r.syncing = response.Syncing
	}
	if job.action == "create" {
		r.creation = nil
		if response.Room == nil && response.RoomID != "" {
			r.current = nil
			r.role = ""
			r.form = roomSettings{}
			r.admin = roomAdminState{}
			r.joinID = response.RoomID
			r.notice = "房间已创建；当前账号已不是成员，请在我的房间核对"
			r.screen = "list"
		}
	}
	if job.action == "accept" {
		r.joinSecret = ""
		r.previewSecret = ""
		a.roomsEpoch++
	}
}

func (a *desktop) refreshRoomAdmin(job *roomsJob, response roomsResponse) {
	r := &a.rooms
	if job.action == "invite" && response.Secret != "" {
		r.generatedSecret = response.Secret
		r.generatedInviteID = response.InviteID
		r.screen = "detail"
		if !a.devFeatures {
			r.screen = "invites"
			r.admin.focusInvite = true
			a.roomsDo("invites", job.id, nil)
		}
	}
	if memberMutation(job.action) {
		if !a.devFeatures {
			r.screen = "members"
		}
		r.generatedSecret, r.generatedInviteID = "", ""
		r.invites = nil
		a.roomsDo("members", job.id, nil)
		if !a.devFeatures && r.job != nil {
			r.job.noticeAfterLoad = roomMemberActionNotice(job.action)
		}
	}
	if job.action == "archive" {
		if !a.devFeatures {
			r.screen = "settings"
			r.admin.saved = r.form
			r.notice = "房间已归档。"
		}
		r.generatedSecret, r.generatedInviteID = "", ""
		r.invites = nil
	}
	if strings.HasSuffix(job.action, "/revoke") {
		if !a.devFeatures {
			r.screen = "invites"
		}
		if r.generatedInviteID == "" || job.action == "invites/"+url.PathEscape(r.generatedInviteID)+"/revoke" {
			r.generatedSecret, r.generatedInviteID = "", ""
		}
		a.roomsDo("invites", job.id, nil)
		if !a.devFeatures && r.job != nil {
			r.job.noticeAfterLoad = "邀请已撤销。"
		}
	}
}

package desktop

import (
	"github.com/egoist/mygo/ui"
)

type roomsState struct {
	directory                                          roomDirectoryState
	memberCursor                                       string
	admin                                              roomAdminState
	policyFocus                                        string
	directoryMine                                      bool
	enterID                                            string
	inviteHours, inviteUses                            string
	scroll                                             ui.ScrollState
	confirm                                            *roomConfirmation
	versions                                           map[string]managedRoom
	auth                                               *passSession
	origin                                             string
	config                                             roomsResponse
	job                                                *roomsJob
	mine, public                                       []managedRoom
	current                                            *managedRoom
	role, screen, problem, notice                      string
	form                                               roomSettings
	creation                                           *roomCreation
	joinID, joinSecret, previewSecret, generatedSecret string
	members                                            []managedMember
	invites                                            []roomInvite
	syncing                                            bool
	generatedInviteID                                  string
}

func (a *desktop) closeRooms() {
	a.closeManagedChat()
	if a.rooms.job != nil {
		a.rooms.job.cancel()
	}
	a.rooms = roomsState{}
	a.roomsEpoch++
}

func (a *desktop) openRoomLobby() {
	if a.guardRoomNavigation(a.openRoomLobby) {
		return
	}
	a.roomDestination = nil
	a.rooms.admin = roomAdminState{}
	if a.managedChat.auth != nil {
		a.closeManagedChat()
	}
	if a.rooms.job != nil {
		a.rooms.job.cancel()
		a.rooms.job = nil
	}
	a.captureReading()
	a.persist()
	a.rooms.enterID = ""
	a.rooms.directoryMine = false
	a.rooms.current = nil
	a.rooms.screen, a.rooms.role = "list", ""
	a.rooms.generatedSecret, a.rooms.generatedInviteID, a.rooms.previewSecret, a.rooms.joinSecret = "", "", "", ""
	a.rooms.confirm = nil
	a.roomsEpoch++
	a.openRooms()
	if !a.devFeatures && a.rooms.job == nil {
		a.loadRoomDirectory(false, "", false)
	}
}

// Opening settings/members within a room keeps its transport and draft.
// Only the lobby, another destination or account revocation leaves the room.
func (a *desktop) openRooms() {
	a.loginOpen = false
	a.panel = "rooms"
	a.mentionPicker = false
	if a.managedChat.auth != nil && a.managedChat.auth == a.pass {
		d := &a.managedChat
		r := &a.rooms
		r.auth = a.pass
		r.origin = d.origin
		r.config.Mode = d.mode
		room := d.room
		r.current = &room
		r.screen = "detail"
		r.role = "member"
		if room.OwnerID == a.pass.profile.ID {
			r.role = "owner"
		}
		r.form = settingsForRoom(room)
		return
	}
	if a.rooms.auth != a.pass || a.rooms.config.Mode == "" && a.rooms.job == nil {
		if !a.live && a.pass == nil {
			return
		}
		a.closeRooms()
		a.rooms.auth = a.pass
		a.rooms.origin = accountOrigin
		a.roomsDo("list", "", nil)
	}
}

func (a *desktop) roomsCreate() {
	r := &a.rooms
	if r.job != nil || r.config.Mode != "on" || !r.config.Create {
		return
	}
	if r.creation == nil {
		if err := validateRoomSettings(r.form); err != nil {
			r.problem = err.Error()
			return
		}
		r.creation = &roomCreation{roomSettings: r.form, RequestID: randomToken()}
	}
	a.roomsDo("create", "", *r.creation)
}

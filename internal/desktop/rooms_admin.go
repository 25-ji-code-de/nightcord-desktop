package desktop

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

type roomAdminState struct {
	memberQuery, memberMenu string
	focusMember             string
	loadAction              string
	banned                  bool
	page, room              string
	saved                   roomSettings
	savedNotice             bool
	leave                   func()
	bypass                  bool
	focusTitle              bool
	focusInvite             bool
}

func (a *desktop) roomPanelColor() ui.Color {
	if a.paletteName == "plum-orchid" {
		return ui.Hex("#261D33")
	}
	return a.settingsPanelColor()
}

func normalizedRoomForm(f roomSettings) roomSettings {
	f.Name = strings.TrimSpace(f.Name)
	if f.VisibilityPolicy == "" {
		f.VisibilityPolicy = "hidden"
	}
	return f
}

func (a *desktop) roomFormDirty() bool {
	r := &a.rooms
	return !a.devFeatures && a.panel == "rooms" && (r.screen == "create" || r.screen == "settings") && normalizedRoomForm(r.form) != normalizedRoomForm(r.admin.saved)
}

// Run navigation only after the current form's owner has confirmed discarding it.
// The closure lives in roomsState, so logout/revocation discards it with that scope.
func (a *desktop) guardRoomNavigation(action func()) bool {
	r := &a.rooms
	if a.devFeatures || a.panel != "rooms" || r.admin.bypass {
		return false
	}
	if r.job != nil && (r.job.action == "directory" || r.screen != "list" && r.screen != "") {
		if roomReadAction(r.job.action) {
			// Loads do not lock navigation. Dropping this job also prevents its
			// late result from restoring a page the user has already left.
			r.job.cancel()
			r.job = nil
		} else {
			r.notice = "正在处理，请稍候。"
			return true
		}
	}
	if !a.roomFormDirty() {
		if a.roomDestination != nil || r.enterID != "" {
			r.joinSecret, r.previewSecret, r.joinID, r.enterID = "", "", "", ""
		}
		a.roomDestination = nil
		r.generatedSecret, r.generatedInviteID = "", ""
		r.admin.memberMenu = ""
		return false
	}
	r.admin.leave = action
	return true
}

func (a *desktop) roomAdminPage(page string) {
	r := &a.rooms
	if a.guardRoomNavigation(func() { a.roomAdminPage(page) }) {
		return
	}
	r.screen = page
	r.scroll = ui.ScrollState{}
	r.generatedSecret, r.generatedInviteID = "", ""
	r.problem, r.notice = "", ""
	r.admin.page = ""
	if page == "settings" && r.current != nil {
		r.form = settingsForRoom(*r.current)
	}
	a.ensureRoomAdmin()
}

func (a *desktop) ensureRoomAdmin() {
	r := &a.rooms
	id := ""
	if r.current != nil {
		id = r.current.ID
	}
	if r.admin.page == r.screen && r.admin.room == id {
		return
	}
	r.admin = roomAdminState{page: r.screen, room: id, saved: r.form, focusTitle: true}
	r.scroll = ui.ScrollState{}
}

func (a *desktop) roomAdminBack() {
	if a.guardRoomNavigation(a.roomAdminBack) {
		return
	}
	switch a.rooms.screen {
	case "create", "preview", "entry":
		a.openRoomLobby()
	case "detail":
		if a.rooms.current != nil && a.rooms.role != "" {
			a.openManagedChat(*a.rooms.current)
		} else {
			a.openRoomLobby()
		}
	default:
		a.roomAdminPage("detail")
	}
}

package desktop

import "strings"

const defaultServerURL = "https://chat.nightcord.de5.net"

// Only route links whose web origin belongs to the currently selected service.
// An official invitation must never send its secret to a custom server.
// Other URLs retain the normal browser behavior.
func (a *desktop) openNativeLink(raw string) bool {
	if a.devFeatures || strings.TrimRight(a.serverURL, "/") != defaultServerURL {
		return false
	}
	target, err := browserURL(raw)
	if err != nil {
		return false
	}
	if id := sharedProfileID(target); id != "" {
		a.openSharedProfileDestination(id)
		return true
	}
	if id, secret, err := parseRoomInvite(target); err == nil {
		a.enterRoomDestination(id, secret)
		return true
	}
	return false
}

func (a *desktop) openSharedProfileDestination(id string) {
	if !socialID(id) {
		return
	}
	a.ensureFriends()
	a.closeProfileCard()
	a.profileOpen, a.loginOpen, a.voiceOpen, a.drawerOpen = true, false, false, false
	a.profile = member{}
	a.profileView = profileViewState{}
	a.friends.profile = nil
	a.friends.resolved = false
	a.friends.confirm = ""
	a.friends.sharedID = id
	a.friends.sharedOverlay = true
	a.friends.sharedContext = a.sharedProfileContext()
	a.friends.focus = false
	a.friendsDo("shared", friendPerson{Profile: roomProfile{ID: id}}, "")
}

// Keep an in-place lookup bound to its original page and conversation. Account
// identity is tracked separately by friends.auth, allowing first-login resume.
func (a *desktop) sharedProfileContext() string {
	return a.panel + "\x00" + a.roomName + "\x00" + a.managedChat.room.ID + "\x00" + a.dm.selected
}

func (a *desktop) clearSharedProfile() {
	f := &a.friends
	if f.sharedOverlay {
		a.profileOpen = false
	}
	if f.job != nil && f.job.kind == "shared" {
		f.job.cancel()
		f.job = nil
	}
	f.sharedID, f.sharedContext, f.sharedOverlay = "", "", false
}

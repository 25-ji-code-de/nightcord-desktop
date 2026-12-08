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
	if a.guardRoomNavigation(func() { a.openSharedProfileDestination(id) }) {
		return
	}
	a.ensureFriends()
	a.friends.tab = "search"
	a.openFriends()
	a.profileOpen, a.loginOpen = false, false
	a.closeProfileCard()
	a.friends.query = profileCardLink(roomProfile{ID: id})
	a.friends.results = nil
	a.friends.resolved = false
	a.friends.confirm = ""
	a.searchFriends()
}

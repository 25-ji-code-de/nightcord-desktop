package desktop

import (
	"encoding/hex"
	"slices"
)

func validScopeKey(key string) bool {
	if len(key) != 64 {
		return false
	}
	_, err := hex.DecodeString(key)
	return err == nil
}

// Managed message sequences are stable across pages and reconnects. Only read
// markers are stored, never the private message text, author or draft.
func (a *desktop) managedInboxReads() map[int]bool {
	d := &a.managedChat
	if d.auth == nil || !managedRoomID.MatchString(d.room.ID) {
		return map[int]bool{}
	}
	key := scopeKey(d.auth.server, "managed-inbox:"+d.room.ID, d.auth.profile.ID)
	if d.readScope == key && d.readMessages != nil {
		return d.readMessages
	}
	if a.managedInbox == nil {
		a.managedInbox = map[string]map[int]bool{}
	}
	if a.managedInbox[key] == nil {
		a.managedInbox[key] = map[int]bool{}
	}
	d.readScope, d.readMessages = key, a.managedInbox[key]
	return d.readMessages
}

func trimInboxReads(read map[int]bool) {
	ids := make([]int, 0, len(read))
	for id, value := range read {
		if id <= 0 || !value {
			delete(read, id)
		} else {
			ids = append(ids, id)
		}
	}
	if len(ids) <= 2000 {
		return
	}
	slices.Sort(ids)
	for _, id := range ids[:len(ids)-2000] {
		delete(read, id)
	}
}

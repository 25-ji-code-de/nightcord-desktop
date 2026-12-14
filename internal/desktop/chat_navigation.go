package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) goChat(bottom bool) {
	if a.guardRoomNavigation(func() { a.goChat(bottom) }) {
		return
	}
	a.clearSharedProfile()
	a.returnToOfficialRoom()
	a.panel = "chat"
	a.mentionPicker = false
	a.completion = completionState{}
	if bottom {
		a.highlightID = 0
		a.list.ScrollToEnd()
	}
}

func (a *desktop) jumpTo(id int) {
	if !a.devFeatures && a.managedChat.auth != nil {
		a.panel = "room-chat"
		a.managedChat.jump.highlight = int64(id)
		a.managedChat.jump.until = time.Now().Add(2 * time.Second)
		for i, m := range a.managedChat.messages {
			if m.Seq == int64(id) {
				a.managedChat.list.ScrollTo(i, ui.Center)
				break
			}
		}
		return
	}
	a.goChat(false)
	a.highlightID = id
	a.highlightStarted = time.Time{}
	for i, m := range a.messages {
		if m.id == id {
			a.list.ScrollTo(i, ui.Center)
			break
		}
	}
}

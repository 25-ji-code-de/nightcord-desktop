package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const (
	navigationWidth = 56
	membersWidth    = 280
	headerHeight    = 49
)

func (a *desktop) view(c *ui.Context) {
	if a.panel != "help" && a.help.mounted {
		a.help = helpState{}
		a.helpQuery = ""
		a.helpRenderedQuery = ""
	}
	a.drain(c.Services())
	a.pollFrame(c)
	a.prepareLayout(c)
	a.messageFrame = &messageFrame{}
	defer func() { a.messageFrame = nil }()
	if !a.devFeatures {
		a.prepareVisibleFolds(c)
		defer func() { a.foldsPreparedForView = false }()
	}
	a.syncToolResults()
	a.syncPanelState(c)
	a.bindShortcuts(c)
	surface := a.mainSurface(c)
	a.overlays(c)
	a.attachmentDropTarget(c, surface)
	a.finishFrame()
}

func (a *desktop) pollFrame(c *ui.Context) {
	a.pollVoiceActivity(c)
	a.pollMessageHighlight(c)
	a.pollAttachmentAudio(c)
	a.pollFileDownloads(c)
	a.beginImageMediaFrame(c)
	a.dm.compact = a.dmCompact(c)
	a.pollDMConfig(c)
	a.pollDM(c)
	a.pollFriends(c)
	if !a.devFeatures && a.panel == "activity" {
		a.panel = "chat"
	}
	a.pollRooms(c)
	a.pollManagedChat(c)
	a.pollPrivateJumps(c)
	a.observeManagedReading(c)
	a.pollAlerts(c)
	a.pollSystemNotices(c)
}

func (a *desktop) prepareLayout(c *ui.Context) {
	if !a.roleplayVisible() {
		a.openRolePicker(false)
	}
	if c.Preferences().ReduceMotion {
		c.DisableAnimations()
	}
	width, _ := c.Size()
	a.mobile = width <= 768 || a.iosLayout && width <= 1024 && c.Preferences().Pointer == ui.PointerCoarse
	if a.devFeatures {
		a.syncActivity()
	}
}

func (a *desktop) prepareVisibleFolds(c *ui.Context) {
	scope := "public:" + a.activeScope
	if a.managedChat.auth != nil {
		scope = "managed:" + a.managedChat.room.ID
	}
	a.prepareFolds(scope, a.toolMessages())
	a.preserveFoldInteraction(c)
	a.foldsPreparedForView = true
}

func (a *desktop) syncPanelState(c *ui.Context) {
	if a.profileWasOpen && !a.profileOpen {
		a.profileRestore = true
	}
	a.profileWasOpen = a.profileOpen
	if a.voiceWasOpen && !a.voiceOpen {
		a.voiceScreen, a.voiceMember, a.voiceMemberFocus = "", "", ""
		a.voiceRestore = true
		a.voiceDevices.pending = nil
		a.voiceDevices.focus = false
		a.voiceDevices.open = false
	}
	a.voiceWasOpen = a.voiceOpen
	c.After(nextRoomDay(c.Now()))
	if a.navigationMounted && a.mobile != a.navigationWasMobile {
		a.drawerOpen = false
	}
	a.navigationWasMobile, a.navigationMounted = a.mobile, true
	c.SetTheme(a.theme)
	if a.panel != "dm" {
		a.dm.selectedMessage = 0
	}
}

func (a *desktop) panelHandlesEscape() bool {
	if a.profileCard.open || a.settingsOpen || a.profileOpen || a.voiceOpen || a.loginOpen || a.drawerOpen || a.imageOpen || a.privatePicker.open {
		return false
	}
	if a.panel != "chat" {
		return true
	}
	return a.completion.kind == "" && (a.dm.toast != nil || a.devFeatures && a.alerts.notice != nil)
}

func (a *desktop) handlePanelEscape(c *ui.Context) {
	if a.dismissPrivateCompletion() {
		return
	} else if a.dm.toast != nil {
		a.dismissDMToast(c, true)
	} else if a.devFeatures && a.alerts.notice != nil {
		a.dismissMainNotice(c, a.alerts.notice, false)
	} else if a.panel == "dm" && !a.devFeatures && a.dmCompact(c) && a.dm.selected != "" && !a.dm.listOnly {
		a.showDMList(a.dm.filter)
	} else if a.panel == "dm" && !a.devFeatures && a.dm.filter != "" && a.dm.filter != "all" {
		a.showDMList("all")
	} else if a.panel == "friends" {
		a.closeFriendsPanel()
		a.friends.nav.Focus(c)
	} else if a.panel == "rooms" && !a.devFeatures && a.rooms.screen != "list" && a.rooms.screen != "" {
		a.roomAdminBack()
	} else if a.panel == "search" && a.searchCalendar != "" {
		a.searchCalendar = ""
		a.searchInput.Focus(c)
	} else if a.panel == "tasks" && a.taskEditorOpen {
		a.cancelTaskEdit()
		a.taskOpenHandle.Focus(c)
	} else {
		a.goCurrentChat(false)
		a.composer.Focus(c)
	}
}

func (a *desktop) bindShortcuts(c *ui.Context) {
	if a.panelHandlesEscape() {
		c.OnShortcut(0, ui.KeyEscape, func() { a.handlePanelEscape(c) })
	}
	c.OnShortcut(ui.Cmd, ui.KeyK, func() {
		// Deferred navigation must not retain a context from an older frame.
		// Search's mounted input applies AutoFocus after discard is confirmed.
		action := func() { a.panel = "search"; a.mentionPicker = false }
		if !a.guardRoomNavigation(action) {
			action()
			a.searchInput.Focus(c)
		}
	})
}

func (a *desktop) mainSurface(c *ui.Context) ui.Element {
	return ui.Row(c).Fill().Background(a.colors.canvas).Children(func() {
		if !a.mobile {
			a.navigation(c)
		}
		if a.showMembers && !a.mobile && a.panel != "dm" && a.panel != "rooms" && a.panel != "friends" && (a.panel != "room-chat" || !a.devFeatures) {
			a.memberPanel(c)
		}
		a.chat(c)
		switch a.panel {
		case "friends":
			a.friendsPanel(c)
		case "dm":
			a.dmPanel(c)
		case "rooms":
			a.roomsPanel(c)
		case "room-chat":
			a.managedChatPanel(c)
		case "search":
			a.searchPanel(c)
		case "inbox":
			a.inboxPanel(c)
		case "tasks":
			a.tasksPanel(c)
		case "activity":
			a.activityPanel(c)
		case "help":
			a.helpPanel(c)
		}
	})
}

func (a *desktop) overlays(c *ui.Context) {
	if a.mobile || a.drawerOpen {
		width, _ := c.Size()
		a.dialog(c, "navigation-drawer", &a.drawerOpen, func(backdrop, panel ui.Element) {
			backdrop.Background(ui.RGBA(15, 12, 23, .55))
			panel.OnShortcut(0, ui.KeyEscape, func() { a.drawerOpen = false; a.drawerToggle.Focus(c) })
			panel.Absolute().Left(0).Top(0).Bottom(0).Width(min(float32(336), width-24)).Transition(ui.ElementTransition{Duration: 220 * time.Millisecond, ExitDuration: 220 * time.Millisecond, Enter: &ui.Motion{X: -336, Opacity: 1}, Exit: &ui.Motion{X: -336, Opacity: 1}}).Children(func() { ui.Row(c).Fill().Children(func() { a.navigation(c); a.memberPanel(c) }) })
		})
	}
	a.notificationOverlay(c)
	a.dmNotification(c)
	a.settingsPanel(c)
	a.profileDialog(c)
	a.profileCardDialog(c)
	a.voiceDialog(c)
	a.loginDialog(c)
	a.imageDialog(c)
	a.privateMediaDialog(c)
	a.roomConfirmDialog(c)
	a.roomDiscardDialog(c)
}

func (a *desktop) finishFrame() {
	// A removed/hidden opener must not steal focus on a later visit.
	if a.profileRestore {
		a.profileReturn, a.profileRestore = "", false
	}
	if a.voiceRestore {
		a.voiceReturn, a.voiceRestore = "", false
	}
	if a.draft != a.persistedDraft {
		a.persist()
	}
}

func (a *desktop) mobileSize(wide, narrow float32) float32 {
	if a.mobile {
		return narrow
	}
	return wide
}

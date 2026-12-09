package desktop

import (
	"fmt"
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
	a.servicesMu.Lock()
	a.services = c.Services()
	a.servicesMu.Unlock()
	for {
		select {
		case update := <-a.updates:
			update()
		default:
			goto drained
		}
	}
drained:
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
	a.messageFrame = &messageFrame{}
	defer func() { a.messageFrame = nil }()
	if !a.devFeatures {
		scope := "public:" + a.activeScope
		if a.managedChat.auth != nil {
			scope = "managed:" + a.managedChat.room.ID
		}
		a.prepareFolds(scope, a.toolMessages())
		a.preserveFoldInteraction(c)
		a.foldsPreparedForView = true
		defer func() { a.foldsPreparedForView = false }()
	}
	a.syncToolResults()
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
	if (a.panel != "chat" || a.dm.toast != nil || a.devFeatures && a.alerts.notice != nil) && !(a.panel == "chat" && a.completion.kind != "") && !a.profileCard.open && !a.settingsOpen && !a.profileOpen && !a.voiceOpen && !a.loginOpen && !a.drawerOpen && !a.imageOpen && !a.privatePicker.open {
		c.OnShortcut(0, ui.KeyEscape, func() {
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
		})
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
	surface := ui.Row(c).Fill().Background(a.colors.canvas).Children(func() {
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
	if a.mobile || a.drawerOpen {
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
	a.attachmentDropTarget(c, surface)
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

func (a *desktop) navigation(c *ui.Context) {
	ui.Column(c.Key("navigation")).Label("主导航").Width(navigationWidth).FillHeight().Shrink(0).
		Background(a.colors.navigation).Children(func() {
		_, height := c.Size()
		gap := float32(6)
		if height <= 600 {
			gap = 2
		}
		ui.Scroll(c.Key("navigation-scroll")).Fill().Padding(2, 6, 8, 6).Children(func() {
			ui.Column(c).Gap(gap).Children(func() {
				for _, item := range []struct{ icon, label, panel string }{
					{"house", "聊天", "chat"}, {"rooms", "房间大厅", "rooms"}, {"search", "搜索", "search"}, {"friends", "好友", "friends"}, {"plane", "私信", "dm"},
					{"at", "提及成员", "mentions"}, {"envelope", "收件箱", "inbox"},
					{"chevrons", "收起成员列表", "members"}, {"check", "任务", "tasks"}, {"help", "帮助", "help"}, {"gear", "设置", "settings"},
				} {
					if a.devFeatures && item.panel == "rooms" && (a.mobile || a.showMembers && a.panel != "dm" && a.panel != "rooms" && a.panel != "room-chat") {
						continue
					}
					label := item.label
					if a.devFeatures && item.panel == "rooms" {
						label = "用户房"
					}
					if item.panel == "members" && !a.showMembers {
						label = "展开成员列表"
					}
					disabled := item.panel == "dm" && !a.dmAvailable()
					if disabled {
						label = "私信（暂未开放）"
					}
					b := a.navigationButton(c, item.icon, label, disabled)
					if item.panel == "friends" {
						handle := ui.Local(b, "friends-navigation-focus", func() ui.Handle { return ui.Handle{} })
						b.Bind(handle)
						a.friends.nav = *handle
					}
					if item.panel == "dm" {
						handle := ui.Local(b, "dm-navigation-focus", func() ui.Handle { return ui.Handle{} })
						b.Bind(handle)
						a.dm.nav = *handle
					}
					if item.panel == "dm" && a.dmUnread() > 0 {
						b.Tooltip(fmt.Sprintf("私信 · %d 条未读", a.dmUnread()))
					}
					b.OnClick(func() {
						if disabled {
							return
						}
						if a.mobile && item.panel != "mentions" && item.panel != "members" {
							a.drawerOpen = false
						}
						switch item.panel {
						case "chat":
							a.goCurrentChat(true)
							a.composer.Focus(c)
						case "friends":
							a.openFriends()
						case "dm":
							a.openDM()
						case "rooms":
							a.openRoomLobby()
						case "members":
							if a.panel == "dm" {
								a.goCurrentChat(false)
							}
							a.mentionPicker = false
							if a.mobile {
								a.drawerOpen = false
							} else {
								a.showMembers = !a.showMembers
							}
						case "mentions":
							if !a.devFeatures && a.managedChat.auth != nil {
								action := func() { a.panel = "room-chat"; a.drawerOpen = false; a.insertManagedMention() }
								if !a.guardRoomNavigation(action) {
									action()
								}
								break
							}
							if a.panel == "dm" {
								a.goChat(false)
							}
							a.mentionPicker = !a.mentionPicker
							a.showMembers = true
							if a.mentionPicker {
								a.mentionQuery = ""
								a.completion = completionState{}
								a.mentionInput.Focus(c)
							}
						case "settings":
							a.openSettings()
						default:
							action := func() { a.panel = item.panel; a.mentionPicker = false }
							if !a.guardRoomNavigation(action) {
								action()
							}
						}
					})
				}
			})
		})
	})
}

func (a *desktop) navigationButton(c *ui.Context, icon, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c.Key(icon)).Label(label).Tooltip(label).Disabled(disabled).
		Size(44, 44).Shrink(0).Center().Radius(a.radius(2)).TextColor(a.colors.icon)
	active := map[string]string{"friends": "friends", "house": "chat", "plane": "dm", "rooms": "rooms", "search": "search", "envelope": "inbox", "check": "tasks", "help": "help"}[icon] == a.panel && !a.mentionPicker
	active = active || !a.devFeatures && icon == "house" && a.panel == "room-chat"
	active = active || icon == "at" && a.mentionPicker
	if a.settingsOpen {
		active = icon == "gear"
	}
	if active {
		b.Background(ui.RGBA(255, 255, 255, .07)).TextColor(a.theme.Text)
	}
	if b.Hovered() && !disabled {
		b.Background(ui.RGBA(255, 255, 255, .08)).TextColor(a.theme.Text)
	}
	b.Transition(hoverMotion(150))
	return b.Children(func() {
		if active {
			ui.Box(c.Key("marker")).Absolute().Left(-6).Top(12).Size(3, 20).Radius(a.radius(2)).Background(a.theme.Accent)
		}
		ui.Icon(c, icons[icon]).Size(28, 28)
		count, badge := a.unreadCount(), "未读角标"
		if icon == "plane" {
			count, badge = 0, "私信未读角标"
			if a.dmAvailable() {
				count = a.dmUnread()
			}
		}
		if (icon == "envelope" || icon == "plane") && count > 0 {
			b.Tooltip(fmt.Sprintf("%s · %d 条未读", label, count))
			ui.Box(c).Absolute().Top(0).Right(-2).MinWidth(22).Height(16).Padding(0, 3).Radius(a.radius(8)).Background(a.theme.Accent).Center().Label(badge).Children(func() {
				ui.Text(c, navigationUnreadLabel(count)).FontSize(11).FontWeight(600).TextColor(a.theme.AccentText)
			})
		}
	})
}

func (a *desktop) chat(c *ui.Context) {
	if !a.devFeatures && a.managedChat.auth != nil {
		return
	}
	titleHeight := chatHeaderHeight(c)
	ui.Column(c.Key("chat")).Label("聊天主区").Hidden(a.panel != "chat").Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c).Label("聊天标题栏").DragWindow().Height(titleHeight).Shrink(0).Padding(0, 16, 0, a.mobileSize(16, 8)).Gap(0).AlignItems(ui.Center).
			Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(a.colors.navigation).Children(func() {
			if a.mobile {
				toggle := a.iconButton(c, "drawer-toggle", "menu", "切换成员列表", 44, 24).Margin(0, 4, 0, 0).OnClick(func() { a.drawerOpen = true })
				if a.panel == "chat" {
					toggle.Bind(&a.drawerToggle)
				}
			}
			ui.Icon(c, icons["channel"]).Size(24, 24).Margin(0, 10)
			ui.Text(c, a.publicRoomName()).Label("当前房间名称").FontWeight(600).FontSize(16).SingleLine().MinWidth(0)
			ui.Spacer(c)
			if status := a.connectionLabel(); status != "" {
				ui.Text(c, status).FontSize(12).TextColor(a.theme.TextMuted).SingleLine().MinWidth(0)
			}
			ui.Row(c).Shrink(0).Gap(a.mobileSize(16, 8)).Margin(0, 0, 0, a.mobileSize(12, 4)).AlignItems(ui.Center).Children(func() {
				if a.panel == "chat" {
					a.voiceToolbar(c)
				}
				if !a.mobile || a.window != nil {
					a.windowButtons(c)
				}
			})
		})
		a.prepareFolds("public:"+a.activeScope, a.messages)
		a.observeReading(c)
		a.reading.rows = map[int]ui.Rect{}
		ui.Column(c.Key("chat-log-area")).Grow(1).MinHeight(0).FillWidth().Children(func() {
			list := ui.List(c.Key("messages"), &a.list, len(a.messages), func(i int) {
				ui.Column(c.Key(a.messages[i].id)).FillWidth().Children(func() {
					if i == 0 {
						a.publicHistoryControls(c)
					}
					a.foldRow(c, a.messages[i].id, func() { a.messageRow(c, a.messages[i]) })
				})
			}).Label("消息列表").TrackScroll(&a.reading.scroll).Fill().Padding(a.mobileSize(16, 12), 0).Gap(2)
			a.reading.bounds = list.Bounds()
			a.readingTop(c)
		})
		ui.Box(c.Key("reading-anchor")).Height(0).FillWidth().Children(func() { a.readingBottom(c) })
		a.messageComposer(c)
	})
}

func (a *desktop) messageComposer(c *ui.Context) {
	width, height := c.Size()
	outerY, outerX, innerY, innerX, gap, minHeight, font := float32(16), float32(16), float32(12), float32(16), float32(12), float32(61), float32(15)
	if width <= 768 {
		outerY, outerX, innerY, innerX, minHeight, font = 12, 12, 10, 12, 60, 16
	}
	if width <= 480 {
		outerY, outerX, innerY, innerX, gap, minHeight = 8, 8, 6, 10, 8, 56
	}
	if width <= 768 && width > height {
		outerY, outerX, innerY, innerX = 8, 12, 8, 12
	}
	buttonSize, buttonGap, buttonTop := float32(32), float32(8), float32(5)
	if width <= 768 || c.Preferences().Pointer == ui.PointerCoarse {
		font, buttonSize, buttonGap, buttonTop = 16, 44, 0, 0
	}
	areaGap := float32(6)
	if a.roleplayVisible() {
		areaGap = 0 // The identity bar includes the web's composer spacing.
	}
	ui.Column(c.Key("composer-area")).Bind(&a.alerts.composer).Label("输入栏").Shrink(0).Padding(outerY, outerX).Gap(areaGap).Children(func() {
		if a.connectionError != "" {
			ui.Text(c, a.connectionError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
		}
		a.composerTools(c)
		if a.panel == "chat" && a.completion.kind != "" {
			a.completionPanel(c)
		}
		a.roleplayBar(c)
		var formatTrigger ui.Element
		composerFocused := false
		composerRow := ui.Row(c.Key("composer-row")).Label("输入框容器").MinHeight(minHeight).Padding(innerY, innerX).Gap(gap).AlignItems(ui.Center).Radius(a.radius(12)).Background(a.colors.composer).Children(func() {
			input := ui.TextArea(c.Key("draft"), &a.draft).Bind(&a.composer).Label("消息输入框").
				Placeholder(a.roleplayPlaceholder()).Grow(1).MinWidth(0).MinHeight(font*1.5).MaxHeight(140).Lines(1, 7).FontSize(font).LineHeight(1.5).FocusRing(false).
				Background(ui.Transparent).Border(0, ui.Transparent).Padding(0).OnClick(func() { a.formatOpen = false }).OnTextKey(func(k ui.TextKey) bool {
				if a.completion.kind != "" && k.Mods == 0 {
					switch k.Key {
					case ui.KeyEscape:
						a.completion = completionState{}
						return true
					case ui.KeyDown, ui.KeyUp:
						n := len(a.completionOptions())
						if n > 0 {
							delta := 1
							if k.Key == ui.KeyUp {
								delta = -1
							}
							a.completion.selected = (a.completion.selected + delta + n) % n
							a.completionReveal = true
						}
						return true
					case ui.KeyEnter, ui.KeyTab:
						options := a.completionOptions()
						if len(options) > 0 {
							a.chooseCompletion(options[a.completion.selected%len(options)], c)
							k.SetText(a.draft)
							return true
						}
						// With no candidate, Enter sends the literal draft and
						// Tab keeps its normal focus-navigation behavior.
						a.completion = completionState{}
					}
				}
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				if a.send(k.Text()) {
					k.SetText("")
				}
				return true
			})
			svc := c.Services()
			input.OnPaste(func(string) bool { return a.pasteAttachment(svc) })
			if a.pendingCaret != nil {
				input.SetTextSelection(*a.pendingCaret, *a.pendingCaret)
				a.pendingCaret = nil
				a.pendingSelection = nil
			} else if a.pendingSelection != nil {
				input.SetTextSelection(a.pendingSelection[0], a.pendingSelection[1])
				a.pendingSelection = nil
			}
			if a.composer.Focused(c) && a.panel == "chat" {
				composerFocused = true
				start, end := input.TextSelection()
				if a.syncCompletion(start, end) {
					c.Invalidate()
				}
			}
			ui.Row(c).Gap(buttonGap).Margin(buttonTop, 0, 0, 0).Children(func() {
				a.composerButton(c, "composer-mention", "composer-at", "插入提及", buttonSize).OnClick(func() { a.openCompletion("mention", c) })
				formatTrigger = a.composerButton(c, "composer-format", "format", "文本格式", buttonSize).OnClick(a.toggleFormat)
				if a.formatOpen {
					formatTrigger.Background(a.theme.SurfaceHover).TextColor(a.theme.Text)
				}
				a.composerButton(c, "emoji-button", "emoji", "选择表情", buttonSize).Tooltip("选择贴纸；输入 :: 选择表情").OnClick(func() { a.openCompletion("sticker", c) })
				a.composerButton(c, "composer-attachment", "attachment", "附件", buttonSize).OnClick(func() { a.attachmentOpen = !a.attachmentOpen })
			})
		})
		if composerFocused {
			// :has(.input:focus-visible) outlines the entire composer, without
			// changing its padding or the text editor's selection/IME geometry.
			composerRow.DrawOver(func(p *ui.Painter, r ui.Rect) {
				p.Stroke(ui.Rect{X: r.X - 4, Y: r.Y - 4, W: r.W + 8, H: r.H + 8}, a.theme.Accent, a.radius(16), 2)
			})
		}
		a.formatPanel(c, formatTrigger, composerRow)
	})
}

func (a *desktop) composerButton(c *ui.Context, key, icon, label string, size float32) ui.Element {
	b := a.iconButton(c, key, icon, label, size, 20).FocusRingColor(a.theme.Accent).FocusRingOffset(2).Transition(hoverMotion(150))
	opacity := float32(1)
	if b.Pressed() {
		opacity = .65
	}
	b.Opacity(b.AnimateWith("pressed-opacity", opacity, 150*time.Millisecond, ui.CubicBezier(.25, .1, .25, 1)))
	return b
}

func (a *desktop) mobileSize(wide, narrow float32) float32 {
	if a.mobile {
		return narrow
	}
	return wide
}

func (a *desktop) avatar(c *ui.Context, m member, size float32) {
	fontSize := size * .45
	if size <= 36 {
		fontSize = 14
	}
	if a.mobile && size == 28 {
		fontSize = 12
	}
	a.avatarText(c, m, size, fontSize)
}

func (a *desktop) avatarText(c *ui.Context, m member, size, fontSize float32) {
	if source := safeAvatarURL(m.profile.AvatarURL); source != "" {
		src, err := a.localOrNetworkImage(c, source, 256)
		if src != nil {
			ui.Image(c, src).Label("图片头像 "+m.name).Role(ui.RoleImage).Fit(ui.Cover).Size(size, size).Shrink(0).Radius(a.radius(size / 2))
			return
		}
		if err == nil {
			ui.Box(c).Label("加载头像 "+m.name).Role(ui.RoleImage).Size(size, size).Shrink(0).Radius(a.radius(size / 2)).Background(m.color)
			return
		}
		// Main restores the text avatar on failure. Loading a new URL cannot
		// apply an earlier URL's failure to that new profile.
	}
	ui.Box(c).Label("文字头像 "+m.name).Role(ui.RoleImage).Size(size, size).Shrink(0).Radius(a.radius(size / 2)).Background(m.color).Center().Children(func() {
		ui.Text(c, m.initial).FontSize(fontSize).FontWeight(600).TextColor(ui.Hex("#FFFFFF"))
	})
}

func navigationUnreadLabel(count int) string {
	if count > 99 {
		return "99+"
	}
	return fmt.Sprint(count)
}

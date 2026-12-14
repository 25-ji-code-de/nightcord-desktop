package desktop

import (
	"github.com/egoist/mygo/ui"
)

// The main@336554a directory is public. Authentication is needed only for
// personal rooms, creation and entering a community room.
func (a *desktop) roomDirectory(c *ui.Context) {
	r := &a.rooms
	width, _ := c.Size()
	available := width
	if !a.mobile {
		available -= navigationWidth
	}
	padding := a.mobileSize(32, 20)
	contentWidth := min(float32(1104), available) - 2*padding
	columns := max(1, int((contentWidth+16)/280))
	busy := r.job != nil
	ui.Column(c.Key("room-directory")).Label("房间目录").Grow(1).MinWidth(0).FillHeight().Children(func() {
		ui.Row(c).Height(chatHeaderHeight(c)).Shrink(0).DragWindow().Padding(0, a.mobileSize(24, 12)).Gap(a.mobileSize(12, 8)).AlignItems(ui.Center).Background(a.colors.header).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .1)).Children(func() {
			if a.mobile {
				a.iconButton(c, "room-menu", "menu", "切换成员列表", 44, 22).Bind(&a.drawerToggle).OnClick(func() { a.drawerOpen = true })
			}
			if !a.mobile {
				a.iconButton(c, "room-desktop-menu", "menu", "切换成员列表", 36, 20).OnClick(func() { a.drawerOpen = true })
				ui.Icon(c, icons["rooms"]).Size(20, 20).TextColor(a.colors.icon)
			}
			title := ui.Text(c, "房间大厅").TabStop(false).FontSize(a.mobileSize(16, 15)).FontWeight(600).Grow(1).MinWidth(0).SingleLine()
			if r.directory.focusTitle {
				title.Focus(ui.FocusOptions{PreventScroll: true})
				r.directory.focusTitle = false
			}
			a.roomButton(c, "返回官方频道", false).Background(ui.Transparent).TextColor(a.theme.TextMuted).OnClick(func() { a.goChat(false); a.composer.Focus(c) })
			a.windowButtons(c)
		})
		ui.Scroll(c).TrackScroll(&r.scroll).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1104).AlignSelf(ui.Center).Padding(a.mobileSize(32, 24), padding, a.mobileSize(40, 28), padding).Children(func() {
				a.roomDirectoryIntro(c)
				a.roomDirectoryTabs(c, busy)
				rooms := append([]managedRoom(nil), r.public...)
				officialCount := len(r.config.Official)
				if !r.directoryMine {
					rooms = append(append([]managedRoom(nil), r.config.Official...), rooms...)
				} else {
					rooms = r.mine
					officialCount = 0
				}
				a.roomGrid(c, rooms, columns, officialCount)
				a.roomDirectoryStatus(c, rooms, busy)
				a.roomDirectoryFooter(c, busy)
			})
		})
	})
}

func (a *desktop) roomButton(c *ui.Context, label string, primary bool) ui.Element {
	b := ui.ButtonBase(c.Key(label)).Label(label).MinHeight(a.mobileSize(36, 44)).Padding(8, 12).Radius(a.radius(6)).TextColor(a.theme.Text).Background(alpha(a.theme.Text, .055)).Border(1, ui.RGBA(0, 0, 0, 0)).Transition(hoverMotion(150))
	if primary {
		b.Background(a.theme.AccentPressed).BorderColor(alpha(a.theme.Accent, .25)).FontWeight(600)
	}
	if b.Hovered() {
		b.Background(alpha(a.theme.Text, .1))
		if primary {
			b.Background(alpha(a.theme.AccentPressed, .8)).BorderColor(alpha(a.theme.Accent, .55))
		}
	}
	if b.Pressed() {
		b.Background(alpha(a.theme.Text, .16))
	}
	return b.Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if label == "创建房间" {
				ui.Icon(c, icons["room-plus"]).Size(20, 20)
			}
			ui.Text(c, label).FontSize(13).LineHeight(1.4)
		})
	})
}
func (a *desktop) roomCard(c *ui.Context, room managedRoom, official, mine bool) {
	b := ui.ButtonBase(c.Key(room.ID)).Label("房间 "+room.Name).Grow(1).MinWidth(0).Column().AlignItems(ui.Stretch).TextAlign(ui.Start).Padding(a.mobileSize(20, 18)).Gap(12).Radius(a.radius(8)).Border(1, alpha(a.theme.Text, .1)).Background(alpha(a.colors.sidebar, .45)).Transition(hoverMotion(150)).OnClick(func() {
		if official {
			if a.roomName != room.ID {
				a.captureReading()
				a.persist()
				a.roomName = room.ID
				if len(a.members) > 0 {
					a.activateIdentity(a.members[0].id)
				}
				if a.live {
					a.connect()
				}
			}
			a.goChat(false)
			a.composer.Focus(c)
			return
		}
		a.enterRoomDestination(room.ID, "")
	})
	if b.Hovered() {
		b.Background(alpha(a.colors.sidebar, .8)).BorderColor(alpha(a.theme.Accent, .45))
	}
	if b.Pressed() {
		b.Background(a.colors.sidebar)
	}
	b.Children(func() {
		badge, icon := "公开房间", "room-chat"
		if official {
			badge, icon = "官方", "channel"
		} else if room.Status == "archived" {
			badge = "已归档"
		} else if mine {
			badge = "已加入"
		}
		if icons[icon] == nil {
			icon = "rooms"
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(12).Margin(0, 0, 4, 0).Children(func() {
			ui.Icon(c, icons[icon]).Size(24, 24).TextColor(a.colors.icon)
			ui.Box(c).Grow(1)
			color := a.theme.TextMuted
			if official {
				color = a.theme.Accent
			}
			ui.Text(c, badge).Padding(2, 6).FontSize(12).LineHeight(1.5).TextColor(color).Border(1, alpha(color, .3)).Radius(a.radius(2))
		})
		ui.Text(c, room.Name).FontSize(16).FontWeight(600).LineHeight(1.5).Wrap()
		description := room.Description
		if description == "" {
			description = "暂无简介"
			if official {
				description = "Nightcord 官方公共聊天室。"
			} else if mine {
				description = "已加入的用户房间"
			}
		}
		ui.Text(c, description).FontSize(13).LineHeight(1.7).Wrap().MaxLines(3).TextColor(a.theme.TextMuted)
		ui.Row(c).FillWidth().Padding(12, 0, 0, 0).AlignItems(ui.Center).Children(func() {
			label := "进入房间"
			if official {
				label = "进入频道"
			}
			ui.Text(c, label).FontSize(12).TextColor(a.theme.TextMuted).Grow(1)
			ui.Icon(c, icons["chevron-down"]).Size(20, 20).Rotate(-90)
		})
	})
}

func (a *desktop) roomDirectoryIntro(c *ui.Context) {
	r := &a.rooms
	intro := ui.Row(c).FillWidth().Gap(a.mobileSize(24, 16)).AlignItems(ui.Center).Margin(0, 0, a.mobileSize(28, 20), 0)
	if a.mobile {
		intro.Column().AlignItems(ui.Start)
	}
	intro.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			title, description := "浏览房间", "浏览公开房间，或访问您已加入的房间。"
			if r.directoryMine {
				title, description = "我的房间", "查看并进入您已加入的房间。"
			}
			ui.Text(c, title).FontSize(a.mobileSize(22, 20)).FontWeight(600).LineHeight(1.5)
			ui.Text(c, description).FontSize(a.mobileSize(14, 13)).LineHeight(1.7).TextColor(a.theme.TextMuted).Wrap()
		})
		if r.config.Mode == "on" && r.config.Create {
			a.roomButton(c, "创建房间", true).OnClick(func() {
				if r.job != nil && r.job.action == "directory" {
					r.job.cancel()
					r.job = nil
				}
				r.screen = "create"
				if r.creation == nil {
					r.form = roomSettings{Discoverability: "unlisted", JoinPolicy: "invite", VisibilityPolicy: "hidden"}
				} else {
					r.form = r.creation.roomSettings
				}
			})
		}
	})
}

func (a *desktop) roomDirectoryTabs(c *ui.Context, busy bool) {
	r := &a.rooms
	ui.Row(c).FillWidth().Gap(28).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(alpha(a.theme.Text, .12)).Margin(0, 0, 24, 0).Children(func() {
		for _, mine := range []bool{false, true} {
			label := "公开房间"
			if mine {
				label = "我的房间"
			}
			b := ui.ButtonBase(c.Key(label)).Label(label).Height(44).Padding(10, 0).AccessSelected(r.directoryMine == mine).TextColor(a.theme.TextMuted).Transition(hoverMotion(150)).OnClick(func() { a.loadRoomDirectory(mine, "", false) })
			if r.directoryMine == mine {
				b.TextColor(a.theme.Text).FontWeight(600).BorderWidth(0, 0, 2, 0).BorderColor(a.theme.Accent)
			} else if b.Hovered() {
				b.TextColor(a.theme.Text)
			}
			b.Children(func() { ui.Text(c, label).FontSize(13) })
		}
		ui.Box(c).Grow(1)
		a.iconButton(c, "refresh-directory", "room-refresh", "刷新列表", a.mobileSize(36, 44), 20).Disabled(busy).OnClick(func() { a.loadRoomDirectory(r.directoryMine, "", true) })
	})
	heading := "全部公开房间"
	if r.directoryMine {
		heading = "已加入的房间"
	}
	ui.Text(c, heading).FontSize(13).FontWeight(500).TextColor(a.theme.TextMuted).Margin(0, 0, 14, 0)
}

func (a *desktop) roomGrid(c *ui.Context, rooms []managedRoom, columns, officialCount int) {
	r := &a.rooms
	for start := 0; start < len(rooms); start += columns {
		bottom := float32(0)
		if start+columns < len(rooms) {
			bottom = 16
		}
		ui.Row(c.Key(start)).FillWidth().Gap(16).AlignItems(ui.Stretch).Margin(0, 0, bottom, 0).Children(func() {
			for col := 0; col < columns; col++ {
				i := start + col
				if i >= len(rooms) {
					ui.Box(c).Grow(1).MinWidth(0)
					continue
				}
				a.roomCard(c, rooms[i], i < officialCount, r.directoryMine)
			}
		})
	}
}

func (a *desktop) roomDirectoryStatus(c *ui.Context, rooms []managedRoom, busy bool) {
	r := &a.rooms
	title, description := "", ""
	if busy {
		ui.Text(c, "正在加载房间列表…").FillWidth().Padding(48, 20).TextAlign(ui.Center).TextColor(a.theme.TextMuted)
	} else if r.directoryMine && a.pass == nil {
		title, description = "登录后查看已加入的房间", "请使用 SEKAI Pass 登录以查看房间列表。"
	} else if r.problem != "" {
		title, description = "用户房间列表加载失败", r.problem
		if r.directoryMine {
			title = "房间列表加载失败"
		}
	} else if r.config.Mode == "off" {
		title, description = "用户房间暂未开放", "当前可通过官方频道参与聊天。"
	} else if !r.directoryMine && r.config.Mode != "" && !r.config.Discovery {
		title, description = "用户房间公开展示暂未开放", "可通过邀请链接加入房间，或在「我的房间」中访问已加入的房间。"
	} else if len(rooms) == 0 {
		title, description = "暂无公开房间", "当前没有可展示的公开房间，请稍后重试。"
		if r.config.Mode == "on" && r.config.Create {
			description = "当前没有可展示的公开房间，可创建房间并邀请成员加入。"
		}
		if r.directoryMine {
			title, description = "尚未加入房间", "可浏览公开房间，或通过房间链接加入。"
		}
	}
	if title != "" {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Padding(a.mobileSize(52, 36), 20).Gap(12).Radius(a.radius(8)).Border(1, alpha(a.theme.Text, .16)).Children(func() {
			ui.Icon(c, icons["rooms"]).Size(32, 32).TextColor(a.colors.icon).Margin(0, 0, 4, 0)
			ui.Text(c, title).FontSize(16).FontWeight(500).Wrap().TextAlign(ui.Center)
			if description != "" {
				ui.Text(c, description).FontSize(13).LineHeight(1.7).Wrap().TextAlign(ui.Center).TextColor(a.theme.TextMuted)
			}
			if r.directoryMine && a.pass == nil {
				a.roomButton(c, "使用 SEKAI Pass 登录", true).OnClick(a.openConnection)
			} else if r.problem != "" {
				a.roomButton(c, "重试", false).Disabled(busy).OnClick(func() { a.loadRoomDirectory(r.directoryMine, r.directory.cursor, true) })
			} else if r.directoryMine && len(rooms) == 0 {
				a.roomButton(c, "浏览公开房间", false).OnClick(func() { a.loadRoomDirectory(false, "", false) })
			}
		})
	}
}

func (a *desktop) roomDirectoryFooter(c *ui.Context, busy bool) {
	r := &a.rooms
	if !busy && r.directory.loaded && r.problem == "" && (r.directory.cursor != "" || r.directory.next != "") {
		ui.Row(c).Label("房间分页").FillWidth().Justify(ui.End).Gap(12).Margin(20, 0, 0, 0).Children(func() {
			if r.directory.cursor != "" {
				a.roomButton(c, "返回首页", false).OnClick(func() { a.loadRoomDirectory(r.directoryMine, "", false) })
			}
			if r.directory.next != "" {
				a.roomButton(c, "下一页", false).OnClick(func() { a.loadRoomDirectory(r.directoryMine, r.directory.next, false) })
			}
		})
	}
	if r.notice != "" {
		ui.Text(c, r.notice).Wrap().FontSize(13).TextColor(a.theme.TextMuted).Margin(16, 0)
	}
	// Native URL entry preserves the original desktop invitation capability.
	{
		ui.Column(c).Margin(24, 0, 0, 0).Gap(8).Children(func() {
			ui.TextInput(c, &r.joinID).Label("用户房 ID 或邀请").Placeholder("房间 ID 或邀请链接").FillWidth().Disabled(busy)
			a.roomButton(c, "打开房间链接", false).Disabled(busy).OnClick(func() {
				id, secret, err := parseRoomInvite(r.joinID)
				if err != nil {
					r.problem = err.Error()
					return
				}
				a.enterRoomDestination(id, secret)
			})
		})
	}
}

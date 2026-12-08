package desktop

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/netimage"
	"strings"
	"time"
)

func (a *desktop) mainNotificationOverlay(c *ui.Context) {
	hidden := a.windowDialog() != "" || a.profileView.nameOpen || a.drawerOpen
	for _, n := range []*alertNotice{a.alerts.notice, a.alerts.reply} {
		if n == nil {
			continue
		}
		if n.Scope != a.currentAlertScope() {
			a.dismissMainNotice(c, n, false)
			continue
		}
		if hidden {
			a.noticeLifetime(c, n, ui.Element{}, true)
			continue
		}
		if n.Kind == "reply" {
			a.replyNoticeCard(c, n)
		} else {
			a.messageNoticeCard(c, n)
		}
	}
}
func (a *desktop) noticeAvatar(c *ui.Context, n *alertNotice, size, font float32, reply bool) {
	if reply {
		p := n.Profile
		if p.Name == "" {
			p.Name = n.Name
		}
		a.avatarText(c, memberFor(p), size, font)
		return
	}
	ui.Box(c).Label("提醒头像").Size(size, size).Shrink(0).Radius(a.radius(8)).Clip().Background(alpha(a.theme.Accent, .16)).Center().Children(func() {
		if source := safeAvatarURL(n.Profile.AvatarURL); source != "" {
			src, err := netimage.Load(c, source, netimage.Options{MaxSide: 256})
			if src != nil {
				ui.Image(c, src).Fill().Fit(ui.Cover)
				return
			}
			if err == nil {
				return
			}
		}
		name := n.Name
		if n.ID == 0 {
			name = "N"
		}
		if name == "" {
			name = "N"
		}
		ui.Text(c, string([]rune(name)[:1])).FontSize(font).LineHeight(0).FontWeight(600).TextColor(a.theme.Text)
	})
}
func (a *desktop) messageNoticeCard(c *ui.Context, n *alertNotice) {
	w, _ := c.Size()
	card := ui.Row(c.Key("main-alert-card")).Label("消息提醒卡片").Role(ui.RoleStatus).Absolute().Right(16).ZIndex(10).Width(min(float32(380), w-32)).Padding(4).AlignItems(ui.Start).Radius(a.radius(12)).Background(a.settingsPanelColor()).BorderWidth(2, 1, 1, 1).BorderColor(alpha(a.settingsLineColor(), .16)).Shadow(0, 8, 28, 0, ui.RGBA(0, 0, 0, .24))
	if a.panel == "search" || a.panel == "inbox" || a.panel == "tasks" || a.panel == "help" {
		card.Bottom(20)
	} else {
		card.Top(72)
	}
	noticeEntrance(c, card)
	a.noticeSwipe(c, card, n)
	background := a.settingsPanelColor()
	if card.Hovered() || card.FocusWithin() {
		background = mix(background, a.theme.Accent, .1)
	}
	card.OnShortcut(0, ui.KeyEscape, func() { a.dismissMainNotice(c, n, false) })
	card.Children(func() {
		ui.Box(c).Absolute().Top(-2).Bottom(-1).Left(-1).Right(-1).IgnoreInput(true).Radius(a.radius(12)).BorderWidth(2, 0, 0, 0).BorderColor(a.theme.Accent)
		open := ui.ButtonBase(c.Key("notice-open")).Label("查看消息").Grow(1).MinWidth(0).Padding(12, 4, 12, 12).Radius(a.radius(8)).FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).OnClick(func() { a.dismissMainNotice(c, n, n.ID > 0) })
		open.Children(func() {
			ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Start).Children(func() {
				a.noticeAvatar(c, n, 36, 15, false)
				ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, noticeKind(n.Kind)).FontSize(12).LineHeight(1.5).FontWeight(600).Shrink(0).TextColor(a.theme.AccentHover)
						ui.Text(c, "·").FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted)
						ui.Text(c, n.Context).FontSize(12).LineHeight(1.5).TextColor(a.theme.TextMuted).SingleLine().MinWidth(0).Grow(1)
					})
					if persistentNotice(n) {
						verb := "提到了你"
						if n.Kind == "everyone" {
							verb = "提及了所有人"
						}
						ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Baseline).Children(func() {
							ui.Text(c, n.Name).FontSize(15).LineHeight(1.5).FontWeight(600).SingleLine().MinWidth(0)
							ui.Text(c, verb).FontSize(15).LineHeight(1.5).Shrink(0)
						})
					} else {
						ui.Text(c, n.Title).FontSize(15).LineHeight(1.5).FontWeight(600).SingleLine().MinWidth(0).FillWidth()
					}
					ui.Text(c, n.Body).Label("提醒预览").FontSize(14).LineHeight(1.6).TextColor(a.theme.TextMuted).MaxLines(2).FillWidth().MinWidth(0)
					ui.Text(c, n.footer()).FontSize(12).LineHeight(1.5).Margin(4, 0, 0, 0).TextColor(a.theme.AccentHover).SingleLine().MinWidth(0).FillWidth()
				})
			})
		})
		close := ui.ButtonBase(c.Key("notice-close")).Label("关闭提醒").Size(44, 44).Shrink(0).Radius(a.radius(8)).FocusRingColor(a.theme.AccentHover).FocusRingOffset(-2).Center().OnClick(func() { a.dismissMainNotice(c, n, false) })
		ink := a.theme.TextMuted
		if close.Hovered() || close.FocusVisible() {
			ink = a.theme.Text
		}
		close.Children(func() { ui.Icon(c, icons["close"]).Size(18, 18).TextColor(noticeColor(c, close, "ink", ink)) })
		if open.Pressed() || close.Pressed() {
			background = mix(a.settingsPanelColor(), a.theme.Accent, .2)
		}
	})
	card.Background(noticeColor(c, card, "background", background))
	a.noticeLifetime(c, n, card, false)
}
func (a *desktop) replyNoticeCard(c *ui.Context, n *alertNotice) {
	w, h := c.Size()
	left := float32(0)
	if !a.mobile {
		left = navigationWidth
		if a.showMembers && a.panel != "dm" && a.panel != "rooms" {
			left += membersWidth
		}
	}
	available := w - left
	bottom := float32(88)
	if a.panel == "search" || a.panel == "inbox" || a.panel == "tasks" || a.panel == "help" {
		bottom = 20
	} else if r := a.alerts.composer.Bounds(c); r.H > 0 {
		bottom = max(float32(12), h-r.Y+12)
	}
	completionOpen := a.panel == "chat" && a.completion.kind != ""
	if d := a.activePrivateDraft(); d != nil && d.complete.state.kind != "" {
		completionOpen = true
	}
	if completionOpen {
		if r := a.alerts.completion.Bounds(c); r.H > 0 {
			bottom = max(bottom, h-r.Y+12)
		}
	}
	compact := w <= 480 || c.Preferences().Pointer == ui.PointerCoarse
	paddingY, paddingX, gap, radius := float32(8), float32(10), float32(12), float32(999)
	if compact {
		paddingY, paddingX, gap, radius = 6, 8, 8, 8
	}
	ui.Row(c.Key("reply-notice-position")).Absolute().Left(left).Width(available).Bottom(min(bottom, h-80)).ZIndex(10).Justify(ui.Center).Children(func() {
		card := ui.Row(c.Key("reply-notice")).Label("回复提醒胶囊").Role(ui.RoleStatus).MaxWidth(min(float32(640), available-24)).Padding(paddingY, paddingX).Gap(gap).AlignItems(ui.Center).Radius(a.radius(radius)).Background(a.settingsPanelColor()).Border(1, alpha(a.settingsLineColor(), .16)).Shadow(0, 8, 28, 0, ui.RGBA(0, 0, 0, .24))
		card.OnShortcut(0, ui.KeyEscape, func() { a.dismissMainNotice(c, n, false) })
		card.Children(func() {
			if !compact {
				a.noticeAvatar(c, n, 30, 13, true)
			}
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, n.Name).FontSize(13).LineHeight(1.5).FontWeight(600).SingleLine().MinWidth(0)
					ui.Text(c, "回复了你").FontSize(13).LineHeight(1.5).Shrink(0)
				})
				if strings.TrimSpace(n.Body) != "" {
					ui.Text(c, n.Body).Label("回复提醒预览").FontSize(12).LineHeight(1.6).TextColor(a.theme.TextMuted).SingleLine().MinWidth(0).FillWidth()
				}
			})
			minSize := float32(36)
			if compact {
				minSize = 44
			}
			open := ui.ButtonBase(c.Key("reply-open")).Label("查看回复消息").MinHeight(minSize).MinWidth(minSize).Padding(6, 14).Radius(a.radius(999)).Background(alpha(a.theme.Accent, .12)).FocusRingColor(a.theme.Accent).FocusRingOffset(2).OnClick(func() { a.dismissMainNotice(c, n, true) })
			openBackground := alpha(a.theme.Accent, .12)
			if open.Hovered() {
				openBackground = alpha(a.theme.Accent, .23)
			}
			open.Children(func() {
				ui.Text(c, "查看").FontSize(13).LineHeight(1.5).FontWeight(600).TextColor(a.theme.AccentHover)
			})
			close := ui.ButtonBase(c.Key("reply-close")).Label("关闭回复提醒").MinHeight(minSize).MinWidth(minSize).Padding(0).Radius(a.radius(6)).Center().FocusRingColor(a.theme.Accent).FocusRingOffset(2).OnClick(func() { a.dismissMainNotice(c, n, false) })
			closeBackground := ui.Transparent
			if close.Hovered() {
				closeBackground = alpha(a.settingsLineColor(), .1)
			}
			close.Children(func() { ui.Text(c, "×").FontSize(22).LineHeight(1).TextColor(a.theme.TextMuted) })
			if open.Pressed() {
				openBackground = alpha(a.theme.Accent, .3)
			}
			if close.Pressed() {
				closeBackground = alpha(a.theme.Accent, .3)
			}
			open.Background(noticeColor(c, open, "background", openBackground))
			close.Background(noticeColor(c, close, "background", closeBackground))
			fraction := max(float32(0), min(float32(1), float32(n.Remaining)/float32(8*time.Second)))
			if c.Preferences().ReduceMotion {
				fraction = 1
			}
			ui.Box(c).Label("回复提醒剩余时间").Absolute().Bottom(0).Left(24).Right(24).Height(2).Clip().Children(func() { ui.Box(c).WidthPercent(fraction * 100).Height(2).Background(alpha(a.theme.Accent, .5)) })
		})
		a.noticeLifetime(c, n, card, false)
	})
}

package desktop

import (
	"bytes"
	"fmt"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"sync"
	"time"
)

type trayBackend interface {
	SetIcon([]byte, bool) error
	SetToolTip(string)
	Destroy()
}
type backgroundState struct {
	closeToTray, hidden, quitting bool
	tray                          trayBackend
	signature, problem            string
	integration                   desktopIntegration
}

func schedulePoll(c *ui.Context, d time.Duration) {
	if c != nil {
		c.After(d)
	}
}
func (a *desktop) drainUpdates() {
	for i := 0; i < 512; i++ {
		select {
		case fn := <-a.updates:
			fn()
		default:
			return
		}
	}
}

// Called only on the native UI thread; never render a hidden window to receive events.
func (a *desktop) backgroundTick() {
	select {
	case <-a.stop:
		return
	default:
	}
	a.drainUpdates()
	if a.background.hidden || a.windowAway {
		a.pollDMConfig(nil)
		a.pollDM(nil)
		a.pollFriends(nil)
		a.pollRooms(nil)
		a.pollManagedChat(nil)
		a.pollSystemNoticesAt(time.Now())
		a.pollFileDownloads(nil)
	}
	a.updateTray()
}

// Visibility changes checkpoint the current reading session without opening
// the room anew. Preserve unread, pending anchors and bottom-follow state.
func (a *desktop) setWindowAway(away bool) {
	if away && !a.windowAway {
		if a.alerts.notice != nil {
			a.alerts.notice.swipeID = 0
		}
		a.clearInlineAnimation()
		a.captureReading()
		a.flushManagedReading()
		a.persist()
		a.flushDMReads()
	}
	if !away && a.windowAway && a.panel == "friends" && a.pass != nil && a.friends.tab != "search" && a.friends.job == nil {
		a.friendsDo("list", friendPerson{}, "")
	}
	a.windowAway = away
}

func (a *desktop) hideToBackground() bool {
	b := &a.background
	w, ok := a.window.(interface{ Hide() })
	if b.tray == nil || !ok || b.quitting || (b.integration.trayAvailable != nil && !b.integration.trayAvailable()) {
		return false
	}
	a.setWindowAway(true)
	b.hidden = true
	// Keep chat/DM/voice and transfers; stop visual media and animation decoders.
	a.clearImageAnimation()
	a.clearImageMedia()
	a.clearAttachmentAudio()
	w.Hide()
	a.updateTray()
	return true
}
func (a *desktop) interceptWindowClose() bool {
	return a.background.closeToTray && !a.background.quitting && a.hideToBackground()
}
func (a *desktop) trayToggle() {
	if a.background.hidden {
		a.focusWindow()
	} else {
		a.hideToBackground()
	}
}
func (a *desktop) trayUnread() int {
	return max(0, a.dmUnread()) + max(0, a.reading.unread) + max(0, a.managedChat.reading.unread)
}
func (a *desktop) trayStatus() string {
	if a.alertsFor(a.currentAlertScope()).PausedUntil > time.Now().UnixMilli() || a.systemNotices.preferences.PausedUntil > time.Now().UnixMilli() {
		return "免打扰"
	}
	if a.connected || a.managedChat.ready {
		return "在线"
	}
	return "离线"
}

// Share the immutable vector font, but give each render its own rasterizer.
var trayBadgeFont = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(gobold.TTF) })

func trayImage(count int, status string) []byte {
	src, err := png.Decode(bytes.NewReader(applicationIcon))
	if err != nil {
		return applicationIcon
	}
	// Supply enough source pixels for 200% panels. Resample the original
	// artwork instead of magnifying a 32px icon and bitmap badge.
	dst := image.NewRGBA(image.Rect(0, 0, 64, 64))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	state := color.RGBA{0, 180, 110, 255}
	if status == "离线" {
		state = color.RGBA{130, 130, 130, 255}
	}
	if status == "免打扰" {
		state = color.RGBA{220, 165, 20, 255}
	}
	draw.Draw(dst, image.Rect(0, 48, 16, 64), image.NewUniform(state), image.Point{}, draw.Src)
	if count > 0 {
		label := fmt.Sprint(count)
		if count > 99 {
			label = "99+"
		}
		parsed, err := trayBadgeFont()
		if err != nil {
			return applicationIcon
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 24, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			return applicationIcon
		}
		defer face.Close()
		x := 64 - font.MeasureString(face, label).Ceil() - 2
		badge := color.RGBA{205, 55, 75, 255}
		if status == "免打扰" {
			badge = color.RGBA{100, 100, 100, 255}
		}
		draw.Draw(dst, image.Rect(x-2, 0, 64, 28), image.NewUniform(badge), image.Point{}, draw.Src)
		d := font.Drawer{Dst: dst, Src: image.White, Face: face, Dot: fixed.P(x, 23)}
		d.DrawString(label)
	}
	var out bytes.Buffer
	_ = png.Encode(&out, dst)
	return out.Bytes()
}
func (a *desktop) updateTray() {
	b := &a.background
	if b.tray == nil {
		return
	}
	count, status := a.trayUnread(), a.trayStatus()
	sig := fmt.Sprintf("%s · %d 条未读", status, count)
	if sig == b.signature {
		return
	}
	if err := b.tray.SetIcon(trayImage(count, status), false); err != nil {
		b.problem = "托盘更新失败，关闭窗口将退出。"
		b.tray.Destroy()
		b.tray = nil
		a.focusWindow()
		return
	}
	b.signature = sig
	b.tray.SetToolTip("Nightcord · " + sig)
}
func (a *desktop) setupBackground(window *mygo.Window) {
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "nightcord-main", Icon: applicationIcon, ToolTip: "Nightcord"})
	if err != nil {
		a.background.problem = "系统托盘不可用，关闭窗口将退出。"
	} else {
		a.background.tray = tray
		tray.OnClick(a.trayToggle)
		// Linux exports this menu over D-Bus; PopUpMenu is a no-op there.
		// Keep it installed for panel-owned left/right click handling.
		tray.SetMenu(a.backgroundMenu())
	}
	window.OnClose(func(e *mygo.CloseEvent) {
		if a.interceptWindowClose() {
			e.PreventDefault()
		}
	})
	window.OnShow(func() { a.background.hidden = false; a.setWindowAway(false) })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { a.background.quitting = true })
	mygo.App.OnQuitCanceled(func() { a.background.quitting = false })
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-a.stop:
				return
			case <-ticker.C:
				mygo.RunOnMain(a.backgroundTick)
			}
		}
	}()
	a.updateTray()
}
func (a *desktop) backgroundMenu() *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "显示主窗口", Click: func(*mygo.MenuItem, *mygo.Window) { a.focusWindow() }},
		{Label: "暂停桌面通知一小时／恢复", Click: func(*mygo.MenuItem, *mygo.Window) { a.pauseSystemNotices(time.Now()); a.updateTray() }},
		{Label: "退出 Nightcord", Click: func(*mygo.MenuItem, *mygo.Window) { a.background.quitting = true; mygo.App.Quit() }},
	})
}

func (a *desktop) backgroundSettings(c *ui.Context) {
	a.desktopIntegrationSettings(c)
	value := "exit"
	if a.background.closeToTray {
		value = "background"
	}
	a.settingChoices(c, "desktop-close", "关闭主窗口时", &value, [][2]string{{"exit", "退出应用"}, {"background", "最小化到后台"}}, nil, func(next string) { a.background.closeToTray = next == "background"; a.persist() })
	ui.Text(c, "后台保留聊天、私信、用户房连接、身份续期、发送与下载任务、通知计时及已加入的语音；停止图片动画和附件音频。退出托盘菜单会关闭所有连接。未读数在免打扰或暂停通知时继续累计，以灰色角标显示。").Wrap().FontSize(13).LineHeight(1.6).Margin(12, 0).TextColor(a.theme.TextMuted)
	if a.background.problem != "" {
		ui.Text(c, a.background.problem).Wrap().FontSize(13)
	}
}

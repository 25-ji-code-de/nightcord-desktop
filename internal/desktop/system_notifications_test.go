package desktop

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakeSystemNotice struct {
	value   systemNotice
	clicked func()
}

func systemNoticeFixture(t *testing.T) (*desktop, chan fakeSystemNotice, *atomic.Int32) {
	t.Helper()
	a := privateFixture("dm")
	a.devFeatures = false
	a.panel = "chat"
	a.closeManagedChat()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	requests := make(chan fakeSystemNotice, 128)
	closed := &atomic.Int32{}
	a.systemNotices.backend = func(_ context.Context, n systemNotice, clicked func()) (func(), error) {
		requests <- fakeSystemNotice{n, clicked}
		return func() { closed.Add(1) }, nil
	}
	a.syncSystemNoticeOwner()
	t.Cleanup(a.closeAccountFeatures)
	return a, requests, closed
}
func enableSystemNoticesForTest(t *testing.T, a *desktop, requests <-chan fakeSystemNotice) {
	t.Helper()
	a.enableSystemNotices(systemNotificationPreferences{})
	select {
	case <-requests:
	case <-time.After(time.Second):
		t.Fatal("enable probe missing")
	}
	deadline := time.Now().Add(time.Second)
	for a.systemNotices.enabling != nil && time.Now().Before(deadline) {
		a.pollSystemNoticesAt(time.Now())
		time.Sleep(time.Millisecond)
	}
	if !a.systemNoticesEnabled(time.Now()) {
		t.Fatal("not enabled", a.systemNotices.status)
	}
	a.pollSystemNoticesAt(time.Now().Add(6 * time.Second))
}
func incomingSystemDM(a *desktop) dmConversation {
	cv := a.dm.conversations[0]
	cv.Incoming++
	cv.LastSeq++
	cv.Version++
	cv.Unread = int(cv.Incoming - cv.ReadIncoming)
	cv.Peer.DisplayName = "不应显示的姓名"
	return cv
}
func receiveSystemNotice(t *testing.T, requests <-chan fakeSystemNotice) fakeSystemNotice {
	t.Helper()
	select {
	case n := <-requests:
		return n
	case <-time.After(time.Second):
		t.Fatal("notification missing")
		return fakeSystemNotice{}
	}
}
func TestSystemNoticesOptInCoalesceReadAndPrivacy(t *testing.T) {
	a, requests, closed := systemNoticeFixture(t)
	cv := incomingSystemDM(a)
	a.dmChanged(cv, 1, false)
	if len(a.systemNotices.pending) != 0 {
		t.Fatal("default must be off")
	}
	enableSystemNoticesForTest(t, a, requests)
	for i := 0; i < 3; i++ {
		cv = incomingSystemDM(a)
		a.dmChanged(cv, int64(i+2), false)
	}
	if len(a.systemNotices.pending) != 1 {
		t.Fatal("burst not coalesced")
	}
	var due time.Time
	for _, p := range a.systemNotices.pending {
		due = p.due
	}
	a.pollSystemNoticesAt(due.Add(-time.Millisecond))
	select {
	case <-requests:
		t.Fatal("early delivery")
	default:
	}
	a.pollSystemNoticesAt(due)
	n := receiveSystemNotice(t, requests)
	if n.value.Title != "Nightcord" || n.value.Body != "您有新的私信，请打开 Nightcord 查看。" || strings.Contains(n.value.ID, cv.ID) || strings.Contains(n.value.ID, a.pass.profile.ID) {
		t.Fatal("notification disclosed private data", n.value)
	}
	// A duplicate account revision and the same incoming counter do not queue.
	a.dmChanged(cv, 4, false)
	if len(a.systemNotices.pending) != 0 {
		t.Fatal("duplicate event notified")
	}
	for i := range a.dm.conversations {
		a.dm.conversations[i].Unread = 0
		a.dm.conversations[i].ReadIncoming = a.dm.conversations[i].Incoming
	}
	a.pollSystemNoticesAt(due.Add(time.Second))
	deadline := time.Now().Add(time.Second)
	for closed.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if len(a.systemNotices.deliveries) != 0 || closed.Load() != 2 {
		t.Fatal("read did not dismiss", closed.Load())
	}
	data, err := os.ReadFile(a.storagePath)
	if err != nil || strings.Contains(string(data), cv.Peer.DisplayName) || strings.Contains(string(data), cv.ID) {
		t.Fatal("private notification data persisted", err)
	}
}
func TestSystemNoticePauseAndAccountBoundaries(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	enableSystemNoticesForTest(t, a, requests)
	now := time.Now()
	a.pauseSystemNotices(now)
	a.dmChanged(incomingSystemDM(a), 1, false)
	if len(a.systemNotices.pending) != 0 || a.systemNoticesEnabled(now) {
		t.Fatal("paused delivery")
	}
	if !a.systemNoticesEnabled(now.Add(time.Hour + time.Millisecond)) {
		t.Fatal("pause did not expire")
	}
	a.pauseSystemNotices(now)
	cv := incomingSystemDM(a)
	a.dmChanged(cv, 2, false)
	if len(a.systemNotices.pending) != 1 {
		t.Fatal("resume failed")
	}
	old := systemNoticeTarget{owner: a.systemNoticeOwner(), source: "dm", id: cv.ID}
	session := *a.pass
	session.profile.ID = "sekai:different"
	a.pass = &session
	a.pollSystemNoticesAt(now.Add(4 * time.Second))
	if a.systemNotices.preferences.Enabled || len(a.systemNotices.pending) != 0 {
		t.Fatal("account switch retained subscription")
	}
	a.panel = "tasks"
	a.openSystemNotice(old)
	if a.panel != "tasks" {
		t.Fatal("old account notification navigated")
	}
	select {
	case <-requests:
		t.Fatal("old account delivered")
	default:
	}
}
func TestSystemRoomNoticesKindsPauseAndThrottle(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	requests := make(chan fakeSystemNotice, 20)
	a.systemNotices.backend = func(_ context.Context, n systemNotice, clicked func()) (func(), error) {
		requests <- fakeSystemNotice{n, clicked}
		return func() {}, nil
	}
	a.syncSystemNoticeOwner()
	enableSystemNoticesForTest(t, a, requests)
	room := a.managedChat.room.ID
	a.systemNotices.preferences.Rooms = map[string]systemRoomNotices{room: {Mention: true}}
	a.panel = "tasks"
	a.queueRoomSystemNotice("room-chat", []string{"message"})
	if len(a.systemNotices.pending) != 0 {
		t.Fatal("disabled kind delivered")
	}
	a.queueRoomSystemNotice("room-chat", []string{"mention", "message"})
	var due time.Time
	for _, p := range a.systemNotices.pending {
		due = p.due
	}
	a.pollSystemNoticesAt(due)
	n := receiveSystemNotice(t, requests)
	if n.value.Body != "聊天室有新消息，请打开 Nightcord 查看。" {
		t.Fatal("room body", n.value.Body)
	}
	target := systemNoticeTarget{owner: a.systemNoticeOwner(), source: "room-chat", id: room, reason: "mention"}
	a.queueSystemNotice(target, due.Add(20*time.Second))
	if len(a.systemNotices.pending) != 1 || !a.systemNotices.pending[target.key()].due.Equal(due.Add(time.Minute)) {
		t.Fatal("room minute limit did not retain the merged next notification")
	}
	a.queueSystemNotice(target, due.Add(61*time.Second))
	if len(a.systemNotices.pending) != 1 {
		t.Fatal("room did not become eligible")
	}
	a.systemNotices.preferences.Rooms[room] = systemRoomNotices{}
	a.pollSystemNoticesAt(due.Add(64 * time.Second))
	if len(a.systemNotices.pending) != 0 || len(a.systemNotices.deliveries) != 0 {
		t.Fatal("disabled kind retained scheduled notification")
	}
	a.systemNotices.preferences.Rooms[room] = systemRoomNotices{Message: true}
	a.queueRoomSystemNotice("room-chat", []string{"mention", "message"})
	if len(a.systemNotices.pending) != 0 {
		t.Fatal("ordinary-message switch overrode disabled mention")
	}
	a.alertsFor(a.alertScopeFor("room-chat", room)).PausedUntil = time.Now().Add(time.Hour).UnixMilli()
	a.queueRoomSystemNotice("room-chat", []string{"message"})
	if len(a.systemNotices.pending) != 0 {
		t.Fatal("room pause ignored")
	}
}
func TestSystemNotificationLatePermissionAndSaveFailure(t *testing.T) {
	for _, state := range []string{"account", "disable", "denied", "save-failure"} {
		t.Run(state, func(t *testing.T) {
			a, _, closed := systemNoticeFixture(t)
			release := make(chan struct{})
			entered := make(chan struct{})
			a.systemNotices.backend = func(ctx context.Context, _ systemNotice, _ func()) (func(), error) {
				close(entered)
				<-release
				if state == "denied" {
					return nil, mygo.ErrNotificationsDenied
				}
				return func() { closed.Add(1) }, nil
			}
			if state == "save-failure" {
				if err := os.Mkdir(a.storagePath, 0700); err != nil {
					t.Fatal(err)
				}
			}
			a.enableSystemNotices(systemNotificationPreferences{})
			<-entered
			if state == "account" {
				a.closeAccountFeatures()
			} else if state == "disable" {
				a.disableSystemNotices()
			}
			close(release)
			deadline := time.Now().Add(time.Second)
			for time.Now().Before(deadline) {
				a.pollSystemNoticesAt(time.Now())
				if a.systemNotices.enabling == nil && (closed.Load() > 0 || state == "denied") {
					break
				}
				time.Sleep(time.Millisecond)
			}
			if a.systemNotices.preferences.Enabled {
				t.Fatal("late/failed enable succeeded")
			}
			if state == "denied" && !strings.Contains(a.systemNotices.status, "权限") {
				t.Fatal(a.systemNotices.status)
			}
			if state == "save-failure" && !strings.Contains(a.systemNotices.status, "无法保存") {
				t.Fatal(a.systemNotices.status)
			}
		})
	}
}
func TestSystemNotificationPersistenceAndLogout(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	enableSystemNoticesForTest(t, a, requests)
	a.systemNotices.preferences.Rooms = map[string]systemRoomNotices{"nightcord-default": {Reply: true}}
	a.persist()
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if !b.systemNotices.preferences.Enabled || !b.systemNotices.preferences.Rooms["nightcord-default"].Reply {
		t.Fatal("preferences did not persist")
	}
	a.systemNotices.closing = true
	a.closeAccountFeatures()
	b = newDesktop()
	if err := b.loadState(a.storagePath); err != nil || !b.systemNotices.preferences.Enabled {
		t.Fatal("shutdown lost preference", err)
	}
	a.systemNotices.closing = false
	a.pass = dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.closeAccountFeatures()
	b = newDesktop()
	if err := b.loadState(a.storagePath); err != nil || b.systemNotices.preferences.Enabled {
		t.Fatal("logout retained preference", err)
	}
}
func TestSystemNotificationSettingScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"guest", "enabled", "paused", "denied"} {
			t.Run(fmt.Sprintf("%s/%d", state, width), func(t *testing.T) {
				a, _, _ := systemNoticeFixture(t)
				a.systemNotices.preferences = systemNotificationPreferences{Owner: a.systemNoticeOwner(), Enabled: true}
				if state == "guest" {
					a.pass = nil
					a.closeDM()
					a.systemNotices.preferences = systemNotificationPreferences{}
				}
				if state == "paused" {
					a.systemNotices.preferences.PausedUntil = time.Now().Add(time.Hour).UnixMilli()
				}
				if state == "denied" {
					a.systemNotices.preferences = systemNotificationPreferences{}
					a.systemNotices.status = systemNoticeError(mygo.ErrNotificationsDenied)
				}
				a.settingsOpen = true
				a.settingsPage = "pwa"
				a.settingsMobilePage = true
				tt := ui.NewTesterWith(a.view, width, 780, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				capturePrivateRound(t, tt, fmt.Sprintf("system-notifications-%s-%d", state, width))
				if !tt.HasText("后台桌面通知") {
					t.Fatal("native notice page missing")
				}
			})
		}
	}
}
func TestSystemNotificationDriverError(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	enableSystemNoticesForTest(t, a, requests)
	a.systemNotices.backend = func(context.Context, systemNotice, func()) (func(), error) {
		return nil, errors.New("private backend failure")
	}
	a.dmChanged(incomingSystemDM(a), 1, false)
	a.pollSystemNoticesAt(time.Now().Add(3 * time.Second))
	deadline := time.Now().Add(time.Second)
	for len(a.systemNotices.deliveries) > 0 && time.Now().Before(deadline) {
		a.pollSystemNoticesAt(time.Now().Add(3 * time.Second))
		time.Sleep(time.Millisecond)
	}
	if len(a.systemNotices.deliveries) != 0 || strings.Contains(a.systemNotices.status, "private") || !strings.Contains(a.systemNotices.status, "系统通知设置") {
		t.Fatal("delivery error not surfaced safely", a.systemNotices.status)
	}
}

func TestSystemNotificationClickKeepsRoomAndDrafts(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	enableSystemNoticesForTest(t, a, requests)
	a.draft = "公共草稿必须保留"
	a.dmDraft().Text = "私信草稿必须保留"
	cv := incomingSystemDM(a)
	a.dmChanged(cv, 1, false)
	a.pollSystemNoticesAt(time.Now().Add(3 * time.Second))
	n := receiveSystemNotice(t, requests)
	// ShowContext has already completed; its cancellation must not invalidate
	// a later click on a notification that remains in the system UI.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		d := a.systemNotices.deliveries[systemNoticeTarget{owner: a.systemNoticeOwner(), source: "dm", id: cv.ID}.key()]
		d.mu.Lock()
		ready := d.closeFn != nil
		d.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(time.Millisecond)
	}
	n.clicked()
	select {
	case fn := <-a.updates:
		fn()
	case <-time.After(time.Second):
		t.Fatal("notification click was dropped")
	}
	if a.panel != "dm" || a.dm.selected != cv.ID || a.draft != "公共草稿必须保留" || a.dmDraft().Text != "私信草稿必须保留" {
		t.Fatal("notification navigation lost context")
	}
	a.closeDM()
	a.panel = "chat"
	n.clicked()
	select {
	case fn := <-a.updates:
		fn()
	default:
	}
	if a.panel != "chat" {
		t.Fatal("dismissed notification navigated again")
	}
}

func TestSystemNotificationRoomToggleAndKeyboard(t *testing.T) {
	a, requests, _ := systemNoticeFixture(t)
	a.settingsOpen = true
	a.settingsMobilePage = true
	a.settingsPage = "messages"
	tt := ui.NewTesterWith(a.view, 1200, 780, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "新消息：桌面通知")
	_ = receiveSystemNotice(t, requests)
	deadline := time.Now().Add(time.Second)
	for a.systemNotices.enabling != nil && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(time.Millisecond)
	}
	if !a.systemNotices.preferences.Enabled || !a.systemNotices.preferences.Rooms[a.roomName].Message {
		t.Fatal("room toggle did not enable requested preference")
	}
	click(t, tt, "新消息：桌面通知")
	if a.systemNotices.preferences.Rooms[a.roomName].Message || !a.systemNotices.preferences.Enabled {
		t.Fatal("room toggle disabled whole device")
	}
	click(t, tt, "设置分类 应用与推送通知")
	click(t, tt, "暂停一小时")
	if a.systemNotices.preferences.PausedUntil <= time.Now().UnixMilli() {
		t.Fatal("pause action")
	}
	focusToolWithTab(t, tt, "恢复桌面通知")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.systemNotices.preferences.PausedUntil != 0 {
		t.Fatal("keyboard resume")
	}
	click(t, tt, "禁用桌面通知")
	if a.systemNotices.preferences.Enabled {
		t.Fatal("disable action")
	}
}

package desktop

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

const noticeFixtureText = "一起完成今晚的作品。 ||还未公开的部分||"

func showNoticeFixture(a *desktop, state string) {
	now := time.UnixMilli(1795890600000)
	show := func(kind string) {
		a.showMainNotice(a.currentAlertScope(), "chat", 2, "雪", noticeFixtureText, kind, now)
	}
	switch state {
	case "both":
		show("mention")
		show("reply")
	case "presence":
		a.showMainNotice(a.currentAlertScope(), "chat", 0, "雪", "", "online", now)
	case "message":
		for i := 0; i < 3; i++ {
			show("message")
		}
	default:
		show(state)
	}
}
func TestMainNoticeLayoutCapture(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"mention", "everyone", "reply", "message", "presence", "both"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := navigationFixture()
				defer a.shutdown()
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				showNoticeFixture(a, state)
				tt.Frame()
				tt.Frame()
				tt.Move(float32(width-1), 0)
				for _, label := range []string{"消息提醒卡片", "回复提醒胶囊"} {
					r, ok := tt.Find(label)
					if !ok {
						continue
					}
					if r.X < 0 || r.X+r.W > float32(width)+.5 || r.Y < 0 || r.Y+r.H > 640 || r.H < 40 {
						t.Fatal("notice escaped window", label, r)
					}
					if label == "消息提醒卡片" && (math.Abs(float64(r.Y-72)) > .5 || math.Abs(float64(r.W-min(float32(380), float32(width-32)))) > .5) {
						t.Fatal("card geometry", r)
					}
					if label == "回复提醒胶囊" {
						composer, _ := tt.Find("输入栏")
						if composer.H > 0 && r.Y+r.H > composer.Y-10 {
							t.Fatal("reply overlapped composer", r, composer)
						}
					}
				}
				if state == "both" && (!tt.HasText("消息提醒卡片") || !tt.HasText("回复提醒胶囊")) {
					t.Fatal("separate reminders not shown")
				}
				if state == "message" && !tt.HasText(time.UnixMilli(1795890600000).Format("15:04")+" · 3 条新提醒") {
					t.Fatal("group count/clock", tt.Texts())
				}
				capturePrivateRound(t, tt, fmt.Sprintf("notice-%s-%d", state, width))
			})
		}
	}
}
func TestMainNoticePriorityAndScope(t *testing.T) {
	a := navigationFixture()
	defer a.shutdown()
	showNoticeFixture(a, "message")
	showNoticeFixture(a, "presence")
	if a.alerts.notice.Kind != "message" || a.alerts.notice.Count != 3 {
		t.Fatal("presence erased messages")
	}
	showNoticeFixture(a, "mention")
	mention := a.alerts.notice
	showNoticeFixture(a, "message")
	if a.alerts.notice != mention {
		t.Fatal("ordinary message erased mention")
	}
	showNoticeFixture(a, "reply")
	reply := a.alerts.reply
	if a.alerts.notice != mention || reply == nil {
		t.Fatal("reply erased persistent mention")
	}
	tt := ui.NewTester(a.view, 1200, 640)
	tt.Frame()
	tt.Move(0, 0)
	tt.Advance(9 * time.Second)
	if a.alerts.reply != nil || a.alerts.notice != mention {
		t.Fatal("independent lifetimes", a.alerts.reply, a.alerts.notice)
	}
	showNoticeFixture(a, "reply")
	a.roomName = "another-room"
	tt.Frame()
	if a.alerts.notice != nil || a.alerts.reply != nil {
		t.Fatal("notices crossed room boundary")
	}
}
func TestMainNoticeLifetimePauseFocusAndReturn(t *testing.T) {
	for _, kind := range []string{"message", "reply"} {
		t.Run(kind, func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			click(t, tt, "消息输入框")
			showNoticeFixture(a, kind)
			tt.Frame()
			tt.Frame()
			if !tt.Focused("消息输入框") {
				t.Fatal("arrival stole composer focus")
			}
			n, label, closeLabel := a.alerts.notice, "消息提醒卡片", "关闭提醒"
			if kind == "reply" {
				n, label, closeLabel = a.alerts.reply, "回复提醒胶囊", "关闭回复提醒"
			}
			tt.Move(0, 0)
			tt.Advance(2 * time.Second)
			before := n.Remaining
			r, ok := tt.Find(label)
			if !ok {
				t.Fatal("missing notice")
			}
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Frame()
			tt.Advance(10 * time.Second)
			if n.Remaining != before {
				t.Fatal("hover did not pause remaining time", n.Remaining, before)
			}
			tt.Move(0, 0)
			tt.Frame()
			tt.Advance(time.Second)
			if n.Remaining >= before || n.Remaining <= 0 {
				t.Fatal("leave did not resume remainder", n.Remaining, before)
			}
			for i := 0; i < 60 && !tt.Focused(closeLabel); i++ {
				tt.Key(0, ui.KeyTab)
			}
			if !tt.Focused(closeLabel) {
				t.Fatal("notice close inaccessible by Tab")
			}
			before = n.Remaining
			tt.Advance(10 * time.Second)
			if n.Remaining != before {
				t.Fatal("keyboard focus did not pause")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Frame()
			if tt.HasText(label) || !tt.Focused("消息输入框") {
				t.Fatal("Escape/focus return", tt.Focused("消息输入框"))
			}
		})
	}
}
func TestMainNoticeOpenAndManagedSender(t *testing.T) {
	a := navigationFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	showNoticeFixture(a, "both")
	tt.Frame()
	click(t, tt, "查看回复消息")
	tt.Frame()
	if a.alerts.reply != nil || a.alerts.notice == nil || !a.readMessages[2] || a.panel != "chat" {
		t.Fatal("open did not read and locate only reply")
	}
	b := managedReadingFixture()
	defer b.shutdown()
	b.windowAway = true
	m := recoveryMessage(201)
	m.Sender.AvatarURL = "https://profile.fixture.invalid/fresh.png"
	m.Timestamp = 1795890600000
	b.managedMessageAlert(m)
	if b.alerts.notice == nil || b.alerts.notice.Profile.AvatarURL != m.Sender.AvatarURL || b.alerts.notice.At.UnixMilli() != m.Timestamp {
		t.Fatal("arrival lost sender before history merge", b.alerts.notice)
	}
	b.clearAlertScope(b.currentAlertScope())
	if b.alerts.notice != nil || b.alerts.reply != nil {
		t.Fatal("logout scope did not clear")
	}
}
func TestMainNoticePreviewNoRawPayload(t *testing.T) {
	input := "<$SEKAI:Image:spoiler=yes:https://example.invalid/secret> ||秘密\n秘密|| https://example.invalid/link"
	got := noticePreview(input, false)
	for _, secret := range []string{"example", "秘密", "SEKAI"} {
		if strings.Contains(got, secret) {
			t.Fatal("ordinary preview exposed payload", got)
		}
	}
}

func TestMainNoticeReplyLiftAndCollapsedMembers(t *testing.T) {
	for _, shown := range []bool{true, false} {
		t.Run(fmt.Sprint(shown), func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			a.showMembers = shown
			tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.Frame()
			showNoticeFixture(a, "reply")
			tt.Frame()
			tt.Frame()
			r, _ := tt.Find("回复提醒胶囊")
			chat, _ := tt.Find("聊天主区")
			if math.Abs(float64(r.X+r.W/2-chat.X-chat.W/2)) > 1 {
				t.Fatal("reply not centered on chat", r, chat)
			}
			click(t, tt, "消息输入框")
			tt.Type("@K")
			tt.Frame()
			tt.Frame()
			menu, ok := tt.Find("输入补全")
			if !ok {
				t.Fatal("missing real completion")
			}
			r, _ = tt.Find("回复提醒胶囊")
			if r.Y+r.H > menu.Y-10 {
				t.Fatal("reply covers completion", r, menu)
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			tt.Frame()
			r, _ = tt.Find("回复提醒胶囊")
			composer, _ := tt.Find("输入栏")
			if r.H == 0 || math.Abs(float64(composer.Y-r.Y-r.H-12)) > 1 {
				t.Fatal("completion dismissal lost reply position", r, composer)
			}
			a.panel = "tasks"
			tt.Frame()
			tt.Frame()
			r, _ = tt.Find("回复提醒胶囊")
			if math.Abs(float64(640-r.Y-r.H-20)) > 1 {
				t.Fatal("tool bottom override", r)
			}
		})
	}
}
func TestMainNoticeReplacementKeepsActionAndOwnEscape(t *testing.T) {
	a := navigationFixture()
	defer a.shutdown()
	tt := ui.NewTesterWith(a.view, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
	click(t, tt, "消息输入框")
	showNoticeFixture(a, "both")
	tt.Frame()
	for i := 0; i < 60 && !tt.Focused("关闭提醒"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("关闭提醒") {
		t.Fatal("cannot focus mention action")
	}
	showNoticeFixture(a, "everyone")
	tt.Frame()
	if !tt.Focused("关闭提醒") {
		t.Fatal("replacement moved keyboard action")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if a.alerts.notice != nil || a.alerts.reply == nil || !tt.Focused("消息输入框") {
		t.Fatal("own Escape dismissed the other notice or lost focus")
	}
	a.settingsOpen = true
	tt.Frame()
	tt.Advance(9 * time.Second)
	if a.alerts.reply != nil {
		t.Fatal("hidden timed notice survived main's expiry")
	}
}

func TestMainNoticePausedRedrawAndReducedMotion(t *testing.T) {
	for _, reduced := range []bool{false, true} {
		t.Run(fmt.Sprint(reduced), func(t *testing.T) {
			a := navigationFixture()
			defer a.shutdown()
			showNoticeFixture(a, "reply")
			builds := 0
			tt := ui.NewTesterWith(func(c *ui.Context) { builds++; c.SetTheme(a.theme); a.mainNotificationOverlay(c) }, 1200, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduced}})
			tt.Frame()
			tt.Move(0, 0)
			before := builds
			tt.Advance(time.Second)
			frames := builds - before
			if !reduced && frames < 30 {
				t.Fatal("reply countdown still advances in visible steps", frames)
			}
			if reduced && frames > 15 {
				t.Fatal("reduced motion needlessly animates timer", frames)
			}
			r, _ := tt.Find("回复提醒胶囊")
			tt.Move(r.X+r.W/2, r.Y+r.H/2)
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			before = builds
			remaining := a.alerts.reply.Remaining
			tt.Advance(time.Second)
			if builds != before || a.alerts.reply.Remaining != remaining {
				t.Fatal("paused notice keeps repainting or counting down", builds-before)
			}
			tt.Move(0, 0)
			tt.Frame()
			tt.Advance(200 * time.Millisecond)
			if a.alerts.reply.Remaining >= remaining {
				t.Fatal("leaving hover did not restart countdown")
			}
		})
	}
}

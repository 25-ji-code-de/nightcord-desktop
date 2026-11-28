package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"path/filepath"
	"testing"
	"time"
)

func readingFixture() *desktop {
	a := toolPageFixture(100)
	a.connected = true
	p := a.alertsFor(a.currentAlertScope())
	p.Sound = false
	p.Effects = false
	return a
}
func TestReadingArrivalsPreserveHistoryAndJumpFirst(t *testing.T) {
	a := readingFixture()
	tt := ui.NewTester(a.view, 1200, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.list.ScrollTo(30, ui.Start)
	tt.Frame()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	before, _ := tt.Find("消息 31")
	for i := 0; i < 30; i++ {
		a.receive(serverEvent{Name: "雪", User: serverUser{ID: "yuki", Name: "雪"}, Message: fmt.Sprintf("新增 %d", i), Timestamp: int64(1000 + i)})
	}
	a.receive(serverEvent{Name: "雪", User: serverUser{ID: "yuki", Name: "雪"}, Message: "重复", Timestamp: 1000})
	tt.Frame()
	tt.Frame()
	after, _ := tt.Find("消息 31")
	if before.Y != after.Y || a.reading.unread != 30 || a.reading.firstUnread != 1000 || a.alerts.notice != nil {
		t.Fatal("history displaced or duplicate/ordinary overlay", before, after, a.reading.unread, a.alerts.notice)
	}
	if !tt.HasText("30 条新消息") || tt.HasText("跳到最新消息") {
		t.Fatal("new edge tab missing")
	}
	capturePrivateRound(t, tt, "reading-new-1200")
	click(t, tt, "30 条新消息")
	tt.Advance(50 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	tt.Frame()
	if a.highlightID != 1000 || a.reading.unread != 0 || !tt.Focused("消息 1000") {
		t.Fatal("did not jump to first unseen", a.highlightID, a.reading.unread)
	}
	if a.list.AtEnd() {
		t.Fatal("first unseen was skipped to latest")
	}
	click(t, tt, "跳到最新消息")
	tt.Frame()
	tt.Frame()
	if !a.list.AtEnd() || !tt.Focused("消息输入框") {
		t.Fatal("latest navigation/focus")
	}
}
func TestReadingBookmarkRestartScopeAndTransientRows(t *testing.T) {
	a := readingFixture()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	tt := ui.NewTester(a.view, 1200, 780)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.list.ScrollTo(30, ui.Start)
	tt.Frame()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	saved := a.savedReading()
	if !validReadingBookmark(saved) || saved.ID < 31 || saved.ID > 50 {
		t.Fatal("visible bottom row not captured", saved)
	}
	a.persist()
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	bt := ui.NewTester(b.view, 1200, 780)
	bt.SetPreferences(ui.Preferences{ReduceMotion: true})
	bt.Frame()
	bt.Advance(time.Second)
	if b.savedReading() != saved || !b.list.AtEnd() || !bt.HasText("回到上次读到的位置") {
		t.Fatal("restart overwrote old bookmark", saved, b.savedReading())
	}
	capturePrivateRound(t, bt, "reading-resume-1200")
	click(t, bt, "回到上次读到的位置")
	bt.Advance(50 * time.Millisecond)
	bt.Frame()
	bt.Frame()
	row, ok := bt.Find(fmt.Sprintf("消息 %d", saved.ID))
	log, _ := bt.Find("消息列表")
	if !ok || math.Abs(float64(row.Y-log.Y-saved.Offset)) > 3 {
		t.Fatal("resume offset", row, log, saved)
	}
	b.scopes["other"] = savedScope{}
	b.restoreScope("other")
	if b.savedReading().ID != 0 || b.reading.unread != 0 {
		t.Fatal("bookmark crossed identity/room")
	}
	for _, bad := range []readingBookmark{{ID: -1}, {ID: 2, Offset: float32(math.NaN())}, {ID: 2, Offset: 100001}} {
		if validReadingBookmark(bad) {
			t.Fatal("invalid bookmark accepted")
		}
	}
}
func TestReadingComposerOverlayAndMutedCounter(t *testing.T) {
	for _, width := range []int{320, 760, 1200} {
		a := readingFixture()
		p := a.alertsFor(a.currentAlertScope())
		p.PausedUntil = time.Now().Add(time.Hour).UnixMilli()
		tt := ui.NewTester(a.view, width, 780)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		a.list.ScrollTo(20, ui.Start)
		tt.Frame()
		tt.Frame()
		a.draft = "第一行\n第二行\n第三行"
		a.receive(serverEvent{Name: "雪", User: serverUser{ID: "yuki", Name: "雪"}, Message: "新消息", Timestamp: 1001})
		tt.Frame()
		tt.Frame()
		tab, ok := tt.Find("1 条新消息")
		input, _ := tt.Find("消息输入框")
		if !ok || tab.Y+tab.H > input.Y || tab.X < 0 || tab.X+tab.W > float32(width) {
			t.Fatal("tab overlaps composer", width, tab, input)
		}
		capturePrivateRound(t, tt, fmt.Sprintf("reading-multiline-%d", width))
	}
}

func TestReadingNearBottomAttentionFollowAndHistory(t *testing.T) {
	for _, managed := range []bool{false, true} {
		for _, distance := range []float32{149, 150, 220} {
			t.Run(fmt.Sprintf("managed=%t/distance=%g", managed, distance), func(t *testing.T) {
				a := readingFixture()
				if managed {
					a = managedReadingFixture()
					defer a.closeAccountFeatures()
				}
				tt := ui.NewTester(a.view, 760, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.Frame()
				tt.Frame()
				r, list, source := &a.reading, &a.list, "chat"
				if managed {
					r, list, source = &a.managedChat.reading.chatReadingState, &a.managedChat.list, "room-chat"
				}
				list.ScrollToEnd()
				tt.Frame()
				tt.Frame()
				if r.scroll.MaxY < 500 {
					t.Fatal("fixture did not overflow", r.scroll.MaxY)
				}
				r.scroll.Y = r.scroll.MaxY - distance
				tt.Frame()
				tt.Frame()
				actual := r.scroll.MaxY - r.scroll.Y
				if math.Abs(float64(actual-distance)) > .1 {
					t.Fatal("unexpected test scroll", actual, distance)
				}
				near := distance < 150
				if list.AtEnd() || a.viewingMessages(source) != near || tt.HasText("跳到最新消息") == near {
					t.Fatal("physical end / attention / latest visibility", list.AtEnd(), a.viewingMessages(source), near)
				}
				before := r.scroll.Y
				if managed {
					m := recoveryMessage(101)
					a.managedChat.conn.events <- managedEvent{frame: managedFrame{Type: "message", Message: &m}}
				} else {
					a.receive(serverEvent{User: serverUser{ID: "yuki", Name: "雪"}, Message: "距底部阈值消息", Timestamp: 1001})
				}
				tt.Frame()
				tt.Frame()
				if near {
					if !list.AtEnd() || r.unread != 0 || tt.HasText("1 条新消息") {
						t.Fatal("near-bottom did not follow silently", list.AtEnd(), r.unread)
					}
				} else {
					if list.AtEnd() || r.unread != 1 || math.Abs(float64(r.scroll.Y-before)) > 1 || !tt.HasText("1 条新消息") {
						t.Fatal("history was moved or arrival lost", list.AtEnd(), r.unread, r.scroll.Y, before)
					}
					// Re-entering the 150px region clears unread without forcibly
					// moving to the physical bottom until the next arrival.
					r.scroll.Y = r.scroll.MaxY - 100
					tt.Frame()
					tt.Frame()
					if r.unread != 0 || !a.viewingMessages(source) || list.AtEnd() {
						t.Fatal("near-bottom scroll attention", r.unread, list.AtEnd())
					}
				}
				a.windowAway = true
				if a.viewingMessages(source) {
					t.Fatal("background counted as attention")
				}
			})
		}
	}
}

package desktop

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func managedReadingFixture() *desktop {
	a := mainManagedFixture()
	d := &a.managedChat
	d.messages = nil
	for i := 1; i <= 100; i++ {
		m := recoveryMessage(int64(i))
		m.Sender.Authenticated = true
		m.Text = fmt.Sprintf("只在服务端保留的消息 %d", i)
		m.Timestamp = 1795910400000 + int64(i)*1000
		d.messages = append(d.messages, m)
	}
	d.loaded, d.ready = true, true
	d.syncedSeq, d.latestSeq = 100, 100
	d.list = ui.ListState{FollowEnd: true}
	return a
}
func TestManagedReadingRestartOffsetAndIsolation(t *testing.T) {
	a := managedReadingFixture()
	defer a.closeAccountFeatures()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	public := readingBookmark{ID: 123, Offset: 8}
	a.reading.previous = public
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	a.managedChat.list.ScrollTo(25, ui.Start)
	tt.Frame()
	tt.Frame()
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	saved := a.managedChat.reading.current
	if !validReadingBookmark(saved) || saved.ID < 26 || saved.ID > 40 {
		t.Fatal("visible bookmark missing", saved)
	}
	a.panel = "tasks"
	tt.Frame()
	if a.reading.previous != public {
		t.Fatal("managed capture changed public position")
	}
	data, err := os.ReadFile(a.storagePath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "只在服务端保留的消息") || !strings.Contains(string(data), "managed_reading") {
		t.Fatal("bookmark missing or private history persisted")
	}
	b := managedReadingFixture()
	defer b.closeAccountFeatures()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	bt := ui.NewTester(b.view, 1200, 640)
	bt.SetPreferences(ui.Preferences{ReduceMotion: true})
	bt.Frame()
	bt.Advance(time.Second)
	bt.Frame()
	if b.managedChat.reading.previous != saved || !b.managedChat.list.AtEnd() || !bt.HasText("回到上次读到的位置") {
		t.Fatal("restart replaced bookmark", b.managedChat.reading.previous, saved)
	}
	capturePrivateRound(t, bt, "managed-reading-resume-1200")
	click(t, bt, "回到上次读到的位置")
	bt.Frame()
	bt.Advance(50 * time.Millisecond)
	bt.Frame()
	bt.Frame()
	row, ok := bt.Find(fmt.Sprintf("用户房消息 %d", saved.ID))
	log, _ := bt.Find("用户房消息列表")
	if !ok || math.Abs(float64(row.Y-log.Y-saved.Offset)) > 3 || !bt.Focused(fmt.Sprintf("用户房消息 %d", saved.ID)) {
		t.Fatal("resume offset/focus", row, log, saved)
	}
	if b.reading.previous != public {
		t.Fatal("resume changed public bookmark")
	}
	capturePrivateRound(t, bt, "managed-reading-restored-1200")
	key := b.managedChat.reading.scope
	b.managedChat.room.ID = "r_" + strings.Repeat("c", 32)
	b.ensureManagedReading()
	if b.managedChat.reading.previous.ID != 0 || b.managedChat.reading.scope == key {
		t.Fatal("bookmark crossed room")
	}
	b.managedChat.room.ID = a.managedChat.room.ID
	b.managedChat.auth = dmTestSession("http://127.0.0.1:1", "sekai:other")
	b.ensureManagedReading()
	if b.managedChat.reading.previous.ID != 0 {
		t.Fatal("bookmark crossed account")
	}
	b.managedChat.auth = dmTestSession("http://127.0.0.1:2", "sekai:self")
	b.ensureManagedReading()
	if b.managedChat.reading.previous.ID != 0 {
		t.Fatal("bookmark crossed server")
	}
}
func TestManagedReadingFetchesMissingPageAndExhaustion(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			a := managedReadingFixture()
			defer a.closeAccountFeatures()
			d := &a.managedChat
			a.ensureManagedReading()
			d.reading.previous = readingBookmark{ID: 40, Offset: 16}
			d.messages = d.messages[80:]
			d.more = true
			tt := ui.NewTester(a.view, 760, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			click(t, tt, "回到上次读到的位置")
			tt.Frame()
			req := recoveryCommand(t, d.conn)
			if req["beforeSeq"] != int64(81) {
				t.Fatal("wrong history request", req)
			}
			messages := []managedMessage{}
			if !missing {
				for i := 40; i <= 80; i++ {
					messages = append(messages, recoveryMessage(int64(i)))
				}
			}
			d.conn.events <- managedEvent{frame: managedFrame{Type: "history", RequestID: req["requestId"].(string), Messages: messages, LatestSeq: 100, More: false}}
			tt.Frame()
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
			tt.Frame()
			if missing {
				if d.reading.previous.ID != 0 || d.reading.pending.ID != 0 || d.jump.problem != "上次阅读的消息已不在可用记录中。" {
					t.Fatal("exhausted history left unusable bookmark")
				}
			} else if d.jump.highlight != 40 || d.reading.previous.ID != 0 {
				t.Fatal("older page not restored", d.jump, d.reading)
			}
		})
	}
}

func TestManagedReadingTabBoundsAndAccessChanges(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := managedReadingFixture()
			defer a.closeAccountFeatures()
			a.ensureManagedReading()
			d := &a.managedChat
			d.reading.previous = readingBookmark{ID: 40, Offset: 16}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()
			button, ok := tt.Find("回到上次读到的位置")
			composer, _ := tt.Find("用户房输入栏")
			if !ok || button.X < 0 || button.X+button.W > float32(width) || button.Y+button.H > composer.Y {
				t.Fatal("bookmark overlay bounds", button, composer)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("managed-reading-%d", width))
			d.visibilityRequired = true
			d.ready = false
			d.messages = nil
			tt.Frame()
			if tt.HasText("回到上次读到的位置") || tt.HasText("只在服务端保留的消息 100") || d.reading.previous.ID != 40 {
				t.Fatal("restricted room exposed history or replaced anchor")
			}
			d.visibilityRequired = false
			d.blocked = true
			tt.Frame()
			if tt.HasText("回到上次读到的位置") {
				t.Fatal("revoked room exposes resume action")
			}
		})
	}
}

func TestManagedReadingNetworkFailurePreservesResume(t *testing.T) {
	a := managedReadingFixture()
	defer a.closeAccountFeatures()
	a.ensureManagedReading()
	d := &a.managedChat
	d.reading.previous = readingBookmark{ID: 40, Offset: 16}
	d.messages = d.messages[80:]
	d.more = true
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click(t, tt, "回到上次读到的位置")
	tt.Frame()
	req := recoveryCommand(t, d.conn)
	d.conn.events <- managedEvent{frame: managedFrame{Type: "error", Code: "rate_limited", RequestID: req["requestId"].(string)}}
	tt.Frame()
	if d.reading.previous.ID != 40 || d.reading.pending.ID != 0 {
		t.Fatal("temporary failure discarded resume position")
	}
	click(t, tt, "回到上次读到的位置")
	tt.Frame()
	req = recoveryCommand(t, d.conn)
	if req["beforeSeq"] != int64(81) {
		t.Fatal("retry cursor", req)
	}
	a.panel = "dm"
	tt.Frame()
	if d.reading.previous.ID != 40 || d.reading.visible {
		t.Fatal("navigation consumed pending bookmark")
	}
}

package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestAlertsClassifyIdentityRepliesAndLiteralExamples(t *testing.T) {
	a := newDesktop()
	for _, test := range []struct {
		body string
		want []string
	}{
		{"@K hi", []string{"mention", "message"}},
		{"[re:1] hi", []string{"reply", "message"}},
		{"@everyone hi", []string{"everyone", "message"}},
		{"`@K`\n> @everyone\n```\n[re:1]\n```", []string{"message"}},
		{"<$SEKAI:Mention:type=user;display=K:someone-else>", []string{"message"}},
		{"<$SEKAI:Code:lang=txt:@K>", []string{"message"}},
	} {
		got := a.messageAlertReasons(message{author: a.members[1], body: test.body})
		if !reflect.DeepEqual(got, test.want) {
			t.Fatalf("%q: %v", test.body, got)
		}
	}
	a.members[0].name = "Renamed"
	if !a.isMention(a.messages[3]) {
		t.Fatal("stored identity lost on rename")
	}
	if got := a.messageAlertReasons(message{author: a.members[0], body: "@everyone"}); len(got) != 0 {
		t.Fatal("self alert")
	}
}

func TestAlertsPreferencesIsolationDefaultsAndPersistence(t *testing.T) {
	a := newDesktop()
	a.storagePath = filepath.Join(t.TempDir(), "state.json")
	scope := a.currentAlertScope()
	p := a.alertsFor(scope)
	p.Volume = 35
	p.MentionNotice = false
	p.PausedUntil = 9007199254740991
	p.Followed["sekai:same"] = alertFollow{Name: "雪", Online: true}
	a.persist()
	b := newDesktop()
	if err := b.loadState(a.storagePath); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, b.alertsFor(scope)) {
		t.Fatal("preferences not restored")
	}
	b.roomName = "other"
	if b.alertsFor(b.currentAlertScope()).Volume != 50 {
		t.Fatal("room preference leak")
	}
	b.members[0].id = "other-account"
	if b.alertsFor(b.currentAlertScope()).PausedUntil != 0 {
		t.Fatal("account preference leak")
	}
	var normalized alertPreferences
	if err := json.Unmarshal([]byte(`{"Volume":200,"Message":"bad"}`), &normalized); err != nil || !normalized.Sound || normalized.Volume != 100 || normalized.Message != "away" {
		t.Fatal("partial preference normalization")
	}
}

func TestAlertsHistoryDedupePauseAndNoFallback(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	scope := a.currentAlertScope()
	p := a.alertsFor(scope)
	p.Message = "always"
	p.MessageNotice = "always"
	played := make(chan string, 8)
	a.alerts.play = func(_ context.Context, kind string, _ int) error { played <- kind; return nil }
	event := serverEvent{User: serverUser{ID: "other", Name: "Other"}, Message: "@K hello", Timestamp: 123}
	a.receive(event)
	if a.alerts.notice != nil {
		t.Fatal("history triggered notice")
	}
	a.connected = true
	a.receive(event)
	if a.alerts.notice != nil {
		t.Fatal("replay triggered notice")
	}
	p.MentionNotice = false
	p.MentionSound = false
	event.Timestamp++
	a.receive(event)
	if a.alerts.notice != nil {
		t.Fatal("disabled mention became ordinary notice")
	}
	select {
	case <-played:
		t.Fatal("disabled mention became message sound")
	default:
	}
	p.MentionNotice = true
	p.MentionSound = true
	event.Timestamp++
	a.receive(event)
	if a.alerts.notice == nil || a.alerts.notice.Kind != "mention" {
		t.Fatal("live mention missing")
	}
	select {
	case kind := <-played:
		if kind != "mention" {
			t.Fatal(kind)
		}
	case <-time.After(time.Second):
		t.Fatal("no sound")
	}
	a.alerts.notice = nil
	p.PausedUntil = time.Now().Add(time.Hour).UnixMilli()
	event.Timestamp++
	a.receive(event)
	if a.alerts.notice != nil || !a.isMention(a.messages[len(a.messages)-1]) {
		t.Fatal("pause should suppress delivery, retain inbox")
	}
	p.PausedUntil = 0
	a.panel = "room-chat"
	event.Timestamp++
	a.receive(event)
	if a.alerts.notice != nil {
		t.Fatal("public feedback leaked into managed room")
	}
}

func TestAlertsPresenceDebounceAndCancellation(t *testing.T) {
	a := newDesktop()
	a.observePresence(true)
	p := a.alertsFor(a.currentAlertScope())
	p.Presence = "all"
	p.Sound = false
	a.members = append(a.members, member{id: "new", name: "New"})
	a.observePresence(false)
	if change := a.alerts.transitions["new"]; !change.Online || time.Until(change.Due) > 2100*time.Millisecond {
		t.Fatal("online debounce")
	}
	a.members = a.members[:len(a.members)-1]
	a.observePresence(false)
	if len(a.alerts.transitions) != 0 {
		t.Fatal("brief presence was not coalesced")
	}
	a.queuePresence("new", "New", true)
	change := a.alerts.transitions["new"]
	change.Due = time.Now().Add(-time.Second)
	a.alerts.transitions["new"] = change
	ui.NewTester(a.view, 1200, 780).Frame()
	if a.alerts.notice == nil || a.alerts.notice.Kind != "online" {
		t.Fatal("stable transition not delivered")
	}
	started, stopped := make(chan struct{}), make(chan struct{})
	a.alerts.play = func(ctx context.Context, _ string, _ int) error {
		close(started)
		<-ctx.Done()
		close(stopped)
		return ctx.Err()
	}
	a.playAlert("message", 50)
	<-started
	a.closeAccountFeatures()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("sound survived logout")
	}
}

func TestAlertSettingsCategoriesFocusAndCards(t *testing.T) {
	for _, width := range []int{760, 1200} {
		a := newDesktop()
		a.settingsOpen = true
		tt := ui.NewTester(a.view, width, 780)
		tt.Advance(400 * time.Millisecond)
		if width == 1200 {
			click(t, tt, "设置分类 声音与免打扰")
			tt.Frame()
			click(t, tt, "提醒声音")
			if a.alertsFor(a.currentAlertScope()).Sound {
				t.Fatal("sound switch")
			}
			click(t, tt, "设置分类 消息提醒")
			tt.Frame()
			if !tt.HasText("新消息悬浮提醒") {
				t.Fatal("message category")
			}
			tt.Key(0, ui.KeyHome)
			tt.Frame()
		}
		if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
			os.MkdirAll(dir, 0755)
			a.settingsPage = "sound"
			if err := writeSnapshot(filepath.Join(dir, fmtWidth("settings", width)), a, width, 780); err != nil {
				t.Fatal(err)
			}
		}
		click(t, tt, "关闭设置")
		tt.Advance(400 * time.Millisecond)
		a.deliverAlert(a.currentAlertScope(), "chat", 4, "雪", "@K 新曲完成", []string{"mention", "message"})
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		if !tt.HasText("消息提醒卡片") {
			t.Fatal("notice card missing")
		}
		if dir := os.Getenv("NIGHTCORD_CAPTURE_DIR"); dir != "" {
			if err := writeSnapshot(filepath.Join(dir, fmtWidth("notice", width)), a, width, 780); err != nil {
				t.Fatal(err)
			}
		}
		click(t, tt, "查看消息")
		if a.alerts.notice != nil || a.highlightID != 4 || !a.readMessages[4] {
			t.Fatal("notice did not navigate/mark read")
		}
	}
}
func fmtWidth(prefix string, width int) string {
	if width == 760 {
		return prefix + "-760.png"
	}
	return prefix + "-1200.png"
}

func TestAlertAssetsAreBoundedStereoPCM(t *testing.T) {
	for _, kind := range strings.Fields("message mention reply online offline enter join quit") {
		data, err := alertSoundFiles.ReadFile("assets/sounds/" + kind + ".pcm")
		if err != nil || len(data) < 3840 || len(data) > 192000*10 || len(data)%4 != 0 {
			t.Fatal(kind, err)
		}
	}
}

func TestPrivateAlertsClearWhenAccessIsLost(t *testing.T) {
	a := newDevDesktop()
	s := dmTestSession("http://127.0.0.1:1", "sekai:self")
	a.pass = s
	a.panel = "room-chat"
	id := "r_" + strings.Repeat("a", 32)
	conn := &managedConnection{cancel: func() {}, events: make(chan managedEvent, 1)}
	a.managedChat = managedChatState{auth: s, room: managedRoom{ID: id}, conn: conn, ready: true}
	a.alerts.notice = &alertNotice{Scope: a.currentAlertScope(), Body: "private room preview"}
	conn.events <- managedEvent{err: errors.New("access revoked")}
	ui.NewTester(a.view, 1200, 780).Frame()
	if a.alerts.notice != nil {
		t.Fatal("permission loss retained message preview")
	}
	a.panel = "dm"
	a.dm = dmState{auth: s, selected: strings.Repeat("b", 64)}
	a.alerts.notice = &alertNotice{Scope: a.currentAlertScope(), Body: "private DM preview"}
	a.closeDM()
	if a.alerts.notice != nil {
		t.Fatal("closed conversation retained preview")
	}
}

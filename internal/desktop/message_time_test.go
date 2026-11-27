package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestRoomTimeCalendarAndLegacyHistory(t *testing.T) {
	zone := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, zone)
	for _, tc := range []struct{ stamp, want string }{
		{"2026-11-28 20:01:02", "20:01:02"},
		{"2026-11-28 01:05:00", "01:05:00（25:05:00）"},
		{"2026-11-27 05:59:59", "昨天 05:59:59（29:59:59）"},
		{"2026-11-27 06:00:00", "昨天 06:00:00"},
		{"2026-11-26 12:00:00", "周四 12:00:00"},
		{"2026-11-22 12:00:00", "周日 12:00:00"},
		{"2026-11-21 12:00:00", "11月21日 12:00:00"},
		{"2026-11-29 12:00:00", "11月29日 12:00:00"},
		{"2025-12-31 23:59:59", "12月31日 23:59:59"},
	} {
		at, err := time.ParseInLocation("2006-01-02 15:04:05", tc.stamp, zone)
		if err != nil {
			t.Fatal(err)
		}
		if got := roomTimeLabel(at.UTC(), now); got != tc.want {
			t.Errorf("%s: %q != %q", tc.stamp, got, tc.want)
		}
	}
	for _, when := range []string{"20:01", "20:01:00", "周三 20:01:00", "昨日 20:01:00"} {
		m := message{id: 7, date: "2026-11-27", when: when}
		if got := messageTimeLabel(m, now); got != "昨天 20:01:00" {
			t.Fatal(when, got)
		}
		if m.when != when {
			t.Fatal("history mutated")
		}
	}
	m := message{id: int(now.UnixMilli()), date: "invalid", when: "legacy"}
	if messageTimeLabel(m, now) != "12:00:00" {
		t.Fatal("server timestamp not respected")
	}
	m.id = 1
	if messageTimeLabel(m, now) != "legacy" {
		t.Fatal("unparseable history lost")
	}
	// At the spring transition a local calendar day lasts only 23 hours.
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	now = time.Date(2026, 3, 9, 12, 0, 0, 0, zone)
	at := time.Date(2026, 3, 8, 12, 0, 0, 0, zone)
	if got := roomTimeLabel(at, now); got != "昨天 12:00:00" {
		t.Fatal(got)
	}
	if nextRoomDay(time.Date(2026, 3, 8, 0, 0, 0, 0, zone)) != 23*time.Hour {
		t.Fatal("midnight timer ignored DST")
	}
	if nextRoomDay(time.Date(2026, 11, 1, 0, 0, 0, 0, zone)) != 25*time.Hour {
		t.Fatal("fall midnight timer ignored DST")
	}
}

func TestRoomTimeRefreshesAtMidnight(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	var now time.Time
	tt := ui.NewTester(func(c *ui.Context) { now = c.Now(); a.view(c) }, 760, 540)
	at := now.Add(-time.Hour)
	a.messages = []message{{id: 1, author: a.members[0], body: "跨天保留", date: at.Format("2006-01-02"), when: at.Format("15:04:05")}}
	tt.Frame()
	before := messageTimeLabel(a.messages[0], now)
	if !tt.HasText(before) {
		t.Fatal("initial time missing", before)
	}
	tt.Advance(nextRoomDay(now) + time.Second)
	after := messageTimeLabel(a.messages[0], now)
	if before == after || !tt.HasText(after) {
		t.Fatal("day label did not refresh", before, after)
	}
}

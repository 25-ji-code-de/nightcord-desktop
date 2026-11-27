package desktop

import (
	"fmt"
	"strings"
	"time"
)

// Match the web's Chinese day labels and its 24–29 hour late-night clock.
// Compare calendar dates, rather than elapsed 24-hour periods, across DST.
func roomTimeLabel(at, now time.Time) string {
	at = at.In(now.Location())
	clock := at.Format("15:04:05")
	if at.Hour() < 6 {
		clock += fmt.Sprintf("（%02d:%02d:%02d）", at.Hour()+24, at.Minute(), at.Second())
	}
	day := func(t time.Time) time.Time {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	}
	days := int(day(now).Sub(day(at)).Hours() / 24)
	switch {
	case days == 0:
		return clock
	case days == 1:
		return "昨天 " + clock
	case days > 1 && days < 7:
		return []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[at.Weekday()] + " " + clock
	default:
		return fmt.Sprintf("%d月%d日 %s", at.Month(), at.Day(), clock)
	}
}

// Existing history stores a date and a clock string. Keep that storage format
// intact, including legacy weekday prefixes; unknown formats remain readable.
func messageTimeLabel(m message, now time.Time) string {
	if int64(m.id) >= 1_000_000_000_000 {
		return roomTimeLabel(time.UnixMilli(int64(m.id)), now)
	}
	fields := strings.Fields(m.when)
	if len(fields) > 0 {
		for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
			if at, err := time.ParseInLocation(layout, m.date+" "+fields[len(fields)-1], now.Location()); err == nil {
				return roomTimeLabel(at, now)
			}
		}
	}
	return m.when
}

func nextRoomDay(now time.Time) time.Duration {
	return time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location()).Sub(now)
}

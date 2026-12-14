package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type searchState struct {
	searchQuery, searchSender, searchFrom, searchTo string
	searchFilters                                   bool
	searchInput                                     ui.Handle
	searchCalendar                                  string
	searchCalendarDay                               time.Time
}

func (a *desktop) isMention(m message) bool { return len(a.messageAlertReasons(m)) > 1 }

func (a *desktop) unreadCount() int {
	n := 0
	for _, m := range a.inboxMessages() {
		if !a.toolReadMessages()[m.id] {
			n++
		}
	}
	return n
}

func validDate(s string) bool {
	if s == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", s)
	return err == nil
}

func (a *searchState) searchError() string {
	if !validDate(a.searchFrom) || !validDate(a.searchTo) {
		return "日期格式应为 YYYY-MM-DD，例如 2026-11-18"
	}
	if a.searchFrom != "" && a.searchTo != "" && a.searchFrom > a.searchTo {
		return "结束日期不能早于开始日期。"
	}
	return ""
}

func (a *desktop) searchResults() []message {
	var found []message
	if a.searchError() != "" {
		return found
	}
	q := strings.ToLower(strings.TrimSpace(a.searchQuery))
	author := strings.ToLower(strings.TrimSpace(a.searchSender))
	for _, m := range a.toolMessages() {
		if q != "" && !strings.Contains(strings.ToLower(m.body), q) && !strings.Contains(strings.ToLower(toolMessagePreview(m.body)), q) {
			continue
		}
		if m.system {
			continue
		}
		if !strings.Contains(strings.ToLower(m.author.name+"\n"+m.author.id), author) {
			continue
		}
		if a.searchFrom != "" && m.date < a.searchFrom {
			continue
		}
		if a.searchTo != "" && m.date > a.searchTo {
			continue
		}
		found = append(found, m)
	}
	return found
}

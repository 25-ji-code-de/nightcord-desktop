package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestSearchAuthorAndCalendar(t *testing.T) {
	a := newDesktop()
	a.panel, a.searchFilters = "search", true
	a.searchFrom = "2026-11-18"
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "发送者")
	tt.Type("YU") // Matches user ID "yuki", whose display name is 雪.
	if found := a.searchResults(); len(found) != 1 || found[0].id != 4 {
		t.Fatalf("user ID filter: %+v", found)
	}
	click(t, tt, "选择开始日期")
	if _, ok := tt.Find("开始日期日历"); !ok {
		t.Fatal("calendar did not open")
	}
	tt.Key(0, ui.KeyRight)
	tt.Key(0, ui.KeyEnter)
	if a.searchFrom != "2026-11-19" || a.searchCalendar != "" || len(a.searchResults()) != 0 {
		t.Fatalf("calendar selection: %q %q", a.searchFrom, a.searchCalendar)
	}
	click(t, tt, "选择开始日期")
	click(t, tt, "清除日期")
	if a.searchFrom != "" || len(a.searchResults()) != 1 {
		t.Fatal("calendar clear did not update search")
	}
	click(t, tt, "清除筛选")
	if a.searchSender != "" || a.searchQuery != "" || len(a.searchResults()) != 9 || !tt.Focused("搜索关键词") {
		t.Fatal("clear must reset filters and focus the keyword input")
	}
}

func TestHelpSearchCanCollapseAndReset(t *testing.T) {
	a := newDesktop()
	a.panel = "help"
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "搜索帮助")
	tt.Type("Disclaimer")
	if !tt.HasText(helpDisclaimer[2]) {
		t.Fatal("full disclaimer must be searchable")
	}
	click(t, tt, "免责声明")
	if tt.HasText(helpDisclaimer[2]) {
		t.Fatal("search results cannot be collapsed")
	}
	click(t, tt, "搜索帮助")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	if a.helpExpanded[len(helpEntries)-1] || !tt.HasText("搜索聊天记录") {
		t.Fatal("clearing help must restore collapsed topics")
	}
}

func TestSettingsLabelsToggleWithoutMovingOptions(t *testing.T) {
	a := newDesktop()
	a.settingsOpen = true
	tt := ui.NewTester(a.view, 1200, 780)
	before, _ := tt.Find("旧版")
	click(t, tt, "新版")
	tt.Advance(200 * time.Millisecond)
	after, _ := tt.Find("旧版")
	if before != after || a.classicMembers {
		t.Fatal("radio selection changed layout or failed")
	}
	label, _ := tt.Find("默认开启，关闭后界面统一使用直角。")
	tt.ClickAt(label.X+8, label.Y+label.H/2)
	tt.Frame()
	if a.rounded {
		t.Fatal("clicking switch description did not toggle the preference")
	}
}

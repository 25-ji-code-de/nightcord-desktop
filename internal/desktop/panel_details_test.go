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
	click(t, tt, "Nightcord 是什么")
	click(t, tt, "搜索帮助")
	tt.Type("隐私政策")
	if !tt.HasText("使用本网站即表示您已阅读并同意上述条款。") {
		t.Fatal("legal content missing")
	}
	click(t, tt, "项目说明与法律条款")
	if tt.HasText("使用本网站即表示您已阅读并同意上述条款。") {
		t.Fatal("search article cannot collapse")
	}
	click(t, tt, "清除搜索")
	if !a.help.open[helpContent.Sections[0].Entries[0].ID] || !tt.Focused("搜索帮助") {
		t.Fatal("clear lost pre-search state or focus")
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

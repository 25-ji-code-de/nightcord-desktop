package desktop

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

func click(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// Long task sheets are in the vertical tools scroller. Exercise scrolling,
// rather than clicking an off-screen element through the test driver.
func taskClick(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 12; i++ {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing task control %q", label)
		}
		if r.Y >= 50 && r.Y+r.H <= 770 {
			click(t, tt, label)
			return
		}
		delta := float32(180)
		if r.Y < 50 {
			delta = -180
		}
		tt.Scroll(1180, 420, 0, delta)
	}
	t.Fatalf("could not scroll to task control %q", label)
}

func TestNavigationSearchAndDraft(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "消息输入框")
	tt.Type("未发送的草稿")
	tt.Key(ui.Cmd, ui.KeyK)
	if a.panel != "search" {
		t.Fatal("search shortcut did not navigate")
	}
	click(t, tt, "搜索关键词")
	tt.Type("聴い")
	if !tt.HasText("1 条结果") || tt.HasText("もう少しでアップできそう") {
		t.Fatal("search results did not filter")
	}
	click(t, tt, "筛选")
	click(t, tt, "开始日期")
	tt.Type("2026-11-19")
	if !tt.HasText("没有找到匹配消息，试试其他关键词或筛选条件。") {
		t.Fatal("date filter was ignored")
	}
	click(t, tt, "清除筛选")
	click(t, tt, "跳转 4")
	if a.panel != "chat" || a.highlightID != 4 || a.draft != "未发送的草稿" {
		t.Fatal("jump lost draft or target")
	}
	click(t, tt, "搜索")
	if a.searchQuery != "" {
		t.Fatal("clear filters did not reset the keyword")
	}
	click(t, tt, "返回聊天")
	if a.draft != "未发送的草稿" {
		t.Fatal("return lost draft")
	}
	click(t, tt, "提及成员")
	click(t, tt, "提及 雪")
	if a.draft != "未发送的草稿 @雪 " || !tt.Focused("消息输入框") {
		t.Fatalf("mention insertion/focus: %q", a.draft)
	}
}

func TestInboxReadAndFilter(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "收件箱")
	if a.unreadCount() != 2 || !tt.HasText("@K 聴いとくね") || !tt.HasText("@everyone 誰がいる〜？") {
		t.Fatal("inbox mentions missing")
	}
	click(t, tt, "仅看未读")
	click(t, tt, "已读 8")
	if a.unreadCount() != 1 || tt.HasText("@everyone 誰がいる〜？") {
		t.Fatal("read filter did not remove read message")
	}
	click(t, tt, "全部标为已读")
	if a.unreadCount() != 0 || !tt.HasText("没有未读提醒。") {
		t.Fatal("mark all did not clear unread")
	}
	if _, ok := tt.Find("未读角标"); ok {
		t.Fatal("badge should disappear")
	}
	click(t, tt, "全部提醒")
	if !tt.HasText("@K 聴いとくね") {
		t.Fatal("read messages lost")
	}
}

func TestTasksEditCompleteDeleteUndo(t *testing.T) {
	a := newDesktop()
	a.tasks = nil
	tt := ui.NewTester(a.view, 1200, 780)
	taskClick(t, tt, "任务")
	taskClick(t, tt, "开单")
	taskClick(t, tt, "任务内容")
	tt.Type("检查新曲")
	taskClick(t, tt, "截止日期")
	tt.Type("2026-02-30")
	taskClick(t, tt, "交印")
	if len(a.tasks) != 0 || a.taskError == "" {
		t.Fatal("invalid date accepted")
	}
	taskClick(t, tt, "截止日期")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("2026-11-25")
	taskClick(t, tt, "交印")
	if len(a.tasks) != 1 || a.tasks[0].Title != "检查新曲" || a.taskTitle != "" {
		t.Fatalf("add failed: %#v", a.tasks)
	}
	if a.tasks[0].Station != "printer" || len(a.tasks[0].Sessions) != 0 {
		t.Fatal("uncollected ticket started timing")
	}
	taskClick(t, tt, "取单上轨")
	taskClick(t, tt, "完成任务 4")
	if !a.tasks[0].Done {
		t.Fatal("complete failed")
	}
	taskClick(t, tt, "取回挂单")
	if !a.tasks[0].Done {
		t.Fatal("collecting stamped ticket resumed timing")
	}
	taskClick(t, tt, "完成任务 4")
	if a.tasks[0].Done {
		t.Fatal("reopen failed")
	}
	taskClick(t, tt, "编辑任务 4")
	taskClick(t, tt, "任务内容")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("确认新曲")
	taskClick(t, tt, "保存修改")
	if a.tasks[0].Title != "确认新曲" || a.tasks[0].Due != "2026-11-25" {
		t.Fatal("edit failed")
	}
	taskClick(t, tt, "删除任务 4")
	if len(a.tasks) != 0 {
		t.Fatal("delete failed")
	}
	taskClick(t, tt, "撤销删除")
	if len(a.tasks) != 1 || a.tasks[0].ID != 4 || a.tasks[0].Title != "确认新曲" {
		t.Fatal("undo failed")
	}
}

func TestAppearancePersistence(t *testing.T) {
	a := newDesktop()
	path := filepath.Join(t.TempDir(), "state.json")
	if err := a.loadState(path); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.view, 1200, 780)
	click(t, tt, "设置")
	click(t, tt, "靛蓝")
	click(t, tt, "开启圆角")
	click(t, tt, "旧版")
	if a.paletteName != "indigo" || a.rounded || !a.classicMembers || a.theme.Radius != 0 {
		t.Fatal("appearance controls failed")
	}
	if a.colors.canvas != ui.Hex("#3D4070") {
		t.Fatal("indigo not applied")
	}
	click(t, tt, "关闭设置")
	click(t, tt, "收件箱")
	click(t, tt, "已读 8")
	click(t, tt, "任务")
	click(t, tt, "完成任务 1")
	b := newDesktop()
	if err := b.loadState(path); err != nil {
		t.Fatal(err)
	}
	if b.rounded || !b.classicMembers || b.paletteName != "indigo" || !b.readMessages[8] || !b.tasks[0].Done {
		t.Fatalf("state not restored: %#v", b)
	}
	restarted := ui.NewTester(b.view, 1200, 780)
	if b.colors.canvas != ui.Hex("#3D4070") || b.theme.Radius != 0 || restarted.HasText("文字聊天") {
		t.Fatal("restored appearance was not applied to the native view")
	}
	click(t, restarted, "设置")
	click(t, restarted, "灰紫配色预览")
	click(t, restarted, "开启圆角")
	click(t, restarted, "新版")
	restored := newDesktop()
	if err := restored.loadState(path); err != nil {
		t.Fatal(err)
	}
	if !restored.rounded || restored.classicMembers || restored.paletteName != "gray-purple" || !restored.readMessages[8] || !restored.tasks[0].Done {
		t.Fatal("changing settings back did not persist or lost other local data")
	}
	// A corrupt file must not be overwritten by later edits.
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	b = newDesktop()
	if b.loadState(path) == nil {
		t.Fatal("corruption not reported")
	}
	b.persist()
	data, _ := os.ReadFile(path)
	if string(data) != "invalid" {
		t.Fatal("corrupt file was overwritten")
	}
}

func TestChatScrollSurvivesNavigation(t *testing.T) {
	a := newDesktop()
	for i := 0; i < 70; i++ {
		a.send(fmt.Sprintf("历史消息 %d", i))
	}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Scroll(400, 250, 0, -900)
	first, last := a.list.Visible()
	if a.list.AtEnd() {
		t.Fatal("test failed to scroll away from end")
	}
	click(t, tt, "帮助")
	click(t, tt, "返回聊天")
	gotFirst, gotLast := a.list.Visible()
	if gotFirst != first || gotLast != last {
		t.Fatalf("scroll lost: %d..%d -> %d..%d", first, last, gotFirst, gotLast)
	}
	click(t, tt, "↓ 回到最新消息")
	if !a.list.AtEnd() || !tt.HasText("历史消息 69") {
		t.Fatal("return to latest failed")
	}
}

func TestPanelLayouts(t *testing.T) {
	for _, size := range [][2]int{{1200, 780}, {760, 540}} {
		for _, panel := range []struct{ key, label string }{{"search", "搜索"}, {"inbox", "收件箱"}, {"tasks", "任务"}, {"help", "帮助"}, {"settings", "设置"}} {
			t.Run(fmt.Sprintf("%s-%d", panel.key, size[0]), func(t *testing.T) {
				a := newDesktop()
				a.previewPanel(panel.key)
				a.searchFilters = true
				tt := ui.NewTester(a.view, size[0], size[1])
				r, ok := tt.Find(panel.label + "面板")
				wantWidth := float32(size[0] - navigationWidth - membersWidth)
				if size[0] <= 768 {
					wantWidth = float32(size[0])
				}
				if panel.key == "settings" {
					expected := min(float32(640), float32(size[0]-32))
					if size[0] >= 769 {
						expected = min(float32(900), float32(size[0]-48))
					}
					if !ok || r.W != expected || r.X < 0 || r.Y < 0 || r.Y+r.H > float32(size[1]) {
						t.Fatalf("modal bounds: %+v", r)
					}
					click(t, tt, "关闭设置")
					return
				}
				if !ok || r.W != wantWidth || r.H != float32(size[1]) {
					t.Fatalf("panel bounds: %+v", r)
				}
				if _, ok := tt.Find("消息输入框"); ok {
					t.Fatal("hidden chat remains interactive")
				}
				if _, ok := tt.Find("返回聊天"); !ok {
					t.Fatal("missing return action")
				}
				if dir := os.Getenv("NIGHTCORD_SNAPSHOTS"); dir != "" {
					f, err := os.Create(filepath.Join(dir, fmt.Sprintf("round2-%s-%d.png", panel.key, size[0])))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, tt.Image())
					f.Close()
					if err != nil {
						t.Fatal(err)
					}
				}
			})
		}
	}
}

func TestSearchPredicates(t *testing.T) {
	a := newDesktop()
	a.searchSender = "Amia"
	a.searchQuery = "EVERYONE"
	a.searchFrom, a.searchTo = "2026-11-18", "2026-11-18"
	if found := a.searchResults(); len(found) != 1 || found[0].id != 8 {
		t.Fatalf("combined predicates: %#v", found)
	}
	a.searchTo = "2026-11-17"
	if a.searchError() == "" || len(a.searchResults()) != 0 {
		t.Fatal("reversed date range accepted")
	}
	// Incoming mention classification uses recipient IDs, not display-name substrings.
	if a.isMention(message{author: a.members[0], everyone: true}) || a.isMention(message{author: a.members[1], body: "@Kite"}) {
		t.Fatal("spurious notification")
	}
	a.members[0].name = "renamed"
	if !a.isMention(a.messages[3]) {
		t.Fatal("rename broke mention identity")
	}
}

package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func toolPageFixture(count int) *desktop {
	a := newDesktop()
	a.members = a.members[:3]
	a.messages = nil
	for i := 1; i <= count; i++ {
		a.messages = append(a.messages, message{id: i, author: a.members[1], body: fmt.Sprintf("@K **作品 %03d** 完成", i), date: "2026-11-18", when: fmt.Sprintf("20:%02d:%02d", i/60, i%60), mentions: []string{"k"}})
	}
	a.draft = "😀 待发送"
	return a
}

// Reach load-more through actual keyboard scrolling; off-screen clicks would
// miss regressions where newly mounted results do not receive keyboard focus.
func tabToResult(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if tt.Focused(label) {
			return
		}
		tt.Key(0, ui.KeyTab)
	}
	t.Fatalf("Tab did not reach %s", label)
}
func resultCount(tt *ui.Tester) int {
	n := 0
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "跳转 ") {
			n++
		}
	}
	return n
}
func TestToolPaginationAndJump(t *testing.T) {
	for _, panel := range []string{"search", "inbox"} {
		for _, width := range []int{360, 1200} {
			t.Run(fmt.Sprintf("%s-%d", panel, width), func(t *testing.T) {
				a := toolPageFixture(105)
				defer a.closeAccountFeatures()
				a.panel = panel
				tt := ui.NewTester(a.view, width, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				if width == 1200 && !tt.HasText("99+") {
					t.Fatal("large unread badge not capped")
				}
				if n := resultCount(tt); n != 50 {
					t.Fatalf("first page: %d", n)
				}
				if _, ok := tt.Find("跳转 55"); ok {
					t.Fatal("unloaded result mounted")
				}
				tabToResult(t, tt, "加载更多消息")
				capturePrivateRound(t, tt, fmt.Sprintf("tools-page-end-%s-%d", panel, width))
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if n := resultCount(tt); n != 100 || !tt.Focused("跳转 55") {
					t.Fatalf("next page/focus: %d focus55=%v", n, tt.Focused("跳转 55"))
				}
				r, _ := tt.Find("跳转 55")
				if r.Y < 48 || r.Y+r.H > 640 {
					t.Fatal("new focus not scrolled into view", r)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("tools-page-more-%s-%d", panel, width))
				tabToResult(t, tt, "加载更多消息")
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				if resultCount(tt) != 105 || !tt.Focused("跳转 5") {
					t.Fatal("last page focus")
				}
				if _, ok := tt.Find("加载更多消息"); ok {
					t.Fatal("more remains after last page")
				}
				tt.Key(0, ui.KeyEnter)
				tt.Frame()
				tt.Advance(250 * time.Millisecond)
				if a.panel != "chat" || a.highlightID != 5 || a.draft != "😀 待发送" || !tt.Focused("消息 5") {
					t.Fatalf("jump focus/draft: panel=%s highlight=%d focus=%v", a.panel, a.highlightID, tt.Focused("消息 5"))
				}
				if panel == "inbox" && !a.readMessages[5] {
					t.Fatal("inbox jump did not mark read")
				}
				if panel == "search" && a.readMessages[5] {
					t.Fatal("search jump marked read")
				}
				tt.Key(0, ui.KeyTab)
				if !tt.Focused("查看资料 雪") {
					t.Fatal("Tab did not continue within target message")
				}
				a.panel = panel
				tt.Frame()
				if resultCount(tt) != 50 {
					t.Fatal("reopening did not reset page")
				}
			})
		}
	}
}

func TestToolBoundaryFocusRefresh(t *testing.T) {
	a := toolPageFixture(51)
	defer a.closeAccountFeatures()
	a.panel = "search"
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tabToResult(t, tt, "跳转 2")
	a.messages = append(a.messages, message{id: 52, author: a.members[1], body: "新消息"})
	tt.Frame()
	tt.Frame()
	if !tt.Focused("跳转 3") {
		t.Fatal("focused row pushed out of first page lost focus")
	}
	// A refresh must not pull keyboard focus away from the query input.
	tt.Key(ui.Cmd, ui.KeyK)
	a.messages = a.messages[1:]
	tt.Frame()
	if !tt.Focused("搜索关键词") {
		t.Fatal("refresh stole query focus")
	}
}

func TestToolPageChangesAndReadFocus(t *testing.T) {
	a := toolPageFixture(60)
	defer a.closeAccountFeatures()
	a.panel = "search"
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tabToResult(t, tt, "加载更多消息")
	tt.Key(0, ui.KeyEnter)
	if resultCount(tt) != 60 {
		t.Fatal("expand")
	}
	// A refresh/new message keeps the expanded window and same keyed row focus.
	a.messages = append(a.messages, message{id: 61, author: a.members[1], body: "新消息", date: "2026-11-18", when: "20:02"})
	tt.Frame()
	if resultCount(tt) != 61 || !tt.Focused("跳转 10") {
		t.Fatal("incoming message reset page or focus")
	}
	a.searchQuery = "作品 059 完成"
	tt.Frame()
	if resultCount(tt) != 1 || len(a.searchResults()) != 1 {
		t.Fatal("search must use visible Markdown text")
	}
	a.searchQuery = ""
	tt.Frame()
	if resultCount(tt) != 50 {
		t.Fatal("filter did not reset page")
	}
	a.toolResults.limit = 100
	a.roomName = "other-room"
	tt.Frame()
	if resultCount(tt) != 50 {
		t.Fatal("room did not reset page")
	}
	a.toolResults.limit = 100
	a.members[0].id = "different-identity"
	tt.Frame()
	if resultCount(tt) != 50 {
		t.Fatal("identity did not reset page")
	}
	a.members[0].id = "k"
	a.panel = "inbox"
	a.unreadOnly = true
	tt.Frame()
	tabToResult(t, tt, "已读 11")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.Focused("跳转 10") || resultCount(tt) != 50 {
		t.Fatal("read last row must focus next replacement")
	}
	a.inboxKind = "reply"
	tt.Frame()
	if resultCount(tt) != 0 {
		t.Fatal("inbox kind did not filter")
	}
	a.inboxKind = ""
	tt.Frame()
	if resultCount(tt) != 50 {
		t.Fatal("inbox filter did not reset")
	}
}

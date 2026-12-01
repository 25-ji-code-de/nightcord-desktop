package desktop

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestToolPaletteFocusAndStatus(t *testing.T) {
	for _, palette := range []string{"gray-purple", "indigo", "plum-orchid"} {
		for _, width := range []int{360, 1200} {
			t.Run(fmt.Sprintf("%s/%d", palette, width), func(t *testing.T) {
				a := toolVisualFixture()
				defer a.shutdown()
				a.paletteName = palette
				a.applyAppearance()
				a.panel = "search"
				tt := ui.NewTester(a.view, width, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				tt.UseScreenReader()
				tt.Type("第一行")
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleStatus, "1 条结果"); !ok {
					t.Fatal("missing search result status")
				}
				if !slices.Contains(tt.Announcements(), "1 条结果") {
					t.Fatal("query change not announced")
				}
				if !tt.Focused("搜索关键词") {
					t.Fatal("status stole query focus")
				}
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Key(0, ui.KeyBackspace)
				row, _ := tt.Find("跳转 4")
				tt.Move(row.X+5, row.Y+5)
				tt.Advance(200 * time.Millisecond)
				capturePrivateRound(t, tt, fmt.Sprintf("tool-palette-search-%s-%d", palette, width))
				click(t, tt, "筛选")
				tt.Move(float32(width-1), 639)
				tt.Advance(200 * time.Millisecond)
				capturePrivateRound(t, tt, fmt.Sprintf("tool-palette-filters-%s-%d", palette, width))
				a.panel = "inbox"
				tt.Frame()
				click(t, tt, "全部标为已读")
				tt.Frame()
				if _, ok := tt.AccessByRole(ui.RoleStatus, "0 条未读 · 1 条提醒"); !ok {
					t.Fatal("missing inbox count status", tt.Texts())
				}
				if !tt.Focused("全部提醒") {
					t.Fatal("read-all focus")
				}
				a.panel = "help"
				tt.Frame()
				node, ok := tt.AccessByRole(ui.RoleButton, "帮助主题 "+helpContent.Sections[0].Title)
				if !ok || !node.Checked {
					t.Fatal("topic must expose pressed state", node)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("tool-palette-help-%s-%d", palette, width))
				a.revealHelp("help-哪些内容可以跨设备同步")
				tt.Frame()
				tt.Frame()
				tt.Move(float32(width-1), 639)
				capturePrivateRound(t, tt, fmt.Sprintf("tool-palette-table-%s-%d", palette, width))
			})
		}
	}
}

func TestHistoryControlsExposeSyncState(t *testing.T) {
	a := newDesktop()
	defer a.shutdown()
	a.messages = a.messages[:1]
	a.publicHistory = publicHistoryState{available: true, moreBefore: true}
	tt := ui.NewTester(a.view, 760, 640)
	tt.UseScreenReader()
	a.publicHistory.moreAfter = true
	tt.Frame()
	b, ok := tt.AccessByRole(ui.RoleButton, "加载更早消息")
	if !ok || !b.Disabled {
		t.Fatal("sync action still enabled", b)
	}
	if _, ok := tt.AccessByRole(ui.RoleStatus, "正在补齐消息…"); !ok {
		t.Fatal("missing sync status")
	}
	// A failed catch-up retains its forward cursor/direction, but stops being busy.
	a.publicHistory.problem = "历史消息加载失败，请重试。"
	tt.Frame()
	b, ok = tt.AccessByRole(ui.RoleButton, "重试加载")
	if !ok || b.Disabled {
		t.Fatal("retry not restored", b)
	}
	if node, ok := tt.Access("公共历史消息"); ok && node.Busy {
		t.Fatal("failed catch-up still busy")
	}
}

package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestToolsFocusAndInboxKinds(t *testing.T) {
	for _, width := range []int{760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.messages = append(a.messages, message{id: 99, author: a.members[1], body: "[re:1] 回复测试"})
			a.panel = "search"
			tt := ui.NewTester(a.view, width, 780)
			if !tt.Focused("搜索关键词") {
				t.Fatal("search entry focus")
			}
			click(t, tt, "筛选")
			click(t, tt, "选择开始日期")
			tt.Key(0, ui.KeyEscape)
			if a.panel != "search" || a.searchCalendar != "" || !tt.Focused("开始日期") {
				t.Fatal("calendar escape closed search")
			}
			tt.Key(0, ui.KeyEscape)
			if a.panel != "chat" || !tt.Focused("消息输入框") {
				t.Fatal("search return focus")
			}
			a.panel = "tasks"
			tt.Frame()
			click(t, tt, "添加任务")
			if !tt.Focused("任务内容") {
				t.Fatal("task entry focus")
			}
			tt.Type("暂存任务")
			tt.Key(0, ui.KeyEscape)
			if a.panel != "tasks" || a.taskEditorOpen || !tt.Focused("添加任务") {
				t.Fatal("task escape depth/focus")
			}
			a.panel = "inbox"
			tt.Frame()
			click(t, tt, "回复我")
			if !tt.HasText("回复测试") || tt.HasText("@everyone 誰がいる〜？") {
				t.Fatal("reply filter", tt.Texts())
			}
			click(t, tt, "全体提及")
			if tt.HasText("回复测试") || !tt.HasText("@everyone 誰がいる〜？") {
				t.Fatal("everyone filter")
			}
			click(t, tt, "@ 我")
			if !tt.HasText("@K 聴いとくね") || tt.HasText("回复测试") {
				t.Fatal("identity filter")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("inbox-kinds-%d", width))
			click(t, tt, "所有类型")
			click(t, tt, "仅看未读")
			click(t, tt, "已读 99")
			if !tt.Focused("跳转 8") {
				t.Fatal("removed row lost focus")
			}
			click(t, tt, "全部标为已读")
			if !tt.Focused("全部提醒") || !tt.HasText("没有未读提醒。") {
				t.Fatal("empty inbox focus")
			}
		})
	}
}

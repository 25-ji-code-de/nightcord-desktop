package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Drive the real MyGo input pipeline: text edits and callbacks happen at
// different points in a frame, so these checks catch stale-draft/double-send bugs.
func TestComposer(t *testing.T) {
	a := newDesktop()
	tt := ui.NewTester(a.view, 1200, 780)
	initial := len(a.messages)
	if err := tt.Click("消息输入框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("原生消息")
	tt.Key(ui.Shift, ui.KeyEnter)
	tt.Type("第二行")
	if len(a.messages) != initial {
		t.Fatal("Shift+Enter sent the draft")
	}
	tt.Key(0, ui.KeyEnter)
	if len(a.messages) != initial+1 || a.messages[initial].body != "原生消息\n第二行" || a.draft != "" {
		t.Fatalf("Enter did not send and clear the complete draft: %#v, draft=%q", a.messages[initial:], a.draft)
	}
	tt.Type("再次发送")
	tt.Key(0, ui.KeyEnter)
	if len(a.messages) != initial+2 || a.messages[initial+1].body != "再次发送" || !tt.HasText("再次发送") {
		t.Fatal("Enter did not append the second message and bring it into view")
	}
	if !tt.Focused("消息输入框") {
		t.Fatal("sending lost composer focus")
	}
	tt.Type("   ")
	tt.Key(0, ui.KeyEnter)
	if len(a.messages) != initial+2 {
		t.Fatal("blank draft was sent")
	}
}

func TestLayoutAndMemberToggle(t *testing.T) {
	for _, size := range [][2]int{{1200, 780}, {760, 540}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			a := newDesktop()
			tt := ui.NewTester(a.view, size[0], size[1])
			bounds := func(label string) ui.Rect {
				t.Helper()
				r, ok := tt.Find(label)
				if !ok || r.W <= 0 || r.H <= 0 {
					t.Fatalf("%q is absent or empty: %+v", label, r)
				}
				return r
			}
			if size[0] <= 768 {
				chat := bounds("聊天主区")
				if chat.X != 0 || chat.W != float32(size[0]) {
					t.Fatal("mobile chat does not fill viewport")
				}
				if _, ok := tt.Find("主导航"); ok {
					t.Fatal("mobile drawer visible initially")
				}
				click(t, tt, "消息输入框")
				tt.Type("保留草稿")
				click(t, tt, "切换成员列表")
				tt.Advance(300000000)
				if bounds("成员栏").X != navigationWidth {
					t.Fatal("drawer column order")
				}
				tt.Key(0, ui.KeyEscape)
				tt.Advance(300000000)
				if a.drawerOpen || a.draft != "保留草稿" {
					t.Fatalf("drawer dismissal: open=%v draft=%q", a.drawerOpen, a.draft)
				}
				return
			}
			nav, chat, members := bounds("主导航"), bounds("聊天主区"), bounds("成员栏")
			if nav.W != navigationWidth || members.W != membersWidth || members.X != nav.X+nav.W || chat.X != members.X+members.W || chat.X+chat.W != float32(size[0]) {
				t.Fatalf("columns overlap or overflow: nav=%+v chat=%+v members=%+v", nav, chat, members)
			}
			input := bounds("消息输入框")
			if input.Y+input.H > float32(size[1]) {
				t.Fatalf("composer outside window: %+v", input)
			}
			if err := tt.Click("消息输入框"); err != nil {
				t.Fatal(err)
			}
			tt.Type("保留草稿")
			if err := tt.Click("收起成员列表"); err != nil {
				t.Fatal(err)
			}
			if a.showMembers || bounds("聊天主区").W != chat.W+membersWidth {
				t.Fatal("chat did not expand when members were hidden")
			}
			if err := tt.Click("展开成员列表"); err != nil {
				t.Fatal(err)
			}
			if !a.showMembers || a.draft != "保留草稿" || bounds("聊天主区").W != chat.W {
				t.Fatal("restoring members changed the draft or chat width")
			}
		})
	}
}

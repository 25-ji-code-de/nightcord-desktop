package desktop

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func navigationFixture() *desktop {
	a := chatVisualFixture()
	for i := range a.members {
		a.members[i].profile = serverUser{ID: a.members[i].id, Name: a.members[i].name}
	}
	a.members[1].profile.IsMobile = true
	a.knownMembers = append([]member(nil), a.members...)
	a.members = a.members[:3]
	a.voiceState.Members = []voiceMember{{MemberID: "voice-ena", User: a.members[2].profile, Publishing: true, Microphone: true}}
	return a
}
func TestRoomNavigationLayoutAndDestinations(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, classic := range []bool{true, false} {
			t.Run(fmt.Sprintf("%d-%t", width, classic), func(t *testing.T) {
				a := navigationFixture()
				a.devFeatures = true
				defer a.closeAccountFeatures()
				a.classicMembers = classic
				tt := ui.NewTester(a.view, width, 540)
				tt.Frame()
				if width <= 768 {
					click(t, tt, "切换成员列表")
					tt.Advance(250 * time.Millisecond)
				}
				tt.Move(float32(width-1), 539)
				tt.Advance(250 * time.Millisecond)
				counts := map[string]int{}
				for _, text := range tt.Texts() {
					counts[text]++
				}
				if counts["成员 えななん"] != 1 || counts["成员 Amia"] != 1 {
					t.Fatal("voice/offline member missing or duplicated", counts["成员 えななん"], counts["成员 Amia"])
				}
				if _, ok := tt.Find("移动端在线 yuki"); !ok {
					t.Fatal("mobile presence absent")
				}
				account, _ := tt.Find("账号栏")
				if account.X+account.W > float32(width) {
					t.Fatal("account escapes drawer", account)
				}
				for _, label := range []string{"频道消息", "频道动态", "房间大厅", "查看个人资料"} {
					r, ok := tt.Find(label)
					if !ok || r.X+r.W > float32(width) {
						t.Fatal("unreachable navigation", label, r)
					}
				}
				name, ok := tt.Find("えななん")
				if !ok || name.W < 40 {
					t.Fatalf("voice name hidden: %+v", name)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("navigation-%t-%d", classic, width))
				click(t, tt, "频道动态")
				tt.Advance(250 * time.Millisecond)
				if a.panel != "activity" || a.drawerOpen || !tt.HasText("暂无动态") {
					t.Fatal("activity destination did not close drawer")
				}
				a.addActivity("雪 加入了房间", "online", "")
				a.activity.items[0].at = time.Date(2026, 11, 18, 20, 0, 0, 0, time.Local)
				tt.Frame()
				if !tt.HasText("雪 加入了房间") {
					t.Fatal("activity failed to refresh")
				}
				capturePrivateRound(t, tt, fmt.Sprintf("activity-%d", width))
				click(t, tt, "返回聊天")
				tt.Type("😀 保留草稿")
				if width <= 768 {
					click(t, tt, "切换成员列表")
					tt.Advance(250 * time.Millisecond)
				}
				click(t, tt, "用户房")
				tt.Advance(250 * time.Millisecond)
				if a.panel != "rooms" || a.drawerOpen || a.draft != "😀 保留草稿" {
					t.Fatal("room entry changed draft or left drawer open", a.panel, a.draft)
				}
				a.goChat(false)
				tt.Frame()
				if width <= 768 {
					click(t, tt, "切换成员列表")
					tt.Advance(250 * time.Millisecond)
					tt.Key(0, ui.KeyEscape)
					tt.Advance(250 * time.Millisecond)
					if a.drawerOpen || !tt.Focused("切换成员列表") {
						t.Fatal("Escape failed to restore drawer trigger")
					}
					click(t, tt, "切换成员列表")
					tt.SetSize(1200, 780)
					tt.Frame()
					tt.SetSize(width, 540)
					tt.Frame()
					if a.drawerOpen {
						t.Fatal("resize reopened stale drawer")
					}
				}
			})
		}
	}
}
func TestRoomActivityScopeAndBound(t *testing.T) {
	a := newDevDesktop()
	defer a.closeAccountFeatures()
	original := len(a.messages)
	a.receive(serverEvent{Ready: true})
	if len(a.activity.items) != 3 {
		t.Fatal("welcome notices", len(a.activity.items))
	}
	a.receive(serverEvent{Ready: true})
	if len(a.activity.items) != 3 {
		t.Fatal("duplicated welcome")
	}
	a.alertsFor(a.alertScopeFor("chat", a.roomName)).PausedUntil = time.Now().Add(time.Hour).UnixMilli()
	a.receive(serverEvent{Joined: "来客", User: serverUser{ID: "guest", Name: "来客"}})
	if len(a.activity.items) != 3 {
		t.Fatal("presence was not debounced")
	}
	flush := func() {
		for id, change := range a.alerts.transitions {
			change.Due = time.Now().Add(-time.Second)
			a.alerts.transitions[id] = change
		}
		ui.NewTester(a.view, 760, 540)
	}
	flush()
	a.receive(serverEvent{Quit: "来客", UserID: "guest"})
	flush()
	if len(a.activity.items) != 5 || a.activity.items[0].kind != "offline" || a.activity.items[1].kind != "online" {
		t.Fatal("muting suppressed activity")
	}
	a.receive(serverEvent{Joined: "隐身", User: serverUser{ID: "hidden", Name: "隐身"}, Silent: true})
	if len(a.activity.items) != 5 {
		t.Fatal("silent presence disclosed")
	}
	if len(a.messages) != original {
		t.Fatal("activity entered searchable message history")
	}
	for i := 0; i < 220; i++ {
		a.addActivity(fmt.Sprint(i), "system", "")
	}
	if len(a.activity.items) != 200 || a.activity.items[0].text != "219" || a.activity.items[199].text != "20" {
		t.Fatal("activity retention/order")
	}
	a.roomName = "nightcord-test"
	a.syncActivity()
	if len(a.activity.items) != 0 || a.publicRoomName() != "测试" {
		t.Fatal("room activity leaked")
	}
	a.addActivity("旧身份", "system", "")
	a.members[0].id = "other"
	a.syncActivity()
	if len(a.activity.items) != 0 {
		t.Fatal("identity activity leaked")
	}
	a.roomName = strings.Repeat("长房间名称", 40)
	tt := ui.NewTester(a.view, 360, 540)
	r, ok := tt.Find("当前房间名称")
	if !ok || r.X+r.W > 360 {
		t.Fatal("room title overflow", r)
	}
}

func TestRoomNavigationShortWindowKeyboard(t *testing.T) {
	a := navigationFixture()
	a.devFeatures = true
	defer a.closeAccountFeatures()
	tt := ui.NewTester(a.view, 760, 350)
	click(t, tt, "切换成员列表")
	tt.Advance(250 * time.Millisecond)
	tt.Scroll(28, 200, 0, 600)
	tt.Advance(300 * time.Millisecond)
	click(t, tt, "设置")
	tt.Advance(300 * time.Millisecond)
	if !a.settingsOpen || a.drawerOpen {
		t.Fatal("short rail settings unreachable or drawer stayed open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	click(t, tt, "切换成员列表")
	tt.Advance(300 * time.Millisecond)
	click(t, tt, "我的资料")
	tt.Advance(300 * time.Millisecond)
	if !a.profileOpen {
		t.Fatal("whole profile button not interactive")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if !a.drawerOpen || !tt.Focused("我的资料") {
		t.Fatalf("profile did not return to drawer trigger: drawer=%t profile=%t focused=%t", a.drawerOpen, a.profileOpen, tt.Focused("我的资料"))
	}
	capturePrivateRound(t, tt, "navigation-short-keyboard")
	tt.Key(0, ui.KeyEscape)
	tt.Advance(300 * time.Millisecond)
	if !tt.Focused("切换成员列表") {
		t.Fatal("nested Escape lost trigger")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click(t, tt, "切换成员列表")
	r, _ := tt.Find("主导航")
	if r.X != 0 {
		t.Fatal("reduced motion drawer is still moving", r)
	}
}

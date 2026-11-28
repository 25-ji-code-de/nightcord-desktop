package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestMainRoomFieldsLayoutKeyboardAndReadonly(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := mainManagedFixture()
			defer a.closeAccountFeatures()
			a.panel = "rooms"
			a.rooms.auth = a.pass
			a.rooms.config = roomsResponse{Mode: "on", Create: true}
			a.rooms.screen = "create"
			a.rooms.form = roomSettings{Name: "深夜作业室", Discoverability: "unlisted", JoinPolicy: "invite", VisibilityPolicy: "hidden"}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			name, _ := tt.Find("用户房名称")
			description, _ := tt.Find("用户房简介")
			if name.H < 43.99 || description.H < 103.99 || name.X < 0 || name.X+name.W > float32(width) || name.W > 760 {
				t.Fatal("field bounds", name, description)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-fields-%d", width))
			click(t, tt, "用户房名称")
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("用户房简介") {
				t.Fatal("field tab order")
			}
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("仅限邀请") {
				t.Fatal("policy tab stop")
			}
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if a.rooms.form.JoinPolicy != "open" || a.rooms.form.Discoverability != "unlisted" || !tt.Focused("链接加入") {
				t.Fatal("link policy keyboard")
			}
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if a.rooms.form.Discoverability != "listed" || !tt.Focused("公开展示") {
				t.Fatal("listed policy keyboard")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("room-fields-policy-%d", width))
			tt.Key(0, ui.KeyTab)
			if !tt.Focused("允许完全隐藏") {
				t.Fatal("visibility tab stop")
			}
			tt.Key(0, ui.KeyDown)
			tt.Frame()
			if a.rooms.form.VisibilityPolicy != "online" || !tt.Focused("不允许隐藏状态") {
				t.Fatal("visibility keyboard")
			}
			before := a.rooms.form
			a.rooms.config.Mode = "read-only"
			tt.Frame()
			tt.Key(0, ui.KeyDown)
			tt.Type("不应写入")
			if a.rooms.form != before {
				t.Fatal("readonly fields mutated")
			}
		})
	}
}

func TestMainRoomCreateUsesMainDefault(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	a.panel = "rooms"
	a.rooms.auth = a.pass
	a.rooms.config = roomsResponse{Mode: "on", Create: true, Discovery: true}
	tt := ui.NewTester(a.view, 1200, 640)
	click(t, tt, "创建房间")
	if a.rooms.form.JoinPolicy != "invite" || a.rooms.form.Discoverability != "unlisted" || a.rooms.form.VisibilityPolicy != "hidden" {
		t.Fatal("main create defaults")
	}
}

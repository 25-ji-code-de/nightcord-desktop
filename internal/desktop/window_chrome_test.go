package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

type testWindow struct {
	minimized, closed, toggles int
	maximized                  bool
}

func (w *testWindow) Minimize()         { w.minimized++ }
func (w *testWindow) Close()            { w.closed++ }
func (w *testWindow) IsMaximized() bool { return w.maximized }
func (w *testWindow) ToggleMaximize()   { w.toggles++; w.maximized = !w.maximized }

func TestWindowControlsAcrossRoutesAndDialogs(t *testing.T) {
	for _, size := range [][2]int{{1200, 780}, {760, 780}, {360, 780}, {320, 540}, {320, 320}, {760, 320}} {
		width, height := size[0], size[1]
		for _, route := range []string{"chat", "friends", "dm", "rooms", "room-chat", "search", "inbox", "tasks", "help", "settings", "profile", "voice", "login", "image", "drawer", "stacked"} {
			t.Run(fmt.Sprintf("%s-%dx%d", route, width, height), func(t *testing.T) {
				a := newDesktop()
				if route == "dm" || route == "rooms" || route == "room-chat" {
					a.devFeatures = true
				}
				w := &testWindow{}
				a.window, a.draft = w, "未发送的草稿"
				switch route {
				case "login":
					a.loginOpen = true
				case "image":
					a.imageOpen = true
				case "drawer":
					a.drawerOpen = true
				case "stacked":
					a.settingsOpen, a.profileOpen, a.loginOpen = true, true, true
				default:
					a.previewPanel(route)
				}
				tt := ui.NewTester(a.view, width, height)
				tt.Frame()
				for i, label := range []string{"最小化窗口", "最大化窗口", "关闭窗口"} {
					r, ok := tt.Find(label)
					if !ok || r.W != 20 || r.H != 28 || r.X != float32(width-72+i*20) || r.Y < 0 || r.Y > 11 {
						t.Fatalf("%s bounds: %+v, found=%v", label, r, ok)
					}
				}
				click(t, tt, "最小化窗口")
				click(t, tt, "最大化窗口")
				if !w.maximized {
					t.Fatal("maximize click did not reach the window")
				}
				click(t, tt, "还原窗口")
				click(t, tt, "关闭窗口")
				if w.minimized != 1 || w.toggles != 2 || w.maximized || w.closed != 1 {
					t.Fatalf("window actions: %+v", w)
				}
				if a.draft != "未发送的草稿" {
					t.Fatal("window controls changed the draft")
				}
				if route == "login" && !a.loginOpen || route == "settings" && !a.settingsOpen || route == "stacked" && !a.loginOpen {
					t.Fatal("window controls dismissed the modal")
				}
			})
		}
	}
}

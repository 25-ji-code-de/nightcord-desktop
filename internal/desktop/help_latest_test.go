package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math"
	"strings"
	"testing"
	"time"
)

func TestLatestHelpTopicsSearchLinksAndReset(t *testing.T) {
	if helpContent.Reference != "21b13ec14292c7ada34e30b6c53932bc8dbbd69d" || len(helpContent.Sections) != 9 {
		t.Fatal("wrong help reference")
	}
	total := 0
	for _, ch := range helpContent.Sections {
		total += len(ch.Entries)
	}
	if total != 50 {
		t.Fatal("missing articles", total)
	}
	for _, size := range [][2]int{{375, 812}, {812, 375}, {1200, 780}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := newDesktop()
			a.panel = "help"
			a.draft = "保留帮助草稿"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			for _, ch := range helpContent.Sections {
				r, ok := tt.Find("帮助主题 " + ch.Title)
				if !ok || r.H < 44 || r.X < 0 || r.X+r.W > float32(size[0])+1 {
					t.Fatal("topic target overflow", ch.Title, r)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("latest-help-%d", size[0]))
			queryBox, _ := tt.Find("搜索帮助")
			click(t, tt, "搜索帮助")
			tt.Type("内容没有保存")
			clear, ok := tt.Find("帮助清除搜索")
			after, _ := tt.Find("搜索帮助")
			if !ok || after.W != queryBox.W || clear.X < after.X || clear.X+clear.W > after.X+after.W || clear.Y != after.Y {
				t.Fatal("clear must overlay a stable input", after, clear)
			}
			if !tt.HasText("找到 1 项相关内容") {
				t.Fatal("search did not match current main")
			}
			// Target can be hidden by the current search and a different topic.
			a.revealHelp("help-哪些内容可以跨设备同步")
			tt.Frame()
			tt.Frame()
			if a.helpQuery != "" || !tt.Focused("哪些内容可以跨设备同步") {
				t.Fatal("cross-reference focus/query")
			}
			target, _ := tt.Find("哪些内容可以跨设备同步")
			if math.Abs(float64(target.Y-72)) > 1 {
				t.Fatal("reference offset", target)
			}
			first, _ := tt.Find("帮助单元格 内容")
			second, _ := tt.Find("帮助单元格 保存与同步方式")
			padding := float32(24)
			if size[0] <= 768 {
				padding = 18
			}
			if math.Abs(float64(first.W-(first.W+second.W)*.3-padding)) > .1 || first.Y != second.Y || first.H != second.H {
				t.Fatal("fixed table columns and equal row heights", first, second)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("latest-help-answer-%d", size[0]))
			a.help.scroll.Y = 0
			a.helpQuery = "NOT-A-HELP-TOPIC <script>"
			tt.Frame()
			if !tt.HasText("没有找到相关内容，试试其他关键词。") {
				t.Fatal("missing empty state")
			}
			click(t, tt, "清除搜索")
			if !tt.Focused("搜索帮助") {
				t.Fatal("clear focus")
			}
			a.revealHelp("help-关于-nightcord")
			tt.Frame()
			tt.Frame()
			if !tt.Focused("项目说明与法律条款") {
				t.Fatal("footer destination")
			}
			a.panel = "chat"
			tt.Frame()
			a.panel = "help"
			tt.Frame()
			if a.helpQuery != "" || len(a.help.open) != 0 || a.draft != "保留帮助草稿" {
				t.Fatal("reopen did not reset help only")
			}
		})
	}
}

func TestLatestReadingVisibilityPreservesSession(t *testing.T) {
	for _, bottom := range []bool{false, true} {
		for _, tray := range []bool{false, true} {
			t.Run(fmt.Sprintf("bottom=%t/tray=%t", bottom, tray), func(t *testing.T) {
				a := readingFixture()
				a.window = &backgroundWindow{}
				a.background.tray = &fakeTray{}
				tt := ui.NewTester(a.view, 760, 640)
				tt.SetPreferences(ui.Preferences{ReduceMotion: true})
				if !bottom {
					a.list.ScrollTo(30, ui.Start)
				}
				tt.Frame()
				tt.Frame()
				tt.Advance(250 * time.Millisecond)
				before := a.reading.scroll.Y
				arrival := func(id int64) {
					a.receive(serverEvent{Name: "雪", User: serverUser{ID: "yuki", Name: "雪"}, Message: fmt.Sprint("新消息", id), Timestamp: id})
				}
				arrival(1000)
				tt.Frame()
				if tray {
					if !a.hideToBackground() {
						t.Fatal("tray hide")
					}
				} else {
					a.setWindowAway(true)
				}
				saved := a.savedReading()
				arrival(1001)
				arrival(1002)
				a.setWindowAway(true) // repeated hide must not restart reading
				a.background.hidden = false
				a.setWindowAway(false)
				tt.Frame()
				tt.Frame()
				if bottom {
					if !a.list.AtEnd() || a.reading.unread != 0 {
						t.Fatal("lost bottom following")
					}
				} else {
					if math.Abs(float64(a.reading.scroll.Y-before)) > .5 || a.savedReading() != saved || a.reading.unread != 3 || a.reading.firstUnread != 1000 {
						t.Fatal("visibility reset session", before, a.reading.scroll.Y, a.savedReading(), saved, a.reading.unread)
					}
					click(t, tt, "3 条新消息")
					tt.Advance(50 * time.Millisecond)
					tt.Frame()
					tt.Frame()
					if a.highlightID != 1000 {
						t.Fatal("skipped first unread")
					}
				}
			})
		}
	}
}

func TestHelpInlineTypographyAndSelection(t *testing.T) {
	for _, size := range [][2]int{{375, 812}, {812, 375}, {1200, 780}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := newDesktop()
			a.panel = "help"
			tt := ui.NewTester(a.view, size[0], size[1])
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			var codeArticle string
			for _, ch := range helpContent.Sections {
				for _, e := range ch.Entries {
					if codeArticle == "" && strings.Contains(e.HTML, "<code>") {
						codeArticle = e.ID
					}
				}
			}
			a.revealHelp(codeArticle)
			tt.Frame()
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("help-code-%d", size[0]))
			a.revealHelp("help-关于-nightcord")
			tt.Frame()
			tt.Frame()
			capturePrivateRound(t, tt, fmt.Sprintf("help-list-%d", size[0]))
		})
	}
	// The padding must take space in the paragraph, without changing copy text.
	a := newDesktop()
	nodes := helpNodes("<p>输入 <code>:joy:</code> 继续</p>")
	tt := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.theme)
		ui.RichText(c).Label("帮助代码段").FontSize(15).Selectable().FillWidth().Children(func() { a.helpInline(c, nodes[0]) })
	}, 360, 100)
	tt.ClickAt(10, 8)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if tt.Clipboard() != "输入 :joy: 继续" {
		t.Fatal("code copy changed", tt.Clipboard())
	}
}

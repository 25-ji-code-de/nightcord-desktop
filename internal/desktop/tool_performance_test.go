package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"math/rand/v2"
	"strings"
	"testing"
)

// Long, unrelated messages in the same minute exercise fuzzy comparisons,
// while close copies exercise the successful path. Both occur in real history
// pages and were missing from the short-message arrival benchmarks.
func BenchmarkFoldLongHistory(b *testing.B) {
	for _, workload := range []string{"unrelated", "similar", "rich-repeated"} {
		b.Run(workload, func(b *testing.B) {
			a := newDesktop()
			defer a.shutdown()
			rng := rand.New(rand.NewPCG(51, 1))
			rows := make([]message, 256)
			base := strings.Repeat("今晚一起完成新的作品并讨论旋律和编曲的细节", 20)
			for i := range rows {
				body := base + fmt.Sprint(i)
				switch workload {
				case "unrelated":
					var text strings.Builder
					for j := 0; j < 512; j++ {
						text.WriteByte(byte('a' + rng.IntN(26)))
					}
					body = text.String()
				case "rich-repeated":
					body = "<$SEKAI:format:style=bold:" + base + ">"
				}
				rows[i] = message{id: 1000000 + i, body: body, author: member{id: fmt.Sprint(i % 4)}}
			}
			b.ResetTimer()
			for b.Loop() {
				a.folds.signature = 0
				a.prepareFolds("public:benchmark", rows)
			}
		})
	}
}

func BenchmarkToolHistoryFrame(b *testing.B) {
	for _, panel := range []string{"search", "inbox"} {
		b.Run(panel, func(b *testing.B) {
			a := toolPageFixture(2000)
			defer a.closeAccountFeatures()
			a.panel = panel
			a.searchQuery = "作品"
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			b.ResetTimer()
			for b.Loop() {
				tt.Frame()
			}
		})
	}
}

func TestToolFrameRefreshAndIsolation(t *testing.T) {
	a := toolPageFixture(3)
	defer a.closeAccountFeatures()
	a.panel = "inbox"
	tt := ui.NewTester(a.view, 1200, 640)
	if a.messageFrame != nil {
		t.Fatal("frame retained history")
	}
	if resultCount(tt) != 3 {
		t.Fatal("initial inbox")
	}
	// Same slice and message count: edit body and remove the stored binding.
	a.messages[2].body = "没有提及"
	a.messages[2].mentions = nil
	tt.Frame()
	if resultCount(tt) != 2 {
		t.Fatal("message edit was not reflected")
	}
	a.messages[1].body = "@Kite 不应匹配"
	a.messages[1].mentions = nil
	tt.Frame()
	if resultCount(tt) != 1 {
		t.Fatal("mention boundary")
	}
	a.members[0].id = "new-self"
	a.members[0].name = "新身份"
	tt.Frame()
	if resultCount(tt) != 0 {
		t.Fatal("old identity retained")
	}
	a.messages[0].body = "@新身份 收到"
	a.messages[0].mentions = nil
	tt.Frame()
	if resultCount(tt) != 1 {
		t.Fatal("renamed identity not recognized")
	}
	a.readMessages[1] = true
	a.unreadOnly = true
	tt.Frame()
	if resultCount(tt) != 0 {
		t.Fatal("read changes not reflected")
	}

	m := mainManagedFixture()
	defer m.closeAccountFeatures()
	m.panel = "search"
	mt := ui.NewTester(m.view, 1200, 640)
	if m.messageFrame != nil {
		t.Fatal("private frame retained")
	}
	m.managedChat.messages[0].Text = "修订后的内容"
	m.searchQuery = "修订后的内容"
	mt.Frame()
	if resultCount(mt) != 1 || !mt.HasText("修订后的内容") {
		t.Fatal("private revision ignored")
	}
	m.managedChat.room.ID = "r_other"
	m.managedChat.messages = nil
	mt.Frame()
	if resultCount(mt) != 0 {
		t.Fatal("history crossed room")
	}
	m.closeManagedChat()
	m.searchQuery = ""
	mt.Frame()
	if m.messageFrame != nil {
		t.Fatal("private history retained after return")
	}
}

func TestInboxKeepsMainRecentWindow(t *testing.T) {
	a := toolPageFixture(2010)
	defer a.closeAccountFeatures()
	a.panel = "inbox"
	// Duplicate delivery must not displace another reminder from the window.
	a.messages = append(a.messages, a.messages[len(a.messages)-1])
	mentions := a.inboxMessages()
	if len(mentions) != 2000 || mentions[0].id != 11 || mentions[1999].id != 2010 {
		t.Fatal("recent window", len(mentions), mentions[0].id)
	}
	// The protocol deduplicates before rendering the keyed chat list.
	a.messages = a.messages[:len(a.messages)-1]
	tt := ui.NewTester(a.view, 1200, 780)
	if !tt.HasText("2000 条未读 · 2000 条提醒") {
		t.Fatal("inbox count did not use recent window")
	}
	click(t, tt, "全部标为已读")
	tt.Frame()
	if a.readMessages[10] || !a.readMessages[11] || !a.readMessages[2010] || a.unreadCount() != 0 {
		t.Fatal("mark-all escaped recent window")
	}
	a.unreadOnly = true
	tt.Frame()
	if resultCount(tt) != 0 {
		t.Fatal("old unread reminder entered filtered window")
	}
}

func BenchmarkFoldHistoryArrival(b *testing.B) {
	for _, count := range []int{2000, 10000} {
		for _, managed := range []bool{false, true} {
			for _, repeated := range []bool{false, true} {
				b.Run(fmt.Sprintf("rows=%d/managed=%t/repeated=%t", count, managed, repeated), func(b *testing.B) {
					a := newDesktop()
					defer a.shutdown()
					rows := make([]message, count)
					scope := "public:benchmark"
					if managed {
						scope = "managed:benchmark"
					}
					for i := range rows {
						body := fmt.Sprintf("今晚完成第 %d 段作品", i)
						if repeated {
							body = "今晚一起完成作品"
						}
						timestamp := int64(1795000000000 + i*1000)
						id := int(timestamp)
						if managed {
							id = i + 1
							a.managedChat.messages = append(a.managedChat.messages, managedMessage{dmMessage: dmMessage{Seq: int64(id), Timestamp: timestamp}})
						}
						rows[i] = message{id: id, body: body, author: member{id: fmt.Sprint(i % 4)}}
					}
					b.ResetTimer()
					for b.Loop() {
						a.folds.signature = 0
						a.prepareFolds(scope, rows)
					}
				})
			}
		}
	}

}

// Neither workload reaches the four-sender/eight-arrival threshold. Their
// recent-window accounting must not rescan the entire accumulated group.
func BenchmarkFoldInactiveHistory(b *testing.B) {
	for _, sparse := range []bool{false, true} {
		b.Run(fmt.Sprintf("sparse=%t", sparse), func(b *testing.B) {
			a := newDesktop()
			defer a.shutdown()
			rows := make([]message, 10000)
			for i := range rows {
				step, actor := 1, "one-sender"
				if sparse {
					step, actor = 10000, fmt.Sprint(i%4)
				}
				rows[i] = message{id: 1000000 + i*step, body: "一直发来的同一条消息", author: member{id: actor}}
			}
			b.ResetTimer()
			for b.Loop() {
				a.folds.signature = 0
				a.prepareFolds("public:benchmark", rows)
			}
		})
	}
}

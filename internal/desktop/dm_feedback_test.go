package desktop

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestDMMainFeedbackLongWrapAndDraft(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		for _, state := range []string{"status", "error", "long"} {
			t.Run(fmt.Sprintf("%s-%d", state, width), func(t *testing.T) {
				a := mainDMFixture()
				defer a.shutdown()
				a.dm.messages = append(a.dm.messages, dmMessage{Seq: 3, SenderID: a.pass.profile.ID, Timestamp: 1795910520000, Kind: "text", Text: "下一句，继续今晚的计划。"})
				if state == "status" {
					a.dm.status = "私信连接已中断，正在重新连接…"
				} else {
					a.dm.problem = "同步未完成，请稍后重试。"
				}
				if state == "long" {
					a.dm.problem = strings.Repeat("暂时无法连接，请保留草稿。", 12) + " https://example.invalid/" + strings.Repeat("retry", 16)
				}
				tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
				tt.Frame()
				tt.Move(float32(width-1), 639)
				label := "私信错误"
				if state == "status" {
					label = "私信连接状态"
				}
				r, ok := tt.Find(label)
				input, inputOK := tt.Find("私信输入框")
				if !ok || !inputOK || r.X < 0 || r.X+r.W > float32(width)+.5 || r.H < 39 || input.Y < r.Y+r.H || input.Y+input.H > 640 {
					t.Fatal("feedback escaped or obscured input", r, input)
				}
				if state != "status" {
					retry, retryOK := tt.Find("重试同步")
					if !retryOK || retry.Y < r.Y+r.H || retry.X+retry.W > float32(width) {
						t.Fatal("native retry unreachable", retry)
					}
				}
				capturePrivateRound(t, tt, fmt.Sprintf("dm-feedback-%s-%d", state, width))
				click(t, tt, "私信输入框")
				tt.Type("尚未发送的草稿")
				a.dm.problem = ""
				a.dm.status = ""
				tt.Frame()
				if a.dmDraft().Text != "尚未发送的草稿" || !tt.Focused("私信输入框") {
					t.Fatal("feedback change lost draft or focus", a.dmDraft().Text)
				}
			})
		}
	}
}

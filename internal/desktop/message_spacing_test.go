package desktop

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui"
	"os"
	"strings"
	"testing"
)

func TestMessageSpacingMainOracle(t *testing.T) {
	path := os.Getenv("NIGHTCORD_SPACING_FIXTURE")
	if path == "" {
		path = "testdata/message-spacing.json"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Reference, Pangu string
		Cases            []struct{ Input, Spacing, Formatted string }
	}
	if err = json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Reference != "main@b8d90c7" || fixture.Pangu != "7.2.0" {
		t.Fatal("wrong reference")
	}
	failures := 0
	for _, row := range fixture.Cases {
		if got := panguText(row.Input); got != row.Spacing {
			t.Errorf("spacing %q\ngot %q\nwant %q", row.Input, got, row.Spacing)
			failures++
		}
		if got := formatOutgoingMessage(row.Input); got != row.Formatted {
			t.Errorf("format %q\ngot %q\nwant %q", row.Input, got, row.Formatted)
			failures++
		}
		if failures >= 25 {
			t.Fatal("stopping after first mismatches")
		}
	}
}

func TestPublicSendSpacingBudgetAndSyntax(t *testing.T) {
	a := newDesktop()
	a.messages = nil
	input := "今天25時检查mix版本，**版本v2**和`x+=1`保持原样。"
	if !a.send(input) || a.messages[0].body != formatOutgoingMessage(input) {
		t.Fatal("public send not formatted")
	}
	a.draft = strings.Repeat("中A", 100)
	if a.send(a.draft) || len(a.messages) != 1 || a.draft == "" || !strings.Contains(a.connectionError, "格式化后") {
		t.Fatal("expanded body lost draft or bypassed budget")
	}
	a.roomName = roleplayRoom
	a.panel = "chat"
	a.selectRole("K")
	a.draft = strings.Repeat("中A", 63)
	if a.send(a.draft) || a.draft == "" || !strings.Contains(a.connectionError, "角色前缀") {
		t.Fatal("formatted role budget")
	}
	a.draft = strings.Repeat("中A", 62)
	if !a.send(a.draft) || a.messages[len(a.messages)-1].role != "K" {
		t.Fatal("valid role message")
	}
	// Main's AI path bypasses both formatting and role encoding.
	input = "/nako 今天25時检查mix版本"
	if !a.send(input) {
		t.Fatal("AI send")
	}
	last := a.messages[len(a.messages)-1]
	if last.body != input || last.role != "" {
		t.Fatal("AI text changed", last.body, last.role)
	}
	for _, input := range []string{"<$SEKAI:Code:lang=go>\n中文ABC\n<&SEKAI>", "中文[STAMP_0806]中文", "中文___SEKAI_0__**版本v2**中文"} {
		want := formatOutgoingMessage(input)
		if !a.send(input) || a.messages[len(a.messages)-1].body != want {
			t.Fatal("syntax protection", input)
		}
	}
}

func TestPrivateSendBypassesPublicSpacing(t *testing.T) {
	a := mainManagedFixture()
	defer a.closeAccountFeatures()
	input := "今天25時检查mix版本 [STAMP_0806]"
	a.managedDraft().Text = input
	a.sendManagedChat()
	select {
	case request := <-a.managedChat.conn.commands:
		if request["text"] != input {
			t.Fatal("managed changed text", request)
		}
	default:
		t.Fatal("managed send missing")
	}
	// Private composer prepares an immutable payload without public commands.
	draft := &dmDraft{Text: input}
	a.preparePrivateDraft(draft)
	if draft.payload()["text"] != input {
		t.Fatal("private payload formatted", draft)
	}
}

func TestMessageSpacingScreenshots(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := newDesktop()
			a.messages = nil
			a.classicMembers = true
			a.applyAppearance()
			inputs := []string{"今天25時开始检查mix版本。", "中文**版本v2**、`x+=1`和<$SEKAI:Format:color=A78BFA:标题v3>。", "访问src/index.js，核对A+B和GPT-4模型。"}
			for i, input := range inputs {
				if !a.send(input) {
					t.Fatal("fixture send")
				}
				a.messages[i].date = "2026-11-28"
				a.messages[i].when = fmt.Sprintf("15:%02d:00", 30+i)
			}
			tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			capturePrivateRound(t, tt, fmt.Sprintf("message-spacing-%d", width))
		})
	}
}

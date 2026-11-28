package desktop

import (
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// main@336554a renders system notices in chat without persisting them or
// advancing history cursors. Keep their IDs separate from AI preview IDs.
func (a *desktop) systemNotice(text string) {
	if a.devFeatures {
		a.addActivity(text, "system", "")
		return
	}
	a.systemSequence++
	now := time.Now()
	color := ui.Hex("#9A559B")
	if strings.HasPrefix(text, "警告:") {
		color = ui.Hex("#DD3135")
	}
	a.messages = append(a.messages, message{system: true, id: -1000000000 - a.systemSequence,
		author: member{id: "system", name: "系统", initial: "!", color: color}, body: text,
		date: now.Format("2006-01-02"), when: now.Format("15:04:05")})
	if readingNearBottom(&a.list, &a.reading) {
		a.list.ScrollToEnd()
	}
}

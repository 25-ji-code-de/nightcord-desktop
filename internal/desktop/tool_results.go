package desktop

import "github.com/egoist/mygo/ui"

const toolPageSize = 50

type toolResultsKey struct {
	panel, scope string
	search       [4]string
	unread       bool
	kind         string
}
type toolResultsState struct {
	key       toolResultsKey
	limit     int
	focusID   int
	focusedID int
	focused   ui.Handle
	scroll    ui.ScrollState
}

// Pages belong to the current destination, room, identity and filter values.
// Incoming messages and read-state updates keep the expanded result window.
func (a *desktop) syncToolResults() {
	if a.panel != "chat" {
		a.toolJumpFocusID = 0
	}
	key := toolResultsKey{panel: a.panel, scope: a.alertScopeFor("chat", a.roomName)}
	switch a.panel {
	case "search":
		key.search = [4]string{a.searchQuery, a.searchSender, a.searchFrom, a.searchTo}
	case "inbox":
		key.unread, key.kind = a.unreadOnly, a.inboxKind
	default:
		a.toolResults = toolResultsState{}
		a.inboxFocusPending = false
		return
	}
	if a.toolResults.key != key {
		a.toolResults = toolResultsState{key: key, limit: toolPageSize}
		a.inboxFocusPending = false
	}
}

// Results are stored oldest first, like the public-room history. Only mount
// the latest page window; loading more never fetches or changes chat history.
func (a *desktop) renderToolResults(c *ui.Context, results []message, inbox bool, empty string) {
	limit := max(toolPageSize, a.toolResults.limit)
	start := max(0, len(results)-limit)
	if a.toolResults.focused.Focused(c) && !a.inboxFocusPending && a.toolResults.focusID == 0 {
		present := false
		for _, m := range results[start:] {
			if m.id == a.toolResults.focusedID {
				present = true
				break
			}
		}
		if !present {
			if len(results) > 0 {
				a.toolResults.focusID = results[start].id
			} else if inbox {
				a.inboxFilterHandle.Focus(c)
			} else {
				a.searchInput.Focus(c)
			}
		}
	}
	if len(results) == 0 {
		if a.inboxFocusPending {
			a.inboxFilterHandle.Focus(c)
			a.inboxFocusPending = false
		}
		a.toolResults.focusID = 0
		a.toolEmpty(c, empty)
		return
	}
	if a.toolResults.focusID != 0 {
		found := false
		for _, m := range results[start:] {
			if m.id == a.toolResults.focusID {
				found = true
				break
			}
		}
		if !found {
			a.toolResults.focusID = results[len(results)-1].id
		}
	}
	for i := len(results) - 1; i >= start; i-- {
		a.resultCard(c, results[i], inbox)
	}
	if start > 0 {
		a.toolButton(c, "加载更多").Label("加载更多消息").AlignSelf(ui.Start).Margin(16, 0, 0, 0).OnClick(func() {
			a.toolResults.limit = limit + toolPageSize
			a.toolResults.focusID = results[start-1].id
		})
	}
}

func (a *desktop) trackToolResultFocus(e ui.Element, id int) {
	if e.Focused() {
		e.Bind(&a.toolResults.focused)
		a.toolResults.focusedID = id
	}
}

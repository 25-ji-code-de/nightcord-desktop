package desktop

import (
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	"math/rand/v2"
	"sort"
	"time"
)

type publicHistoryState struct {
	available, loading, moreBefore, moreAfter, truncated, armed bool
	before                                                      int64
	request, problem                                            string
	buffer                                                      []serverEvent
}

func (n *chatClient) reconnectWait() time.Duration {
	n.mu.Lock()
	defer n.mu.Unlock()
	delay := min(120*time.Second, n.retryDelay*time.Duration(1<<min(n.retryAttempt, 20)))
	n.retryAttempt++
	return max(time.Duration(float64(delay)*(.75+rand.Float64()*.25)), time.Until(n.retryNotBefore))
}
func (n *chatClient) history(ctx context.Context, id string, before bool, cursor int64) (serverEvent, error) {
	reply := make(chan serverEvent, 1)
	n.mu.Lock()
	conn := n.conn
	if conn == nil || !n.ready {
		n.mu.Unlock()
		return serverEvent{}, errors.New("连接尚未恢复，请稍后重试。")
	}
	n.requests[id] = reply
	n.mu.Unlock()
	defer func() { n.mu.Lock(); delete(n.requests, id); n.mu.Unlock() }()
	frame := map[string]any{"type": "room:history", "requestId": id}
	direction := "after"
	if before {
		direction = "before"
	}
	frame[direction] = cursor
	if err := n.write(conn, frame); err != nil {
		return serverEvent{}, err
	}
	select {
	case <-ctx.Done():
		return serverEvent{}, ctx.Err()
	case e := <-reply:
		if e.Error != "" || e.Code != "" {
			return e, errors.New("历史消息加载失败，请重试。")
		}
		return e, nil
	}
}
func (a *desktop) requestPublicHistory(before bool) {
	h := &a.publicHistory
	if a.client == nil || h.loading || !h.available || before && (!h.moreBefore || h.moreAfter) {
		return
	}
	client := a.client
	id := randomToken()
	h.loading = true
	h.request = id
	h.problem = ""
	client.mu.Lock()
	cursor := client.historyCursor
	client.mu.Unlock()
	if before {
		cursor = h.before
	}
	go func() {
		ctx, cancel := context.WithTimeout(client.ctx, 10*time.Second)
		defer cancel()
		timer := time.NewTimer(150 * time.Millisecond)
		defer timer.Stop()
		var e serverEvent
		var err error
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-timer.C:
			e, err = client.history(ctx, id, before, cursor)
		}
		a.post(func() {
			if a.client != client || a.publicHistory.request != id {
				return
			}
			h := &a.publicHistory
			h.loading = false
			h.request = ""
			if err != nil {
				h.problem = err.Error()
				return
			}
			if !before && e.More && (len(e.Messages) == 0 || e.Messages[len(e.Messages)-1].Timestamp <= cursor) {
				h.problem = "历史消息同步未取得进展，请重试。"
				return
			}
			a.acceptPublicHistory(e)
			if h.moreAfter {
				a.requestPublicHistory(false)
			}
		})
	}()
}
func (a *desktop) acceptPublicHistory(e serverEvent) {
	h := &a.publicHistory
	if e.Error != "" || e.Code != "" {
		h.problem = "历史消息加载失败，请重试。"
		return
	}
	h.available = true
	h.problem = ""
	h.truncated = h.truncated || e.Truncated
	if len(e.Messages) > 0 && (h.before == 0 || e.Direction == "before") {
		h.before = e.Messages[0].Timestamp
	}
	h.moreBefore = h.before > e.OldestTimestamp && e.OldestTimestamp > 0
	if e.Direction != "before" {
		h.moreAfter = e.More
	}
	rows := e.Messages
	if !h.moreAfter && len(h.buffer) > 0 {
		rows = append(append([]serverEvent{}, rows...), h.buffer...)
		h.buffer = nil
	}
	// Ordinary 100-row pages are anchored directly by MyGo's keyed list.
	// Capture a fallback for a batch of many pages before the next frame;
	// MyGo bounds its nearby-key lookup, so a very large shift needs a jump.
	anchor := readingBookmark{}
	first, _ := a.list.Visible()
	if !a.list.AtEnd() && a.reading.pending.ID == 0 {
		for _, m := range a.messages {
			row, ok := a.reading.rows[m.id]
			if ok && !m.system && row.H > 0 && row.Y+row.H > a.reading.bounds.Y && row.Y < a.reading.bounds.Y+a.reading.bounds.H {
				anchor = readingBookmark{ID: m.id, Offset: row.Y - a.reading.bounds.Y}
				break
			}
		}
	}
	seen := map[int]bool{}
	for _, m := range a.messages {
		seen[m.id] = true
	}
	added := false
	for _, e := range rows {
		if e.Timestamp <= 0 || seen[int(e.Timestamp)] || e.Name == "系统" || e.User.Name == "系统" {
			continue
		}
		seen[int(e.Timestamp)] = true
		added = true
		user := e.User
		if user.Name == "" {
			user.Name = e.Name
		}
		author, body, sender, role := a.decodePublicMessage(user, e.Message)
		when := time.UnixMilli(e.Timestamp)
		ids, all := a.messageMentions(e.Message)
		a.messages = append(a.messages, message{id: int(e.Timestamp), author: author, body: body, sender: sender, role: role, when: when.Format("15:04:05"), date: when.Format("2006-01-02"), mentions: ids, everyone: all})
		if a.client != nil {
			a.client.mu.Lock()
			a.client.historyCursor = max(a.client.historyCursor, e.Timestamp)
			a.client.mu.Unlock()
		}
	}
	if !added {
		return
	}
	sort.SliceStable(a.messages, func(i, j int) bool { return a.messages[i].id < a.messages[j].id })
	// History is silent: explicit reading navigation would steal the
	// composer's focus/selection and highlight a message on every page.
	if validReadingBookmark(a.reading.pending) {
		// Several buffered pages can arrive before the next layout. Resolve
		// the pending row again after sorting rather than keeping its old index.
		if index := a.readingIndex(a.reading.pending.ID); index >= 0 {
			a.list.ScrollTo(index, ui.Start)
		}
	} else if validReadingBookmark(anchor) {
		if index := a.readingIndex(anchor.ID); index-first > 500 {
			a.list.ScrollTo(index, ui.Start)
			a.reading.pending, a.reading.pendingAt = anchor, time.Time{}
		}
	}
	a.persist()
}
func (a *desktop) publicHistoryControls(c *ui.Context) {
	h := &a.publicHistory
	if !h.available || !h.moreBefore && !h.moreAfter && !h.truncated && h.problem == "" {
		return
	}
	// moreAfter retains the catch-up direction after failure. Like main, an
	// error stops the busy state and leaves the retry action available.
	syncing := h.moreAfter && h.problem == ""
	ui.Row(c.Key("public-history")).Label("公共历史消息").Busy(h.loading || syncing).FillWidth().Justify(ui.Center).AlignItems(ui.Center).Wrap().Padding(4, 12).Gap(12).Children(func() {
		label := "加载更早消息"
		if h.loading {
			label = "正在加载…"
		}
		if h.problem != "" {
			label = "重试加载"
		}
		if h.moreBefore || h.problem != "" {
			ui.Button(c, label).MinHeight(44).Background(ui.Transparent).Border(0, ui.Transparent).FontSize(13).TextColor(a.theme.TextMuted).Disabled(h.loading || syncing).OnClick(func() { a.requestPublicHistory(!h.moreAfter) })
		}
		status := h.problem
		if status == "" && h.moreAfter {
			status = "正在补齐消息…"
		}
		if status == "" && h.truncated {
			status = "部分更早消息已超出服务器保留范围。"
		}
		if status != "" {
			ui.Text(c, status).Role(ui.RoleStatus).FontSize(12).TextColor(a.theme.TextMuted)
		}
	})
	if a.reading.scroll.Y > 160 {
		h.armed = true
	}
	if h.armed && a.reading.scroll.Y < 80 && !h.loading && h.problem == "" {
		h.armed = false
		a.requestPublicHistory(true)
	}
}

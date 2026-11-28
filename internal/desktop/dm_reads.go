package desktop

import (
	"context"
	"errors"
	"github.com/egoist/mygo/ui"
	"time"
)

// One target and one HTTP request per conversation. Observations raise the
// target; they do not restart the 350ms timer or launch parallel read requests.
type dmRead struct {
	target, sent int64
	due          time.Time
	job          *dmJob
}

func (a *desktop) cancelDMReads() {
	for _, r := range a.dm.reads {
		if r.job != nil {
			r.job.cancel()
		}
	}
}
func (a *desktop) observeDMRead() {
	d := &a.dm
	if a.devFeatures || d.auth == nil || d.auth != a.pass || !d.ready || d.mode == "off" || !d.historyLoaded || !d.syncInitialized || !a.viewingMessages("dm") {
		return
	}
	cv := a.dmSelected()
	if cv == nil || cv.Hidden || cv.Unread <= 0 || len(d.messages) == 0 {
		return
	}
	seq := d.messages[len(d.messages)-1].Seq
	if seq > d.syncedSeq || seq <= cv.ReadSeq {
		return
	}
	if d.reads == nil {
		d.reads = map[string]*dmRead{}
	}
	r := d.reads[cv.ID]
	if r == nil {
		r = &dmRead{due: time.Now().Add(350 * time.Millisecond)}
		d.reads[cv.ID] = r
	}
	r.target = max(r.target, seq)
}
func (a *desktop) flushDMReads() {
	if a.devFeatures {
		return
	}
	for id, r := range a.dm.reads {
		r.due = time.Time{}
		a.startDMRead(id, r)
	}
}
func (a *desktop) startDMRead(id string, r *dmRead) {
	d := &a.dm
	cv := a.dmConversation(id)
	if cv == nil || cv.Hidden || r.target <= cv.ReadSeq || cv.Unread <= 0 {
		if r.job != nil {
			r.job.cancel()
		}
		delete(d.reads, id)
		return
	}
	if r.job != nil || d.auth == nil || d.auth != a.pass || !d.ready || d.mode == "off" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	job := &dmJob{cancel: cancel, result: make(chan dmResult, 1), kind: "read", id: id}
	r.job = job
	r.sent = r.target
	auth, origin, seq := d.auth, d.origin, r.sent
	go func() {
		response, err := dmRequest(ctx, auth, origin, "POST", dmPath(id, "/read"), map[string]int64{"seq": seq})
		job.result <- dmResult{response: response, err: err}
	}()
}

func (a *desktop) finishDMRead(id string, r *dmRead, result dmResult) bool {
	r.job.cancel()
	r.job = nil
	if result.err == nil {
		cv := result.response.Conversation
		if cv == nil || cv.ID != id || cv.ReadSeq < r.sent {
			result.err = errors.New("已读状态未确认")
		}
	}
	if result.err != nil {
		if errors.Is(result.err, errLoginExpired) {
			a.receive(serverEvent{Type: "auth-error", Error: result.err.Error()})
			return false
		}
		r.due = time.Now().Add(2 * time.Second)
		return true
	}
	a.dmChanged(*result.response.Conversation, result.response.Revision, true)
	if r.target <= r.sent {
		delete(a.dm.reads, id)
	} else {
		r.due = time.Time{}
	}
	return true
}
func (a *desktop) pollDMReads(c *ui.Context) bool {
	d := &a.dm
	visible := a.viewingMessages("dm")
	a.observeDMRead()
	if d.readVisible && (!visible || d.readConversation != d.selected) {
		a.flushDMReads()
	}
	d.readVisible, d.readConversation = visible, d.selected
	for id, r := range d.reads {
		if cv := a.dmConversation(id); cv == nil || cv.Hidden {
			if r.job != nil {
				r.job.cancel()
			}
			delete(d.reads, id)
			continue
		}
		if r.job != nil {
			select {
			case result := <-r.job.result:
				if !a.finishDMRead(id, r, result) {
					return false
				}
				if d.reads[id] != r {
					continue
				}
			default:
			}
		}
		if r.job == nil && !time.Now().Before(r.due) {
			a.startDMRead(id, r)
		}
	}
	return true
}

// Window close gets a short bounded opportunity to submit already observed
// positions. Logout/account replacement instead cancels without transferring
// private state to the next identity.
func (a *desktop) drainDMReads() {
	if a.devFeatures || len(a.dm.reads) == 0 {
		return
	}
	a.flushDMReads()
	deadline := time.NewTimer(750 * time.Millisecond)
	defer deadline.Stop()
	for id, r := range a.dm.reads {
		for a.dm.reads[id] == r && r.job != nil {
			select {
			case result := <-r.job.result:
				if !a.finishDMRead(id, r, result) {
					return
				}
				if a.dm.reads[id] == r && r.due.IsZero() {
					a.startDMRead(id, r)
				}
			case <-deadline.C:
				return
			}
		}
	}
}

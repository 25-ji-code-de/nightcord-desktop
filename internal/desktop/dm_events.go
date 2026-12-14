package desktop

import (
	"errors"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *desktop) pollDM(c *ui.Context) {
	d := &a.dm
	if d.auth == nil {
		return
	}
	if d.expiresAt > 0 && time.Now().UnixMilli() >= d.expiresAt {
		a.receive(serverEvent{Type: "auth-error", Error: errLoginExpired.Error()})
		return
	}
	if d.auth != a.pass {
		a.closeDM()
		return
	}
	if !a.pollDMWatch() || !a.devFeatures && !a.pollDMSends() {
		return
	}
	if d.watch == nil && !d.retryAt.IsZero() && !time.Now().Before(d.retryAt) {
		a.reconnectDM()
	}
	if !a.pollDMJob() {
		return
	}
	a.scheduleDMRequests()
	if !a.devFeatures && !a.pollDMReads(c) {
		return
	}
	schedulePoll(c, 50*time.Millisecond)
}

func (a *desktop) pollDMWatch() bool {
	d := &a.dm
	if d.watch == nil {
		return true
	}
	for range 32 {
		select {
		case e := <-d.watch.events:
			if e.mode != "" {
				d.mode = e.mode
			}
			if e.err != nil {
				d.watch.cancel()
				d.watch = nil
				d.ready = false
				d.status = e.err.Error()
				if errors.Is(e.err, errLoginExpired) {
					a.receive(serverEvent{Type: "auth-error", Error: e.err.Error()})
					return false
				}
				if !e.terminal {
					d.retryAt = time.Now().Add(dmRetryDelay(d.retryAttempt))
					d.retryAttempt++
				}
				return true
			}
			if e.ready {
				d.ready = true
				d.expiresAt = e.expiresAt
				d.retryAttempt = 0
				d.mode = e.mode
				d.status = ""
				a.flushDMReads()
				if d.mode == "read-only" {
					d.status = "私信当前只读"
				}
			}
			if e.changed {
				if e.conversation != nil {
					a.dmChanged(*e.conversation, e.revision, e.silent || !d.ready)
				}
				d.dirty = true
			}
		default:
			return true
		}
	}
	return true
}

func (a *desktop) pollDMJob() bool {
	d := &a.dm
	if d.job == nil {
		return true
	}
	select {
	case r := <-d.job.result:
		job := d.job
		job.cancel()
		d.job = nil
		if r.err != nil {
			d.problem = r.err.Error()
			if job.kind == "locate" {
				d.jump.pageDone(d.messages, d.problem)
			}
			if errors.Is(r.err, errLoginExpired) {
				a.receive(serverEvent{Type: "auth-error", Error: r.err.Error()})
				return false
			}
			if job.kind == "read" {
				d.readAt = time.Now().Add(2 * time.Second)
			}
			if job.kind == "refresh" {
				d.dirty = true
				d.refreshAt = time.Now().Add(2 * time.Second)
			}
			return true
		}
		a.applyDMResult(job, r)
	default:
	}
	return true
}

func (a *desktop) applyDMResult(job *dmJob, r dmResult) {
	d := &a.dm
	if job.kind == "refresh" {
		for _, cv := range r.conversations {
			a.dmChanged(cv, cv.Revision, true)
		}
	}
	if cv := r.response.Conversation; cv != nil {
		a.dmChanged(*cv, r.response.Revision, true)
	}

	if cv := a.dmSelected(); cv != nil && cv.Hidden {
		a.clearAlertScope(a.alertScopeFor("dm", d.selected))
		d.messages = nil
		d.more = false
	}
	if job.kind == "accept" {
		d.filter = "all"
		d.focusDraft = a.panel == "dm"
	}
	if job.kind == "hide" && r.response.Conversation != nil {
		d.filter = "all"
		if r.response.Conversation.Hidden {
			d.filter = "hidden"
		}
	}
	if job.kind == "hide" && r.response.Conversation != nil && !r.response.Conversation.Hidden {
		a.selectDM(job.id)
		return
	}
	if job.kind == "create" && r.response.Conversation != nil {
		a.selectDM(r.response.Conversation.ID)
		return
	}
	if cv := a.dmSelected(); job.id == d.selected && cv != nil && !cv.Hidden {
		a.applyDMHistory(job, r.response)
	}
	if job.kind != "refresh" && job.kind != "older" && job.kind != "locate" {
		d.dirty = true
	}
}

func (a *desktop) applyDMHistory(job *dmJob, response dmResponse) {
	d := &a.dm
	if job.kind == "refresh" && d.historyLoaded {
		a.directMessageAlerts(response.Messages)
	}
	a.mergeDM(response.Messages)
	if !a.devFeatures && !d.syncInitialized && (job.kind == "history" || job.kind == "refresh") {
		// The initial page is authoritative, even when an own-send ACK arrived first.
		d.syncInitialized = true
		for _, m := range response.Messages {
			d.syncedSeq = max(d.syncedSeq, m.Seq)
		}
		a.advanceDMSync()
	}
	if response.Message != nil {
		a.mergeDM([]dmMessage{*response.Message})
		d.list.ScrollToEnd()
	}
	if job.kind == "history" || job.kind == "older" || job.kind == "locate" {
		d.historyLoaded = true
		d.more = response.More
	}
	if job.kind == "locate" {
		d.jump.pageDone(d.messages, "")
	}
	if job.kind == "refresh" && !response.More {
		d.historyLoaded = true
	}
	if job.kind == "refresh" && response.More {
		d.dirty = true
	}
}

func (a *desktop) scheduleDMRequests() {
	d := &a.dm
	if d.dirty && d.job == nil && d.ready && !time.Now().Before(d.refreshAt) {
		d.dirty = false
		a.dmDo("refresh", d.selected, "", nil)
	}
	if a.devFeatures && d.job == nil && !d.dirty && d.ready && d.historyLoaded && !a.privatePicker.open && a.viewingMessages("dm") && !time.Now().Before(d.readAt) {
		if cv := a.dmSelected(); cv != nil && !cv.Hidden && cv.Unread > 0 && len(d.messages) > 0 {
			seq := d.messages[len(d.messages)-1].Seq
			if seq > cv.ReadSeq {
				d.readAt = time.Now().Add(350 * time.Millisecond)
				a.dmDo("read", cv.ID, "/read", map[string]int64{"seq": seq})
			}
		}
	}
}

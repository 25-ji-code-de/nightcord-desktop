package desktop

import "time"

// DM and managed rooms wait for an auth reply, then renew a minute before
// expiry. Only the protocol loop touches the timer or the awaiting flag.
type chatLease struct {
	timer    *time.Timer
	awaiting bool
}

const chatAuthTimeout = 15 * time.Second

func newChatLease() *chatLease {
	return &chatLease{timer: time.NewTimer(chatAuthTimeout), awaiting: true}
}

func (l *chatLease) sent() {
	l.awaiting = true
	l.timer.Reset(chatAuthTimeout)
}

func (l *chatLease) ready(expiresAt int64) {
	l.awaiting = false
	l.reset(time.Until(time.UnixMilli(expiresAt).Add(-time.Minute)))
}

func (l *chatLease) reset(delay time.Duration) {
	if !l.timer.Stop() {
		select {
		case <-l.timer.C:
		default:
		}
	}
	l.timer.Reset(delay)
}

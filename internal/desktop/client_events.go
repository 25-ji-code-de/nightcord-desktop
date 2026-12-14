package desktop

import (
	"errors"
	"time"

	"golang.org/x/net/websocket"
)

var errChatAuthInvalid = errors.New("auth_invalid")

func (n *chatClient) readEvents(conn *websocket.Conn) error {
	for {
		var event serverEvent
		if err := websocket.JSON.Receive(conn, &event); err != nil {
			return err
		}
		if event.Code == "auth_invalid" {
			return errChatAuthInvalid
		}
		if event.Type == "session" && event.User.Authenticated && n.acceptToken != nil {
			n.acceptToken()
		}
		if event.Code == "rate_limited" {
			n.noteRateLimit(event)
		}
		if event.Ready {
			conn.SetReadDeadline(time.Time{})
			n.mu.Lock()
			n.ready = true
			n.retryAttempt = 0
			n.mu.Unlock()
		}
		if event.RequestID != "" {
			n.deliverReply(event)
			continue
		}
		n.emit(event)
	}
}

func retryDeadline(seconds float64) time.Time {
	return time.Now().Add(time.Duration(min(3600.0, max(0.0, seconds)) * float64(time.Second)))
}

func (n *chatClient) noteRateLimit(event serverEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if !n.ready || event.ReconnectAfter > 0 {
		seconds := event.ReconnectAfter
		if seconds <= 0 {
			seconds = event.RetryAfter
		}
		n.retryNotBefore = retryDeadline(seconds)
	}
}

func (n *chatClient) deliverReply(event serverEvent) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if pending := n.requests[event.RequestID]; pending != nil {
		pending <- event
		delete(n.requests, event.RequestID)
	}
}

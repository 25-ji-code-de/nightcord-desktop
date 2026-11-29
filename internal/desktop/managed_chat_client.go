package desktop

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/net/websocket"
)

type managedMessage struct {
	Repeated bool `json:"repeated"`
	dmMessage
	Sender roomProfile `json:"sender"`
}
type managedFrame struct {
	RetryAfter    int              `json:"retryAfter"`
	Cursor        string           `json:"cursor"`
	Visibility    string           `json:"visibility"`
	UserID        string           `json:"userId"`
	Members       []managedMember  `json:"members"`
	Silent        bool             `json:"silent"`
	Type          string           `json:"type"`
	RequestID     string           `json:"requestId"`
	Code          string           `json:"code"`
	Room          *managedRoom     `json:"room"`
	Role          string           `json:"role"`
	User          roomProfile      `json:"user"`
	AuthExpiresAt int64            `json:"authExpiresAt"`
	Messages      []managedMessage `json:"messages"`
	Message       *managedMessage  `json:"message"`
	More          bool             `json:"more"`
	LatestSeq     int64            `json:"latestSeq"`
	Online        []string         `json:"online"`
}
type managedEvent struct {
	frame    managedFrame
	err      error
	mode     string
	renewing bool
	initial  bool
}
type managedConnection struct {
	refresh  chan struct{}
	cancel   context.CancelFunc
	events   chan managedEvent
	commands chan map[string]any
	done     chan struct{}
}

var managedRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,80}$`)

func validManagedMessage(m managedMessage) bool {
	return m.Seq > 0 && m.Seq <= 9007199254740991 && strings.HasPrefix(m.SenderID, "sekai:") && m.SenderID == m.Sender.ID && managedRequestID.MatchString(m.ClientID) && (m.Kind == "text" || m.Kind == "sticker") && strings.TrimSpace(m.Text) != "" && len(utf16.Encode([]rune(m.Text))) <= 256
}
func connectManaged(s *passSession, origin, id string) *managedConnection {
	ctx, cancel := context.WithCancel(context.Background())
	w := &managedConnection{refresh: make(chan struct{}, 1), cancel: cancel, events: make(chan managedEvent, 64), commands: make(chan map[string]any, 4), done: make(chan struct{})}
	go func() { defer close(w.done); w.run(ctx, s, origin, id) }()
	return w
}
func (w *managedConnection) run(ctx context.Context, s *passSession, origin, id string) {
	emit := func(e managedEvent) {
		select {
		case w.events <- e:
		case <-ctx.Done():
		}
	}
	fail := func() {
		emit(managedEvent{err: errors.New("用户房连接已断开；重连读取历史后可沿用原编号重试")})
	}
	if s == nil || !managedRoomID.MatchString(id) {
		fail()
		return
	}
	config, err := roomsRequest(ctx, s, origin, "GET", "/api/rooms/config", nil)
	if err != nil {
		emit(managedEvent{err: err})
		return
	}
	if config.Mode != "on" && config.Mode != "read-only" {
		emit(managedEvent{err: &roomsError{Code: "rooms_disabled"}})
		return
	}
	cfg, err := websocket.NewConfig(strings.Replace(s.server, "http", "ws", 1)+managedPath(id, "/websocket"), origin)
	if err != nil {
		fail()
		return
	}
	dial, cancel := context.WithTimeout(ctx, 12*time.Second)
	ws, err := cfg.DialContext(dial)
	cancel()
	if err != nil {
		fail()
		return
	}
	defer ws.Close()
	stop := context.AfterFunc(ctx, func() { ws.Close() })
	defer stop()
	ws.MaxPayloadBytes = 1 << 20
	send := func(body map[string]any) error {
		_ = ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return websocket.JSON.Send(ws, body)
	}
	authID := ""
	authenticate := func() error {
		token, err := s.access(ctx)
		if err != nil {
			return err
		}
		authID = randomToken()
		return send(map[string]any{"type": "auth", "requestId": authID, "accessToken": token})
	}
	if err := authenticate(); err != nil {
		emit(managedEvent{err: err})
		return
	}
	frames := make(chan managedFrame, 16)
	readErr := make(chan error, 1)
	child, stopChild := context.WithCancel(ctx)
	done := make(chan struct{})
	defer func() { stopChild(); ws.Close(); <-done }()
	go func() {
		defer close(done)
		for {
			var f managedFrame
			if err := websocket.JSON.Receive(ws, &f); err != nil {
				select {
				case readErr <- err:
				case <-child.Done():
				}
				return
			}
			select {
			case frames <- f:
			case <-child.Done():
				return
			}
		}
	}()
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	awaiting, initial := true, true
	for {
		select {
		case <-ctx.Done():
			return
		case <-readErr:
			fail()
			return
		case <-w.refresh:
			if awaiting {
				continue
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(0)
		case <-timer.C:
			if awaiting {
				fail()
				return
			}
			emit(managedEvent{renewing: true})
			if err := authenticate(); err != nil {
				emit(managedEvent{err: err})
				return
			}
			awaiting = true
			timer.Reset(15 * time.Second)
		case cmd := <-w.commands:
			if awaiting {
				emit(managedEvent{frame: managedFrame{Type: "error", RequestID: cmd["requestId"].(string), Code: "auth_pending"}})
				continue
			}
			if send(cmd) != nil {
				fail()
				return
			}
		case f := <-frames:
			// Initial history is authoritative; broadcasts can race the auth reply.
			if initial && f.Type != "ready" && f.Type != "room:visibility-required" && f.Type != "error" {
				continue
			}
			if f.Room != nil && (f.Room.ID != id || !strings.HasPrefix(f.Room.OwnerID, "sekai:")) {
				fail()
				return
			}
			valid := true
			for _, m := range f.Messages {
				valid = valid && validManagedMessage(m) && m.Seq <= f.LatestSeq
			}
			if f.Message != nil {
				valid = valid && validManagedMessage(*f.Message)
			}
			if !valid {
				fail()
				return
			}
			switch f.Type {
			case "ready", "room:visibility-required":
				if (awaiting && f.RequestID != authID || !awaiting && f.RequestID != "") || f.User.ID != s.profile.ID || !f.User.Authenticated || f.Room == nil || (f.Role != "owner" && f.Role != "member") || (f.Role == "owner" && f.Room.OwnerID != s.profile.ID) || f.AuthExpiresAt <= time.Now().Add(time.Minute).UnixMilli() {
					fail()
					return
				}
				awaiting = false
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(time.Until(time.UnixMilli(f.AuthExpiresAt).Add(-time.Minute)))
				emit(managedEvent{frame: f, mode: config.Mode, initial: initial})
				initial = false
			case "error":
				emit(managedEvent{frame: f})
				if f.RequestID == authID || f.Code == "login_required" || f.Code == "not_found" || f.Code == "rooms_disabled" {
					emit(managedEvent{err: &roomsError{Code: f.Code}})
					return
				}
			case "message", "ack":
				if f.Message == nil || (f.Type == "ack" && f.Message.SenderID != s.profile.ID) {
					fail()
					return
				}
				emit(managedEvent{frame: f})
			case "room:visibility":
				if f.UserID != s.profile.ID || !validVisibility(f.Visibility) {
					fail()
					return
				}
				emit(managedEvent{frame: f})
			case "history", "presence", "changed":
				emit(managedEvent{frame: f})
			}
		}
	}
}

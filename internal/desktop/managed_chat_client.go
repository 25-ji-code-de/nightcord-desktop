package desktop

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/chatstream"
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
var errManagedDisconnected = errors.New("用户房连接已断开；重连读取历史后可沿用原编号重试")

func validManagedMessage(m managedMessage) bool {
	return m.Seq > 0 && m.Seq <= 9007199254740991 && strings.HasPrefix(m.SenderID, "sekai:") && m.SenderID == m.Sender.ID && managedRequestID.MatchString(m.ClientID) && (m.Kind == "text" || m.Kind == "sticker") && strings.TrimSpace(m.Text) != "" && utf16Length(m.Text) <= 256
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
		emit(managedEvent{err: errManagedDisconnected})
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
	stream, err := chatstream.Dial[managedFrame](ctx, s.server, managedPath(id, "/websocket"), origin)
	if err != nil {
		fail()
		return
	}
	defer stream.Close()
	w.serve(ctx, stream, s, id, config.Mode, emit)
}

func (frame managedFrame) validForRoom(id string) bool {
	if frame.Room != nil && (frame.Room.ID != id || !strings.HasPrefix(frame.Room.OwnerID, "sekai:")) {
		return false
	}
	for _, message := range frame.Messages {
		if !validManagedMessage(message) || message.Seq > frame.LatestSeq {
			return false
		}
	}
	return frame.Message == nil || validManagedMessage(*frame.Message)
}

func (frame managedFrame) validReady(userID, authID string, awaiting bool) bool {
	if !awaiting {
		authID = ""
	}
	if frame.RequestID != authID || frame.User.ID != userID || !frame.User.Authenticated || frame.Room == nil {
		return false
	}
	validRole := frame.Role == "member" || frame.Role == "owner" && frame.Room.OwnerID == userID
	return validRole && frame.AuthExpiresAt > time.Now().Add(time.Minute).UnixMilli()
}

func (w *managedConnection) serve(ctx context.Context, stream *chatstream.Stream[managedFrame], s *passSession, id, mode string, emit func(managedEvent)) {
	fail := func() { emit(managedEvent{err: errManagedDisconnected}) }
	authID := ""
	authenticate := func() error {
		token, err := s.access(ctx)
		if err != nil {
			return err
		}
		authID = randomToken()
		return stream.Send(map[string]any{"type": "auth", "requestId": authID, "accessToken": token})
	}
	if err := authenticate(); err != nil {
		emit(managedEvent{err: err})
		return
	}
	frames, readErr := stream.Read()
	lease := newChatLease()
	defer lease.timer.Stop()
	state := managedHandshake{room: id, userID: s.profile.ID, mode: mode, initial: true}
	for {
		select {
		case <-ctx.Done():
			return
		case <-readErr:
			fail()
			return
		case <-w.refresh:
			if lease.awaiting {
				continue
			}
			lease.reset(0)
		case <-lease.timer.C:
			if lease.awaiting {
				fail()
				return
			}
			emit(managedEvent{renewing: true})
			if err := authenticate(); err != nil {
				emit(managedEvent{err: err})
				return
			}
			lease.sent()
		case cmd := <-w.commands:
			if lease.awaiting {
				emit(managedEvent{frame: managedFrame{Type: "error", RequestID: cmd["requestId"].(string), Code: "auth_pending"}})
				continue
			}
			if stream.Send(cmd) != nil {
				fail()
				return
			}
		case f := <-frames:
			if !state.receive(f, authID, lease, emit) {
				return
			}
		}
	}
}

type managedHandshake struct {
	room, userID, mode string
	initial            bool
}

func (state *managedHandshake) receive(f managedFrame, authID string, lease *chatLease, emit func(managedEvent)) bool {
	fail := func() bool { emit(managedEvent{err: errManagedDisconnected}); return false }
	// Initial history is authoritative; broadcasts can race the auth reply.
	if state.initial && f.Type != "ready" && f.Type != "room:visibility-required" && f.Type != "error" {
		return true
	}
	if !f.validForRoom(state.room) {
		return fail()
	}
	switch f.Type {
	case "ready", "room:visibility-required":
		if !f.validReady(state.userID, authID, lease.awaiting) {
			return fail()
		}
		lease.ready(f.AuthExpiresAt)
		emit(managedEvent{frame: f, mode: state.mode, initial: state.initial})
		state.initial = false
	case "error":
		emit(managedEvent{frame: f})
		if f.RequestID == authID || f.Code == "login_required" || f.Code == "not_found" || f.Code == "rooms_disabled" {
			emit(managedEvent{err: &roomsError{Code: f.Code}})
			return false
		}
	case "message", "ack":
		if f.Message == nil || (f.Type == "ack" && f.Message.SenderID != state.userID) {
			return fail()
		}
		emit(managedEvent{frame: f})
	case "room:visibility":
		if f.UserID != state.userID || !validVisibility(f.Visibility) {
			return fail()
		}
		emit(managedEvent{frame: f})
	case "history", "presence", "changed":
		emit(managedEvent{frame: f})
	}
	return true
}

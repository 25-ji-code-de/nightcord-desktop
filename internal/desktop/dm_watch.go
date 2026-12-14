package desktop

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/chatstream"
)

type dmNotice struct {
	conversation     *dmConversation
	revision         int64
	expiresAt        int64
	silent, terminal bool
	err              error
	changed          bool
	ready            bool
	mode             string
}
type dmWatch struct {
	cancel context.CancelFunc
	events chan dmNotice
	done   chan struct{}
}

func watchDM(session *passSession, origin string) *dmWatch {
	ctx, cancel := context.WithCancel(context.Background())
	w := &dmWatch{cancel: cancel, events: make(chan dmNotice, 32), done: make(chan struct{})}
	go func() { defer close(w.done); w.run(ctx, session, origin) }()
	return w
}
func (w *dmWatch) run(ctx context.Context, s *passSession, origin string) {
	emit := func(n dmNotice) {
		select {
		case w.events <- n:
		case <-ctx.Done():
		}
	}
	fail := func() { emit(dmNotice{err: errDMDisconnected}) }
	config, err := dmRequest(ctx, s, origin, "GET", "/api/dm/config", nil)
	if err != nil {
		emit(dmNotice{err: err, terminal: errors.Is(err, errLoginExpired)})
		return
	}
	if config.Mode == "off" || config.Mode == "" && !config.Enabled {
		emit(dmNotice{mode: "off", err: dmError("dm_disabled"), terminal: true})
		return
	}
	path := "/api/dm/events?account=" + url.QueryEscape(s.profile.ID)
	stream, err := chatstream.Dial[dmFrame](ctx, s.server, path, origin)
	if err != nil {
		fail()
		return
	}
	defer stream.Close()
	serveDM(ctx, stream, s, emit)
}

var errDMDisconnected = errors.New("私信连接中断，正在自动重连；发送结果请先核对历史")

type dmFrame struct {
	Silent       bool            `json:"silent"`
	Code         string          `json:"code"`
	Type         string          `json:"type"`
	User         roomProfile     `json:"user"`
	ExpiresAt    int64           `json:"expiresAt"`
	Revision     int64           `json:"revision"`
	Mode         string          `json:"mode"`
	Conversation *dmConversation `json:"conversation"`
}

func serveDM(ctx context.Context, stream *chatstream.Stream[dmFrame], s *passSession, emit func(dmNotice)) {
	fail := func() { emit(dmNotice{err: errDMDisconnected}) }
	authenticate := func() error {
		token, err := s.access(ctx)
		if err != nil {
			return err
		}
		return stream.Send(map[string]string{"type": "auth", "accessToken": token})
	}
	if err := authenticate(); err != nil {
		emit(dmNotice{err: err, terminal: errors.Is(err, errLoginExpired)})
		return
	}
	frames, readErr := stream.Read()
	lease := newChatLease()
	defer lease.timer.Stop()
	revision := int64(-1)
	for {
		select {
		case <-ctx.Done():
			return
		case <-readErr:
			fail()
			return
		case <-lease.timer.C:
			if lease.awaiting {
				fail()
				return
			}
			if err := authenticate(); err != nil {
				emit(dmNotice{err: err, terminal: errors.Is(err, errLoginExpired)})
				return
			}
			lease.sent()
		case f := <-frames:
			switch f.Type {
			case "dm:ready":
				if f.User.ID != s.profile.ID || !f.User.Authenticated || f.ExpiresAt <= time.Now().Add(time.Minute).UnixMilli() {
					fail()
					return
				}
				lease.ready(f.ExpiresAt)
				emit(dmNotice{ready: true, changed: true, mode: f.Mode, expiresAt: f.ExpiresAt})
				revision = max(revision, f.Revision)
			case "dm:changed":
				if f.Conversation == nil || !f.Conversation.validFor(s.profile.ID) {
					fail()
					return
				}
				if f.Revision > revision {
					revision = f.Revision
					emit(dmNotice{changed: true, conversation: f.Conversation, revision: f.Revision, silent: f.Silent})
				}
			case "dm:error":
				if f.Code == "login_required" {
					emit(dmNotice{err: errLoginExpired, terminal: true})
				} else {
					fail()
				}
				return
			}
		}
	}
}

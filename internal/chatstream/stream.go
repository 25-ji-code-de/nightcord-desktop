// Package chatstream provides the single-reader WebSocket transport shared by
// direct messages and managed rooms. The caller owns writes and lease renewal.
package chatstream

import (
	"context"
	"strings"
	"time"

	"golang.org/x/net/websocket"
)

// Stream is owned by a single protocol loop. Use its context to cancel
// from other goroutines; the owner calls Close when it leaves the loop.
type Stream[T any] struct {
	frames    chan T
	readErr   chan error
	conn      *websocket.Conn
	ctx       context.Context
	cancel    context.CancelFunc
	stopClose func() bool
	done      chan struct{}
}

func Dial[T any](ctx context.Context, server, path, origin string) (*Stream[T], error) {
	cfg, err := websocket.NewConfig(strings.Replace(server, "http", "ws", 1)+path, origin)
	if err != nil {
		return nil, err
	}
	dial, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	conn, err := cfg.DialContext(dial)
	if err != nil {
		return nil, err
	}
	conn.MaxPayloadBytes = 1 << 20
	child, stop := context.WithCancel(ctx)
	return &Stream[T]{
		conn: conn, ctx: child, cancel: stop,
		stopClose: context.AfterFunc(ctx, func() { conn.Close() }),
	}, nil
}

func (s *Stream[T]) Send(body any) error {
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return websocket.JSON.Send(s.conn, body)
}

// Read starts the reader once, after the initial write. Read errors stay
// independent of queued frames, so disconnects don't wait on a full queue.
func (s *Stream[T]) Read() (<-chan T, <-chan error) {
	if s.done != nil {
		return s.frames, s.readErr
	}
	s.frames = make(chan T, 16)
	s.readErr = make(chan error, 1)
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		for {
			var frame T
			if err := websocket.JSON.Receive(s.conn, &frame); err != nil {
				select {
				case s.readErr <- err:
				case <-s.ctx.Done():
				}
				return
			}
			select {
			case s.frames <- frame:
			case <-s.ctx.Done():
				return
			}
		}
	}()
	return s.frames, s.readErr
}

// Close also joins a reader blocked on either network I/O or frame delivery.
func (s *Stream[T]) Close() {
	s.stopClose()
	s.cancel()
	s.conn.Close()
	if s.done != nil {
		<-s.done
	}
}

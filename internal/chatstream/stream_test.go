package chatstream

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func openStream[T any](t *testing.T, ctx context.Context, handle websocket.Handler) *Stream[T] {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	stream, err := Dial[T](ctx, server.URL, "/events", server.URL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stream.Close)
	return stream
}

func TestStreamFramesAndDisconnect(t *testing.T) {
	type frame struct{ Seq int }
	s := openStream[frame](t, t.Context(), func(conn *websocket.Conn) {
		var f frame
		if websocket.JSON.Receive(conn, &f) == nil {
			f.Seq++
			_ = websocket.JSON.Send(conn, f)
		}
	})
	if err := s.Send(frame{41}); err != nil {
		t.Fatal(err)
	}
	frames, errs := s.Read()
	if again, failure := s.Read(); again != frames || failure != errs {
		t.Fatal("started a second reader")
	}
	select {
	case f := <-frames:
		if f.Seq != 42 {
			t.Fatal(f)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("reply not delivered")
	}
	select {
	case err := <-errs:
		if err == nil {
			t.Fatal("missing read error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("disconnect not delivered")
	}
}

func TestStreamCancellation(t *testing.T) {
	for _, tc := range []struct {
		name  string
		count int
	}{{"blocked read", 0}, {"full queue", 32}} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			sent := make(chan struct{})
			s := openStream[int](t, ctx, func(conn *websocket.Conn) {
				for i := range tc.count {
					if websocket.JSON.Send(conn, i) != nil {
						return
					}
				}
				close(sent)
				<-ctx.Done()
			})
			frames, _ := s.Read()
			select {
			case <-sent:
			case <-time.After(3 * time.Second):
				t.Fatal("server did not finish sending")
			}
			if tc.count > 0 {
				deadline := time.Now().Add(3 * time.Second)
				for len(frames) < cap(frames) {
					if time.Now().After(deadline) {
						t.Fatal("queue did not fill")
					}
					time.Sleep(time.Millisecond)
				}
			}
			cancel()
			select {
			case <-s.done:
			case <-time.After(3 * time.Second):
				t.Fatal("reader survived cancellation")
			}
		})
	}
}

package desktop

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func readFixture(t *testing.T, handler http.HandlerFunc) (*desktop, *ui.Tester) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	a := mainDMFixture()
	a.pass = dmTestSession(server.URL, "sekai:self")
	a.dm.auth = a.pass
	a.dm.origin = accountOrigin
	a.dm.conversations[0].ReadSeq = 0
	a.dm.conversations[0].Incoming = 2
	a.dm.conversations[0].ReadIncoming = 0
	t.Cleanup(a.closeAccountFeatures)
	tt := ui.NewTester(a.view, 1200, 640)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	return a, tt
}
func TestDMReadsCoalesceAndFlushAcrossNavigation(t *testing.T) {
	calls := make(chan int64, 8)
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	a, tt := readFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Seq int64 }
		json.NewDecoder(r.Body).Decode(&body)
		calls <- body.Seq
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		cv := dmConversation{ID: strings.Repeat("a", 64), OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer"}, LastSeq: 5, State: "accepted", Version: 5, Incoming: 4, ReadSeq: body.Seq, ReadIncoming: body.Seq - 1}
		json.NewEncoder(w).Encode(dmResponse{Conversation: &cv, Revision: body.Seq})
	})
	id := a.dm.selected
	tt.Frame()
	r := a.dm.reads[id]
	if r == nil || r.target != 2 {
		t.Fatal("read not queued")
	}
	select {
	case <-calls:
		t.Fatal("read bypassed debounce")
	default:
	}
	due := r.due
	a.mergeDM([]dmMessage{{Seq: 3, SenderID: "sekai:peer", Text: "third"}})
	a.dm.conversations[0].Incoming = 3
	a.dm.conversations[0].LastSeq = 3
	tt.Frame()
	if r.target != 3 || r.due != due {
		t.Fatal("read target did not coalesce")
	}
	a.panel = "tasks"
	tt.Frame()
	select {
	case seq := <-calls:
		if seq != 3 {
			t.Fatal("flush used old target", seq)
		}
	case <-time.After(time.Second):
		t.Fatal("leaving DM did not flush")
	}
	a.panel = "dm"
	a.mergeDM([]dmMessage{{Seq: 4, SenderID: "sekai:peer", Text: "fourth"}})
	a.dm.conversations[0].Incoming = 4
	a.dm.conversations[0].LastSeq = 4
	tt.Frame()
	a.flushDMReads()
	select {
	case <-calls:
		t.Fatal("parallel read for same conversation")
	default:
	}
	close(release)
	awaitPrivateUI(t, tt, func() bool { return len(a.dm.reads) == 0 })
	select {
	case seq := <-calls:
		if seq != 4 {
			t.Fatal("in-flight newer target lost", seq)
		}
	case <-time.After(time.Second):
		t.Fatal("new target not drained")
	}
	if a.dmSelected().ReadSeq != 4 {
		t.Fatal("read reply not merged")
	}
}
func TestDMReadsFailureHiddenAndLogout(t *testing.T) {
	calls := make(chan int64, 8)
	a, tt := readFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Seq int64 }
		json.NewDecoder(r.Body).Decode(&body)
		calls <- body.Seq
		w.WriteHeader(503)
		json.NewEncoder(w).Encode(dmResponse{Code: "temporary"})
	})
	id := a.dm.selected
	tt.Frame()
	a.flushDMReads()
	<-calls
	awaitPrivateUI(t, tt, func() bool {
		return a.dm.reads[id] != nil && a.dm.reads[id].job == nil && a.dm.reads[id].due.After(time.Now())
	})
	if a.dmSelected().ReadSeq != 0 {
		t.Fatal("failed read optimistically consumed unread")
	}
	a.dmSelected().Hidden = true
	tt.Frame()
	if len(a.dm.reads) != 0 {
		t.Fatal("hidden read retained")
	}
	a.dmSelected().Hidden = false
	a.dmSelected().Unread = 2
	tt.Frame()
	a.closeAccountFeatures()
	if len(a.dm.reads) != 0 {
		t.Fatal("logout retained read target")
	}
}
func TestDMReadsWaitForGapAndModal(t *testing.T) {
	a := mainDMFixture()
	defer a.closeAccountFeatures()
	a.dm.conversations[0].ReadSeq = 0
	d := &a.dm
	d.syncedSeq = 1
	d.syncInitialized = true
	tt := ui.NewTester(a.view, 1200, 640)
	tt.Frame()
	a.observeDMRead()
	if len(d.reads) > 0 {
		t.Fatal("unsynced tail marked read")
	}
	d.syncedSeq = 2
	a.profileOpen = true
	a.observeDMRead()
	if len(d.reads) > 0 {
		t.Fatal("modal consumed messages")
	}
	a.profileOpen = false
	a.windowAway = true
	a.observeDMRead()
	if len(d.reads) > 0 {
		t.Fatal("background consumed messages")
	}
	a.windowAway = false
	a.observeDMRead()
	if d.reads[d.selected] == nil {
		t.Fatal("visible synced tail not queued")
	}
}

func TestDMReadsInFlightLogoutAndCloseDrain(t *testing.T) {
	for _, closeWindow := range []bool{false, true} {
		t.Run(map[bool]string{false: "logout", true: "close"}[closeWindow], func(t *testing.T) {
			calls, canceled := make(chan struct{}, 1), make(chan struct{}, 1)
			release := make(chan struct{})
			a, tt := readFixture(t, func(w http.ResponseWriter, r *http.Request) {
				var body struct{ Seq int64 }
				json.NewDecoder(r.Body).Decode(&body)
				calls <- struct{}{}
				if closeWindow {
					cv := dmConversation{ID: strings.Repeat("a", 64), OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer"}, State: "accepted", LastSeq: 2, ReadSeq: 2, Incoming: 2, ReadIncoming: 2}
					json.NewEncoder(w).Encode(dmResponse{Conversation: &cv, Revision: 2})
					return
				}
				select {
				case <-r.Context().Done():
					canceled <- struct{}{}
				case <-release:
				}
			})
			t.Cleanup(func() { close(release) })
			tt.Frame()
			if closeWindow {
				a.windowAway = true
				a.drainDMReads()
			} else {
				a.flushDMReads()
			}
			select {
			case <-calls:
			case <-time.After(time.Second):
				t.Fatal("observed position not flushed")
			}
			a.closeAccountFeatures()
			if !closeWindow {
				select {
				case <-canceled:
				case <-time.After(time.Second):
					t.Fatal("old read was not canceled")
				}
			}
			a.pass = dmTestSession("http://127.0.0.1:1", "sekai:other")
			if len(a.dm.reads) != 0 || len(a.dm.conversations) != 0 {
				t.Fatal("old read leaked into next account")
			}
		})
	}
}

func TestDMReadsCloseDrainsTargetRaisedDuringRequest(t *testing.T) {
	calls := make(chan int64, 4)
	release := make(chan struct{})
	a, tt := readFixture(t, func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Seq int64 }
		json.NewDecoder(r.Body).Decode(&body)
		calls <- body.Seq
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		cv := dmConversation{ID: strings.Repeat("a", 64), OwnerID: "sekai:self", Peer: roomProfile{ID: "sekai:peer"}, State: "accepted", LastSeq: 3, Incoming: 3, ReadSeq: body.Seq, ReadIncoming: body.Seq, Version: 3}
		json.NewEncoder(w).Encode(dmResponse{Conversation: &cv, Revision: body.Seq})
	})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})
	tt.Frame()
	a.flushDMReads()
	select {
	case seq := <-calls:
		if seq != 2 {
			t.Fatal(seq)
		}
	case <-time.After(time.Second):
		t.Fatal("missing initial read")
	}
	a.mergeDM([]dmMessage{{Seq: 3, SenderID: "sekai:peer", Text: "third"}})
	a.dmSelected().Incoming, a.dmSelected().LastSeq = 3, 3
	tt.Frame()
	if a.dm.reads[a.dm.selected].target != 3 {
		t.Fatal("target not raised")
	}
	close(release)
	a.drainDMReads()
	select {
	case seq := <-calls:
		if seq != 3 {
			t.Fatal(seq)
		}
	case <-time.After(time.Second):
		t.Fatal("close lost newer observed target")
	}
	if len(a.dm.reads) != 0 || a.dmSelected().ReadSeq != 3 {
		t.Fatal("close did not drain both targets")
	}
}

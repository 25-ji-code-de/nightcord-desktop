package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
	"golang.org/x/net/websocket"
)

func TestOpusNativeRoundTrip(t *testing.T) {
	encoder, err := newOpusEncoder()
	if err != nil {
		t.Fatal(err)
	}
	defer encoder.close()
	decoder, err := newOpusDecoder()
	if err != nil {
		t.Fatal(err)
	}
	defer decoder.close()
	pcm := make([]int16, 960)
	for i := range pcm {
		pcm[i] = int16(12000 * math.Sin(float64(i)*2*math.Pi*440/48000))
	}
	packet, err := encoder.encode(pcm)
	if err != nil {
		t.Fatal(err)
	}
	out, err := decoder.decode(packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1920 {
		t.Fatalf("decoded samples: %d", len(out))
	}
	var energy int64
	for _, x := range out {
		energy += int64(x) * int64(x)
	}
	if energy < 1000000 {
		t.Fatal("encoded audio became silence")
	}
}
func TestVoiceLocalPublishReceiveMuteLeave(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	var packetsReceived, packetsPlayed atomic.Int32
	var captureStopped, leaveReceived, remoteSilent, remotePaused atomic.Bool
	var pcMu sync.Mutex
	var peers []*webrtc.PeerConnection
	defer func() {
		pcMu.Lock()
		defer pcMu.Unlock()
		for _, pc := range peers {
			pc.Close()
		}
	}()
	addPeer := func(pc *webrtc.PeerConnection) { pcMu.Lock(); peers = append(peers, pc); pcMu.Unlock() }
	user := serverUser{ID: "guest:local", Name: "Local"}
	snapshot := voiceSnapshot{Revision: 1, Members: []voiceMember{{MemberID: "local", User: user}, {MemberID: "remote", User: serverUser{ID: "guest:remote", Name: "Remote"}, Publishing: true, Microphone: true, Version: "v1"}}}
	var receiverPeer *webrtc.PeerConnection
	mux := http.NewServeMux()
	mux.HandleFunc("/api/guest/session", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{}`)) })
	mux.Handle("/api/room/local/websocket", websocket.Handler(func(ws *websocket.Conn) {
		defer ws.Close()
		var hello map[string]any
		if websocket.JSON.Receive(ws, &hello) != nil {
			return
		}
		websocket.JSON.Send(ws, serverEvent{Type: "session", User: user})
		websocket.JSON.Send(ws, serverEvent{Ready: true})
		for {
			var frame map[string]string
			if websocket.JSON.Receive(ws, &frame) != nil {
				return
			}
			if frame["type"] == "voice:ticket" {
				websocket.JSON.Send(ws, serverEvent{Type: "voice:ticket", RequestID: frame["requestId"], Ticket: "local-ticket"})
			}
		}
	}))
	mux.HandleFunc("/api/room/local/voice/", func(w http.ResponseWriter, r *http.Request) {
		t.Log("voice request", r.URL.Path)
		if len(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")) != 64 {
			t.Error("invalid voice capability")
		}
		var input struct {
			SessionDescription webrtc.SessionDescription `json:"sessionDescription"`
			MID                string                    `json:"mid"`
			MutationID         string                    `json:"mutationId"`
			Ticket             string                    `json:"ticket"`
		}
		json.NewDecoder(r.Body).Decode(&input)
		result := voiceResponse{MemberID: "local", AuthUntil: time.Now().Add(time.Hour).UnixMilli(), ExpiresAt: time.Now().Add(time.Minute).UnixMilli(), Snapshot: snapshot}
		switch strings.TrimPrefix(r.URL.Path, "/api/room/local/voice/") {
		case "join":
			if input.Ticket != "local-ticket" {
				t.Error("missing chat ticket")
			}
		case "ice", "heartbeat", "renew":
		case "subscriptions":
			pc, err := newVoicePeer(nil)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			addPeer(pc)
			receiverPeer = pc
			track, _ := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "fixture", "remote")
			tx, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
			if err != nil {
				t.Error(err)
				return
			}
			go func() {
				buffer := make([]byte, 1500)
				for {
					if _, _, err := tx.Sender().Read(buffer); err != nil {
						return
					}
				}
			}()
			offer, err := pc.CreateOffer(nil)
			if err != nil {
				t.Error(err)
				return
			}
			if err = gatherVoice(ctx, pc, offer); err != nil {
				t.Error(err)
				return
			}
			result.SessionDescription = *pc.LocalDescription()
			result.OperationID = "receive-operation"
			result.Generation = 1
			result.Tracks = []voiceTrack{{MID: tx.Mid(), MemberID: "remote"}}
			go func() {
				if waitVoice(ctx, pc) != nil {
					return
				}
				encoder, err := newOpusEncoder()
				if err != nil {
					return
				}
				defer encoder.close()
				pcm := make([]int16, 960)
				for i := range pcm {
					pcm[i] = int16(9000 * math.Sin(float64(i)*2*math.Pi*440/48000))
				}
				packet, _ := encoder.encode(pcm)
				silence, _ := encoder.encode(make([]int16, 960))
				for i := 0; i < 10; i++ {
					silence, _ = encoder.encode(make([]int16, 960))
				}
				ticker := time.NewTicker(20 * time.Millisecond)
				defer ticker.Stop()
				for {
					select {
					case <-ctx.Done():
						return
					case <-ticker.C:
						if remotePaused.Load() {
							continue
						}
						data := packet
						if remoteSilent.Load() {
							data = silence
						}
						if err := track.WriteSample(media.Sample{Data: data, Duration: 20 * time.Millisecond}); err != nil {
							return
						}
					}
				}
			}()
		case "renegotiate":
			if err := receiverPeer.SetRemoteDescription(input.SessionDescription); err != nil {
				t.Error(err)
			}
		case "publisher/start":
			pc, err := newVoicePeer(nil)
			if err != nil {
				t.Error(err)
				return
			}
			addPeer(pc)
			pc.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
				for {
					packet, _, err := track.ReadRTP()
					if err != nil {
						return
					}
					if len(packet.Payload) > 0 {
						packetsReceived.Add(1)
					}
				}
			})
			if err = pc.SetRemoteDescription(input.SessionDescription); err != nil {
				t.Error(err)
				return
			}
			answer, err := pc.CreateAnswer(nil)
			if err != nil {
				t.Error(err)
				return
			}
			if err = gatherVoice(ctx, pc, answer); err != nil {
				t.Error(err)
				return
			}
			result.SessionDescription = *pc.LocalDescription()
			result.OperationID = input.MutationID
			result.Generation = 1
		case "publisher/ready", "publisher/stop":
		case "leave":
			leaveReceived.Store(true)
		default:
			t.Errorf("unexpected voice endpoint: %s", r.URL.Path)
			w.WriteHeader(404)
			return
		}
		json.NewEncoder(w).Encode(result)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	chat, err := newChatClient(server.URL, "https://nightcord.de5.net", "Local", "local", "")
	if err != nil {
		t.Fatal(err)
	}
	chat.start()
	defer chat.close()
	awaitEvent(t, chat, func(e serverEvent) bool { return e.Ready })
	updates := make(chan voiceUpdate, 100)
	v := newVoiceClient(chat, func(update voiceUpdate) {
		t.Logf("voice state: joined=%v mic=%v busy=%v speaking=%v %s", update.Joined, update.Microphone, update.Busy, update.Speaking, update.Message)
		updates <- update
	})
	capturedDevices := make(chan string, 8)
	v.capture = func(ctx context.Context, device string, consume func([]int16) error, ready func()) error {
		defer captureStopped.Store(true)
		capturedDevices <- device
		if device == "pending" {
			<-ctx.Done()
			return nil
		}
		if device == "missing" {
			return errors.New("fixture microphone disconnected")
		}
		ready()
		ticker := time.NewTicker(20 * time.Millisecond)
		defer ticker.Stop()
		pcm := make([]int16, 960)
		for i := range pcm {
			pcm[i] = int16(10000 * math.Sin(float64(i)*2*math.Pi*440/48000))
		}
		for {
			select {
			case <-ctx.Done():
				return nil
			case <-ticker.C:
				if err := consume(pcm); err != nil {
					return err
				}
			}
		}
	}
	gains := make(chan float64, 32)
	v.playback = func(ctx context.Context, packets <-chan []int16, volume func() float64) error {
		for {
			select {
			case <-ctx.Done():
				return nil
			case pcm := <-packets:
				if len(pcm) > 0 {
					packetsPlayed.Add(1)
					select {
					case gains <- volume():
					default:
					}
				}
			}
		}
	}
	go v.run()
	defer v.close()
	waitState := func(test func(voiceUpdate) bool) {
		t.Helper()
		for {
			select {
			case update := <-updates:
				if test(update) {
					return
				}
			case <-ctx.Done():
				t.Fatalf("voice timeout: received=%d played=%d", packetsReceived.Load(), packetsPlayed.Load())
			}
		}
	}
	waitState(func(u voiceUpdate) bool {
		return u.Joined && !u.Busy && slices.Contains(u.Speaking, "remote") && u.SelfID == "local"
	})
	waitGain := func(want float64) {
		t.Helper()
		for {
			select {
			case got := <-gains:
				if got == want {
					return
				}
			case <-ctx.Done():
				t.Fatalf("playback never applied gain %v", want)
			}
		}
	}
	waitGain(1)
	v.memberVolumes.Store("remote", 25)
	v.volume.Store(200)
	waitGain(.5)
	v.memberVolumes.Store("remote", 0)
	waitGain(0)
	v.memberVolumes.Store("remote", 75)
	waitGain(1.5)
	v.volume.Store(0)
	waitGain(0)
	v.volume.Store(100)
	waitGain(.75)
	v.microphone(true, "usb")
	waitState(func(u voiceUpdate) bool {
		return u.Microphone && !u.Busy && slices.Contains(u.Speaking, "remote") && slices.Contains(u.Speaking, "local")
	})
	remotePaused.Store(true)
	waitState(func(u voiceUpdate) bool {
		return !slices.Contains(u.Speaking, "remote") && slices.Contains(u.Speaking, "local")
	})
	remotePaused.Store(false)
	waitState(func(u voiceUpdate) bool {
		return slices.Contains(u.Speaking, "remote") && slices.Contains(u.Speaking, "local")
	})
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for packetsReceived.Load() < 3 || packetsPlayed.Load() < 3 {
		select {
		case <-deadline.C:
			t.Fatalf("media did not flow: send=%d receive=%d", packetsReceived.Load(), packetsPlayed.Load())
		case <-tick.C:
		}
	}
	v.microphone(false, "")
	waitState(func(u voiceUpdate) bool {
		return u.Joined && !u.Microphone && !u.Busy && !slices.Contains(u.Speaking, "local")
	})
	if got := <-capturedDevices; got != "usb" {
		t.Fatal("selected microphone not passed to capture", got)
	}
	// Change during a permission/device open: cancellation must finish in muted,
	// non-busy state, and the next explicit unmute uses the new selection.
	v.microphone(true, "pending")
	select {
	case got := <-capturedDevices:
		if got != "pending" {
			t.Fatal(got)
		}
	case <-ctx.Done():
		t.Fatal("pending capture not started")
	}
	v.microphone(false, "")
	waitState(func(u voiceUpdate) bool {
		return u.Joined && !u.Microphone && !u.Busy && u.Message == "已加入 · 麦克风已关闭"
	})
	v.microphone(true, "missing")
	waitState(func(u voiceUpdate) bool {
		return u.Joined && !u.Microphone && !u.Busy && u.Message == "fixture microphone disconnected"
	})
	if got := <-capturedDevices; got != "missing" {
		t.Fatal("failed device not attempted", got)
	}
	v.microphone(true, "headset")
	waitState(func(u voiceUpdate) bool {
		return u.Joined && u.Microphone && !u.Busy && slices.Contains(u.Speaking, "local")
	})
	if got := <-capturedDevices; got != "headset" {
		t.Fatal("new device not used", got)
	}
	v.microphone(false, "")
	waitState(func(u voiceUpdate) bool {
		return u.Joined && !u.Microphone && !u.Busy && !slices.Contains(u.Speaking, "local")
	})
	remoteSilent.Store(true)
	waitState(func(u voiceUpdate) bool { return u.Joined && len(u.Speaking) == 0 })
	v.close()
	select {
	case <-v.done:
	case <-ctx.Done():
		t.Fatal("voice close hung")
	}
	if !leaveReceived.Load() {
		t.Fatal("server membership not released")
	}
	for !captureStopped.Load() {
		select {
		case <-ctx.Done():
			t.Fatal("capture was not cancelled")
		case <-tick.C:
		}
	}
}

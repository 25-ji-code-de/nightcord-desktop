package desktop

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/interceptor"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

type voiceMember struct {
	MemberID   string     `json:"memberId"`
	User       serverUser `json:"user"`
	Publishing bool       `json:"publishing"`
	Microphone bool       `json:"microphone"`
	Version    string     `json:"publicationVersion"`
}
type voiceSnapshot struct {
	Revision   int64                             `json:"revision"`
	Members    []voiceMember                     `json:"members"`
	Departures []struct{ MemberID, Code string } `json:"departures"`
}
type voiceResponse struct {
	Code               string                    `json:"code"`
	MemberID           string                    `json:"memberId"`
	AuthUntil          int64                     `json:"authUntil"`
	ExpiresAt          int64                     `json:"expiresAt"`
	Snapshot           voiceSnapshot             `json:"snapshot"`
	ICEServers         []webrtc.ICEServer        `json:"iceServers"`
	SessionDescription webrtc.SessionDescription `json:"sessionDescription,omitzero"`
	OperationID        string                    `json:"operationId"`
	Generation         int                       `json:"generation"`
	Empty              bool                      `json:"empty"`
	Tracks             []voiceTrack              `json:"tracks"`
}
type voiceUpdate struct {
	Joined, Busy, Microphone bool
	Message                  string
	Members                  []voiceMember
	SelfID                   string
	Speaking                 []string
	JoinedAt                 time.Time
}
type voiceCommand struct {
	kind          string
	device        string
	micGeneration uint64
	snapshot      *voiceSnapshot
	peer          *webrtc.PeerConnection
	err           error
}
type voiceClient struct {
	chat                  *chatClient
	base, token, memberID string
	http                  *http.Client
	ctx                   context.Context
	cancel                context.CancelFunc
	done                  chan struct{}
	commands              chan voiceCommand
	emit                  func(voiceUpdate)
	state                 voiceUpdate
	revision              int64
	authUntil, expiresAt  int64
	signature             string
	receiver              *webrtc.PeerConnection
	receiveCancel         context.CancelFunc
	publisher             *webrtc.PeerConnection
	publisherID           string
	publisherGeneration   int
	micMu                 sync.Mutex
	micCancel             context.CancelFunc
	micGeneration         uint64
	volume                atomic.Int32
	memberVolumes         sync.Map // member ID -> percent; shared with UI and playback workers
	localMeter            *voiceMeter
	remoteMeters          map[string]*voiceMeter
	activitySnapshot      atomic.Pointer[voiceActivitySnapshot]
	capture               func(context.Context, string, func([]int16) error, func()) error
	playback              func(context.Context, <-chan []int16, func() float64) error
}

func voiceError(code string) error {
	messages := map[string]string{"login_required": "请先使用 SEKAI Pass 登录", "voice_disabled": "此房间未启用语音聊天", "room_full": "语音房间已满（最多 8 人）", "voice_in_use": "您的账号已在其他窗口加入语音", "membership_expired": "语音会话已过期，请重新加入", "rate_limited": "操作过于频繁，请稍后再试", "cleanup_pending": "正在清理上次语音连接，请稍后重试", "voice_daily_limit": "今日语音时长已用尽", "voice_monthly_limit": "本月语音时长已用尽", "voice_quota_expired": "语音时长授权已过期", "voice_quota_unavailable": "目前无法核实剩余语音时长"}
	if message := messages[code]; message != "" {
		return errors.New(message)
	}
	return fmt.Errorf("语音服务：%s", code)
}
func newVoiceClient(chat *chatClient, emit func(voiceUpdate)) *voiceClient {
	ctx, cancel := context.WithCancel(context.Background())
	secret := make([]byte, 32)
	rand.Read(secret)
	v := &voiceClient{chat: chat, base: chat.base + "/api/room/" + url.PathEscape(chat.room) + "/voice", token: hex.EncodeToString(secret), http: chat.http, ctx: ctx, cancel: cancel, done: make(chan struct{}), commands: make(chan voiceCommand, 32), emit: emit, revision: -1, capture: capturePCM, playback: playPCM}
	v.volume.Store(100)
	return v
}
func (v *voiceClient) request(ctx context.Context, action string, input any) (voiceResponse, error) {
	var result voiceResponse
	data, err := json.Marshal(input)
	if err != nil {
		return result, err
	}
	timeout, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(timeout, "POST", v.base+"/"+action, bytes.NewReader(data))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", v.chat.origin)
	req.Header.Set("Authorization", "Bearer "+v.token)
	response, err := v.http.Do(req)
	if err != nil {
		return result, err
	}
	defer response.Body.Close()
	if err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result); err != nil {
		return result, err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return result, voiceError(result.Code)
	}
	return result, nil
}
func (v *voiceClient) notify() {
	v.refreshActivity(time.Now())
	update := v.state
	if update.Joined {
		update.SelfID = v.memberID
	}
	update.Members = append([]voiceMember(nil), update.Members...)
	update.Speaking = append([]string(nil), update.Speaking...)
	v.emit(update)
}
func (v *voiceClient) enqueue(command voiceCommand) {
	select {
	case v.commands <- command:
	case <-v.ctx.Done():
	}
}
func (v *voiceClient) microphone(on bool, device string) {
	v.micMu.Lock()
	v.micGeneration++
	generation := v.micGeneration
	if !on {
		if v.micCancel != nil {
			v.micCancel()
		}
	}
	v.micMu.Unlock()
	kind := "mute"
	if on {
		kind = "unmute"
	}
	go v.enqueue(voiceCommand{kind: kind, device: device, micGeneration: generation})
}
func (v *voiceClient) close() {
	v.cancel()
	v.micMu.Lock()
	if v.micCancel != nil {
		v.micCancel()
	}
	v.micMu.Unlock()
}
func (v *voiceClient) run() {
	defer close(v.done)
	defer func() {
		v.cancel()
		v.stopPublisher(false)
		v.stopReceiver()
		v.memberVolumes.Clear()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if v.memberID != "" {
			v.request(ctx, "leave", map[string]any{})
		}
		v.state.Joined = false
		v.state.Busy = false
		v.state.Microphone = false
		v.state.Members = nil
		v.notify()
	}()
	v.state.Busy = true
	v.state.Message = "正在加入语音会话…"
	v.notify()
	if err := loadOpus(); err != nil {
		v.state.Message = err.Error()
		v.state.Busy = false
		v.notify()
		return
	}
	ticketCtx, cancel := context.WithTimeout(v.ctx, 10*time.Second)
	ticket, err := v.chat.voiceTicket(ticketCtx)
	cancel()
	if err != nil {
		v.state.Message = err.Error()
		v.state.Busy = false
		v.notify()
		return
	}
	input := map[string]string{"ticket": ticket, "clientId": randomToken(), "joinRequestId": randomToken()}
	result, err := v.request(v.ctx, "join", input)
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		v.request(ctx, "leave", map[string]any{})
		cancel()
		v.state.Message = err.Error()
		v.state.Busy = false
		v.notify()
		return
	}
	v.memberID = result.MemberID
	v.authUntil = result.AuthUntil
	v.expiresAt = result.ExpiresAt
	v.state = voiceUpdate{Joined: true, JoinedAt: time.Now(), Message: "已加入 · 麦克风已关闭"}
	v.apply(result.Snapshot)
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	activity := time.NewTicker(100 * time.Millisecond)
	defer activity.Stop()
	for {
		select {
		case <-v.ctx.Done():
			return
		case <-activity.C:
			if v.refreshActivity(time.Now()) {
				v.notify()
			}
		case command := <-v.commands:
			if command.kind == "unmute" || command.kind == "mute" {
				v.micMu.Lock()
				current := command.micGeneration == v.micGeneration
				v.micMu.Unlock()
				if !current {
					continue
				}
			}
			switch command.kind {
			case "snapshot":
				if command.snapshot != nil {
					v.apply(*command.snapshot)
				}
			case "unmute":
				if v.publisher == nil {
					v.state.Busy = true
					v.state.Message = "正在启用麦克风…"
					v.notify()
					if err := v.startPublisher(command.device, command.micGeneration); err != nil {
						v.stopPublisher(true)
						v.state.Message = err.Error()
					}
					v.state.Busy = false
					v.notify()
				}
			case "mute":
				v.stopPublisher(true)
				v.state.Busy = false
				v.state.Message = "已加入 · 麦克风已关闭"
				v.notify()
			case "media-failed":
				if command.peer != v.publisher {
					continue
				}
				v.stopPublisher(true)
				v.state.Busy = false
				v.state.Message = "麦克风连接中断，请重新开启"
				v.notify()
			case "receiver-failed":
				if command.peer != v.receiver {
					continue
				}
				v.signature = ""
				v.reconcile()
			case "playback-failed":
				if command.peer != v.receiver {
					continue
				}
				v.state.Message = "音频输出失败：" + command.err.Error()
				v.stopReceiver()
				v.signature = ""
				v.notify()
			}
		case <-ticker.C:
			if time.Now().UnixMilli() > v.authUntil-60000 {
				ctx, cancel := context.WithTimeout(v.ctx, 10*time.Second)
				ticket, err := v.chat.voiceTicket(ctx)
				cancel()
				if err != nil {
					v.state.Message = err.Error()
					v.notify()
					return
				}
				value, err := v.request(v.ctx, "renew", map[string]string{"ticket": ticket})
				if err != nil {
					v.state.Message = err.Error()
					v.notify()
					return
				}
				v.authUntil = value.AuthUntil
				v.expiresAt = value.ExpiresAt
			}
			value, err := v.request(v.ctx, "heartbeat", map[string]any{})
			if err != nil {
				v.state.Message = err.Error()
				v.notify()
				if time.Now().UnixMilli() >= min(v.authUntil, v.expiresAt) {
					return
				}
			} else {
				v.authUntil = value.AuthUntil
				v.expiresAt = value.ExpiresAt
				v.apply(value.Snapshot)
			}
		}
	}
}
func (v *voiceClient) apply(snapshot voiceSnapshot) {
	if snapshot.Revision < v.revision {
		return
	}
	v.revision = snapshot.Revision
	present := false
	for _, m := range snapshot.Members {
		if m.MemberID == v.memberID {
			present = true
			break
		}
	}
	if !present {
		v.state.Message = "语音会话已结束"
		v.notify()
		v.cancel()
		return
	}
	v.state.Members = snapshot.Members
	v.notify()
	v.reconcile()
}
func (v *voiceClient) stopReceiver() {
	v.remoteMeters = nil
	if v.refreshActivity(time.Now()) {
		v.notify()
	}
	if v.receiveCancel != nil {
		v.receiveCancel()
		v.receiveCancel = nil
	}
	if v.receiver != nil {
		v.receiver.Close()
		v.receiver = nil
	}
}
func newVoicePeer(servers []webrtc.ICEServer) (*webrtc.PeerConnection, error) {
	// Explicit audio-only codec list; no browser or hidden video/data track.
	engine := &webrtc.MediaEngine{}
	if err := engine.RegisterCodec(webrtc.RTPCodecParameters{RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2, SDPFmtpLine: "minptime=10;useinbandfec=1"}, PayloadType: 111}, webrtc.RTPCodecTypeAudio); err != nil {
		return nil, err
	}
	registry := &interceptor.Registry{}
	if err := webrtc.RegisterDefaultInterceptors(engine, registry); err != nil {
		return nil, err
	}
	return webrtc.NewAPI(webrtc.WithMediaEngine(engine), webrtc.WithInterceptorRegistry(registry)).NewPeerConnection(webrtc.Configuration{ICEServers: servers})
}
func gatherVoice(ctx context.Context, pc *webrtc.PeerConnection, description webrtc.SessionDescription) error {
	gathered := webrtc.GatheringCompletePromise(pc)
	if err := pc.SetLocalDescription(description); err != nil {
		return err
	}
	timer := time.NewTimer(8 * time.Second)
	defer timer.Stop()
	select {
	case <-gathered:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func waitVoice(ctx context.Context, pc *webrtc.PeerConnection) error {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	timer := time.NewTimer(12 * time.Second)
	defer timer.Stop()
	for {
		switch pc.ConnectionState() {
		case webrtc.PeerConnectionStateConnected:
			return nil
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateClosed:
			return errors.New("语音媒体连接失败")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return errors.New("语音媒体连接超时")
		case <-ticker.C:
		}
	}
}
func (v *voiceClient) reconcile() {
	var members, signature []string
	for _, m := range v.state.Members {
		if m.MemberID != v.memberID && m.Publishing {
			members = append(members, m.MemberID)
			signature = append(signature, m.MemberID+":"+m.Version)
		}
	}
	sort.Strings(signature)
	key := strings.Join(signature, "|")
	if key == v.signature {
		return
	}
	v.stopReceiver()
	result, err := v.request(v.ctx, "subscriptions", map[string]any{"memberIds": members, "mutationId": randomToken()})
	if err != nil {
		v.state.Message = err.Error()
		v.notify()
		return
	}
	if result.Empty {
		v.signature = key
		return
	}
	pc, err := newVoicePeer(result.ICEServers)
	if err != nil {
		v.state.Message = err.Error()
		v.notify()
		return
	}
	v.receiver = pc
	ctx, cancel := context.WithCancel(v.ctx)
	v.receiveCancel = cancel
	mapping := voiceTrackMembers(result.Tracks, members)
	meters := map[string]*voiceMeter{}
	for _, id := range mapping {
		meters[id] = &voiceMeter{ctx: ctx}
	}
	v.remoteMeters = meters
	pc.OnTrack(func(track *webrtc.TrackRemote, receiver *webrtc.RTPReceiver) {
		id := voiceReceiverMember(pc, receiver, mapping)
		go v.playTrack(ctx, pc, track, id, meters[id])
	})
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed {
			v.enqueue(voiceCommand{kind: "receiver-failed", peer: pc})
		}
	})
	err = pc.SetRemoteDescription(result.SessionDescription)
	if err == nil {
		var answer webrtc.SessionDescription
		answer, err = pc.CreateAnswer(nil)
		if err == nil {
			err = gatherVoice(ctx, pc, answer)
		}
	}
	if err == nil {
		_, err = v.request(ctx, "renegotiate", map[string]any{"operationId": result.OperationID, "generation": result.Generation, "sessionDescription": pc.LocalDescription(), "mutationId": randomToken()})
	}
	if err == nil {
		err = waitVoice(ctx, pc)
	}
	if err != nil {
		v.stopReceiver()
		v.state.Message = "语音接收失败：" + err.Error()
		v.notify()
		return
	}
	v.signature = key
}
func (v *voiceClient) playTrack(ctx context.Context, pc *webrtc.PeerConnection, track *webrtc.TrackRemote, memberID string, meter *voiceMeter) {
	if meter != nil {
		defer meter.last.Store(0)
	}
	packets := make(chan []int16, 2)
	playbackCtx, cancel := context.WithCancel(ctx)
	finished := make(chan struct{})
	defer func() { cancel(); <-finished }()
	go func() {
		defer close(finished)
		defer cancel()
		if err := v.playback(playbackCtx, packets, func() float64 {
			if playbackCtx.Err() != nil {
				return 0
			}
			return v.playbackVolume(memberID)
		}); err != nil && ctx.Err() == nil {
			v.enqueue(voiceCommand{kind: "playback-failed", peer: pc, err: err})
		}
	}()
	err := receiveVoiceAudio(playbackCtx, func() (voicePacket, error) {
		packet, _, err := track.ReadRTP()
		if err != nil {
			return voicePacket{}, err
		}
		return voicePacket{sequence: packet.SequenceNumber, timestamp: packet.Timestamp, payload: packet.Payload}, nil
	}, func() { _ = track.SetReadDeadline(time.Now()) }, packets, meter)
	if err != nil && playbackCtx.Err() == nil {
		v.enqueue(voiceCommand{kind: "playback-failed", peer: pc, err: err})
	}
}

func (v *voiceClient) startPublisher(device string, generation uint64) error {
	ctx, cancel := context.WithCancel(v.ctx)
	meter := &voiceMeter{ctx: ctx}
	v.localMeter = meter
	v.micMu.Lock()
	if generation != v.micGeneration || ctx.Err() != nil {
		v.micMu.Unlock()
		cancel()
		return context.Canceled
	}
	v.micCancel = cancel
	v.micMu.Unlock()
	encoder, err := newOpusEncoder()
	if err != nil {
		cancel()
		return err
	}
	packets := make(chan []byte, 8)
	captureReady := make(chan struct{})
	captureError := make(chan error, 1)
	go func() {
		defer encoder.close()
		err := v.capture(ctx, device, func(pcm []int16) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			meter.observe(pcm, time.Now())
			packet, err := encoder.encode(pcm)
			if err != nil {
				return err
			}
			select {
			case packets <- packet:
			default:
			}
			return nil
		}, func() { close(captureReady) })
		if err == nil {
			err = ctx.Err()
			if err == nil {
				err = errors.New("麦克风采集已停止，请重新开启")
			}
		}
		captureError <- err
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-captureError:
		return err
	case <-captureReady:
	}
	ice, err := v.request(ctx, "ice", map[string]any{})
	if err != nil {
		return err
	}
	pc, err := newVoicePeer(ice.ICEServers)
	if err != nil {
		return err
	}
	v.publisher = pc
	track, err := webrtc.NewTrackLocalStaticSample(webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeOpus, ClockRate: 48000, Channels: 2}, "microphone", "nightcord")
	if err != nil {
		return err
	}
	transceiver, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	if err != nil {
		return err
	}
	go func() {
		buffer := make([]byte, 1500)
		for {
			if _, _, err := transceiver.Sender().Read(buffer); err != nil {
				return
			}
		}
	}()
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		return err
	}
	if err = gatherVoice(ctx, pc, offer); err != nil {
		return err
	}
	v.publisherID = randomToken()
	result, err := v.request(ctx, "publisher/start", map[string]any{"sessionDescription": pc.LocalDescription(), "mid": transceiver.Mid(), "mutationId": v.publisherID})
	if err != nil {
		return err
	}
	v.publisherID = result.OperationID
	v.publisherGeneration = result.Generation
	if err = pc.SetRemoteDescription(result.SessionDescription); err != nil {
		return err
	}
	if err = waitVoice(ctx, pc); err != nil {
		return err
	}
	// Discard audio captured during negotiation, so unmute starts in the present.
	for len(packets) > 0 {
		<-packets
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case err := <-captureError:
		return err
	case packet := <-packets:
		if err = track.WriteSample(media.Sample{Data: packet, Duration: 20 * time.Millisecond}); err != nil {
			return err
		}
	}
	if _, err = v.request(ctx, "publisher/ready", map[string]any{"operationId": v.publisherID, "generation": result.Generation, "mutationId": randomToken()}); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	v.state.Microphone = true
	v.state.Message = "麦克风已开启"
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-captureError:
				if ctx.Err() == nil {
					v.enqueue(voiceCommand{kind: "media-failed", peer: pc})
				}
				return
			case packet := <-packets:
				if err := track.WriteSample(media.Sample{Data: packet, Duration: 20 * time.Millisecond}); err != nil {
					if ctx.Err() == nil {
						v.enqueue(voiceCommand{kind: "media-failed", peer: pc})
					}
					return
				}
			}
		}
	}()
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateFailed {
			v.enqueue(voiceCommand{kind: "media-failed", peer: pc})
		}
	})
	return nil
}
func (v *voiceClient) stopPublisher(notify bool) {
	v.localMeter = nil
	if v.refreshActivity(time.Now()) {
		v.notify()
	}
	v.micMu.Lock()
	if v.micCancel != nil {
		v.micCancel()
		v.micCancel = nil
	}
	v.micMu.Unlock()
	if v.publisher != nil {
		v.publisher.Close()
		v.publisher = nil
	}
	v.state.Microphone = false
	if notify && v.publisherID != "" {
		ctx, cancel := context.WithTimeout(v.ctx, 5*time.Second)
		v.request(ctx, "publisher/stop", map[string]any{"operationId": v.publisherID, "mutationId": randomToken()})
		cancel()
	}
	v.publisherID = ""
}

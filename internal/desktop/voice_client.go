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
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/webrtc/v4"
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
	defer v.leave()
	v.state.Busy = true
	v.state.Message = "正在加入语音会话…"
	v.notify()
	if err := v.join(); err != nil {
		v.state.Message = err.Error()
		v.state.Busy = false
		v.notify()
		return
	}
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
			v.handleCommand(command)
		case <-ticker.C:
			if !v.heartbeat() {
				return
			}
		}
	}
}

func (v *voiceClient) leave() {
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
}

func (v *voiceClient) ticket() (string, error) {
	ctx, cancel := context.WithTimeout(v.ctx, 10*time.Second)
	defer cancel()
	return v.chat.voiceTicket(ctx)
}

func (v *voiceClient) join() error {
	if err := loadOpus(); err != nil {
		return err
	}
	ticket, err := v.ticket()
	if err != nil {
		return err
	}
	input := map[string]string{"ticket": ticket, "clientId": randomToken(), "joinRequestId": randomToken()}
	result, err := v.request(v.ctx, "join", input)
	if err != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		v.request(ctx, "leave", map[string]any{})
		cancel()
		return err
	}
	v.memberID = result.MemberID
	v.authUntil = result.AuthUntil
	v.expiresAt = result.ExpiresAt
	v.state = voiceUpdate{Joined: true, JoinedAt: time.Now(), Message: "已加入 · 麦克风已关闭"}
	v.apply(result.Snapshot)
	return nil
}

func (v *voiceClient) handleCommand(command voiceCommand) {
	if command.kind == "unmute" || command.kind == "mute" {
		v.micMu.Lock()
		current := command.micGeneration == v.micGeneration
		v.micMu.Unlock()
		if !current {
			return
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
			return
		}
		v.stopPublisher(true)
		v.state.Busy = false
		v.state.Message = "麦克风连接中断，请重新开启"
		v.notify()
	case "receiver-failed":
		if command.peer != v.receiver {
			return
		}
		v.signature = ""
		v.reconcile()
	case "playback-failed":
		if command.peer != v.receiver {
			return
		}
		v.state.Message = "音频输出失败：" + command.err.Error()
		v.stopReceiver()
		v.signature = ""
		v.notify()
	}
}

func (v *voiceClient) heartbeat() bool {
	if time.Now().UnixMilli() > v.authUntil-60000 {
		ticket, err := v.ticket()
		if err != nil {
			v.state.Message = err.Error()
			v.notify()
			return false
		}
		value, err := v.request(v.ctx, "renew", map[string]string{"ticket": ticket})
		if err != nil {
			v.state.Message = err.Error()
			v.notify()
			return false
		}
		v.authUntil = value.AuthUntil
		v.expiresAt = value.ExpiresAt
	}
	value, err := v.request(v.ctx, "heartbeat", map[string]any{})
	if err != nil {
		v.state.Message = err.Error()
		v.notify()
		return time.Now().UnixMilli() < min(v.authUntil, v.expiresAt)
	}
	v.authUntil = value.AuthUntil
	v.expiresAt = value.ExpiresAt
	v.apply(value.Snapshot)
	return true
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

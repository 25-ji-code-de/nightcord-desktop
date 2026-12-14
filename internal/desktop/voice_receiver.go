package desktop

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/pion/webrtc/v4"
)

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

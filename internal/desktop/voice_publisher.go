package desktop

import (
	"context"
	"errors"
	"time"

	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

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
		captureError <- v.capturePackets(ctx, device, meter, encoder, packets, captureReady)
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
	if err := v.negotiatePublisher(ctx, pc, track); err != nil {
		return err
	}
	return v.publishPackets(ctx, pc, track, packets, captureError)
}

func (v *voiceClient) capturePackets(ctx context.Context, device string, meter *voiceMeter, encoder *opusEncoder, packets chan<- []byte, ready chan<- struct{}) error {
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
	}, func() { close(ready) })
	if err == nil {
		err = ctx.Err()
		if err == nil {
			err = errors.New("麦克风采集已停止，请重新开启")
		}
	}
	return err
}

func (v *voiceClient) negotiatePublisher(ctx context.Context, pc *webrtc.PeerConnection, track *webrtc.TrackLocalStaticSample) error {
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
	return waitVoice(ctx, pc)
}

func (v *voiceClient) publishPackets(ctx context.Context, pc *webrtc.PeerConnection, track *webrtc.TrackLocalStaticSample, packets <-chan []byte, captureError <-chan error) error {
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
		if err := track.WriteSample(media.Sample{Data: packet, Duration: 20 * time.Millisecond}); err != nil {
			return err
		}
	}
	if _, err := v.request(ctx, "publisher/ready", map[string]any{"operationId": v.publisherID, "generation": v.publisherGeneration, "mutationId": randomToken()}); err != nil {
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

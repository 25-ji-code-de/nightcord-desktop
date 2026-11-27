package desktop

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pion/webrtc/v4"
)

const voiceActivityHold = 350 * time.Millisecond

// Each capture/receive generation owns its meter. Workers retain only this
// small object; replacing a connection never lets late audio revive its UI.
// No PCM or history is retained. Activity is an amplitude indicator, not ASR.
type voiceMeter struct {
	ctx  context.Context
	last atomic.Int64
}

func (m *voiceMeter) observe(pcm []int16, now time.Time) {
	if m == nil || len(pcm) == 0 || m.ctx.Err() != nil {
		return
	}
	var energy float64
	for _, sample := range pcm {
		energy += float64(sample) * float64(sample)
	}
	// RMS > .02 of full scale, matching the web audioLevel threshold.
	if energy/float64(len(pcm)) > .02*.02*32768*32768 {
		m.last.Store(now.UnixNano())
	}
}

func (m *voiceMeter) active(now time.Time) bool {
	if m == nil || m.ctx.Err() != nil {
		return false
	}
	last := m.last.Load()
	age := now.Sub(time.Unix(0, last))
	// A capture callback may publish just after the reader samples its clock.
	return last != 0 && age > -10*time.Millisecond && age < voiceActivityHold
}

type voiceActivitySource struct {
	id    string
	meter *voiceMeter
}
type voiceActivitySnapshot struct{ sources []voiceActivitySource }

func (v *voiceClient) refreshActivity(now time.Time) bool {
	snapshot := &voiceActivitySnapshot{}
	if v.state.Joined {
		for _, member := range v.state.Members {
			var meter *voiceMeter
			if member.MemberID == v.memberID {
				if v.state.Microphone {
					meter = v.localMeter
				}
			} else {
				if member.Publishing && member.Microphone {
					meter = v.remoteMeters[member.MemberID]
				}
			}
			if meter != nil {
				snapshot.sources = append(snapshot.sources, voiceActivitySource{member.MemberID, meter})
			}
		}
	}
	v.activitySnapshot.Store(snapshot)
	ids := v.activityIDs(now)
	changed := !slices.Equal(ids, v.state.Speaking)
	v.state.Speaking = ids
	return changed
}

func (v *voiceClient) activityIDs(now time.Time) []string {
	var ids []string
	if snapshot := v.activitySnapshot.Load(); snapshot != nil {
		for _, source := range snapshot.sources {
			if source.meter.active(now) && !slices.Contains(ids, source.id) {
				ids = append(ids, source.id)
			}
		}
	}
	return ids
}

// Control requests can await HTTP for seconds. Read the immutable generation
// snapshot on the UI thread too, so activity still expires during negotiation.
func (a *desktop) pollVoiceActivity(c *ui.Context) {
	if a.voice != nil && a.voiceState.Joined && a.voiceOpen {
		a.voiceState.Speaking = a.voice.activityIDs(time.Now())
		c.After(100 * time.Millisecond)
	}
}

type voiceTrack struct {
	MID      string `json:"mid"`
	MemberID string `json:"memberId"`
}

// Trust only explicit, unambiguous subscription mappings. A track name or its
// arrival order is not a participant identity.
func voiceTrackMembers(tracks []voiceTrack, subscribed []string) map[string]string {
	result := map[string]string{}
	seen := map[string]bool{}
	for _, track := range tracks {
		if seen[track.MID] {
			delete(result, track.MID)
			continue
		}
		seen[track.MID] = true
		if track.MID != "" && slices.Contains(subscribed, track.MemberID) {
			result[track.MID] = track.MemberID
		}
	}
	return result
}

func voiceReceiverMember(pc *webrtc.PeerConnection, receiver *webrtc.RTPReceiver, mapping map[string]string) string {
	for _, transceiver := range pc.GetTransceivers() {
		if transceiver.Receiver() == receiver {
			return mapping[transceiver.Mid()]
		}
	}
	return ""
}

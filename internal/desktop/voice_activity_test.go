package desktop

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestVoiceActivityThresholdExpiryAndGenerations(t *testing.T) {
	now := time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &voiceMeter{ctx: ctx}
	for _, pcm := range [][]int16{nil, {0, 0}, {655, -655}} {
		m.observe(pcm, now)
		if m.active(now) {
			t.Fatal("silence/noise lit indicator", pcm)
		}
	}
	m.observe([]int16{656, -656}, now)
	if !m.active(now) || m.active(now.Add(voiceActivityHold)) || m.active(now.Add(-time.Second)) {
		t.Fatal("activity hold boundary")
	}
	m.observe([]int16{0, 0}, now.Add(time.Millisecond))
	if !m.active(now.Add(200 * time.Millisecond)) {
		t.Fatal("brief silence caused flicker")
	}
	cancel()
	m.observe([]int16{32767, -32768}, now.Add(time.Second))
	if m.active(now) {
		t.Fatal("cancelled audio revived indicator")
	}
	// An old worker cannot affect a new receiver's meter or current membership.
	fresh := &voiceMeter{ctx: context.Background()}
	fresh.observe([]int16{10000, -10000}, now)
	v := &voiceClient{memberID: "self", localMeter: fresh, remoteMeters: map[string]*voiceMeter{"a": fresh, "b": fresh}}
	v.state = voiceUpdate{Joined: true, Microphone: true, Members: []voiceMember{{MemberID: "self"}, {MemberID: "a", Microphone: true, Publishing: true}, {MemberID: "b", Microphone: true, Publishing: true}}}
	if !v.refreshActivity(now) || !slices.Equal(v.state.Speaking, []string{"self", "a", "b"}) {
		t.Fatal("simultaneous speakers", v.state.Speaking)
	}
	old := append([]string(nil), v.state.Speaking...)
	v.state.Microphone = false
	v.state.Members = v.state.Members[:2]
	v.state.Members[1].Microphone = false
	v.refreshActivity(now)
	if len(v.state.Speaking) != 0 || !slices.Equal(old, []string{"self", "a", "b"}) {
		t.Fatal("mute/departure failed")
	}
	v.state.Members[1].Microphone = true
	v.remoteMeters["a"] = &voiceMeter{ctx: context.Background()}
	v.refreshActivity(now)
	fresh.observe([]int16{2000}, now)
	if len(v.activityIDs(now)) != 0 {
		t.Fatal("late old generation audio displayed")
	}
	v.remoteMeters["a"] = fresh
	v.refreshActivity(now)
	if len(v.activityIDs(now.Add(voiceActivityHold))) != 0 {
		t.Fatal("stalled control loop froze activity")
	}
	v.state.Joined = false
	v.refreshActivity(now)
	if len(v.activityIDs(now)) != 0 {
		t.Fatal("left session retained activity")
	}
}

func TestVoiceActivityConcurrentPCMAndSnapshot(t *testing.T) {
	m := &voiceMeter{ctx: context.Background()}
	v := &voiceClient{memberID: "self", localMeter: m, state: voiceUpdate{Joined: true, Microphone: true, Members: []voiceMember{{MemberID: "self"}}}}
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			m.observe([]int16{1200, -1200}, time.Now())
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			v.activityIDs(time.Now())
		}
	}()
	for i := 0; i < 1000; i++ {
		v.refreshActivity(time.Now())
	}
	wg.Wait()
}

func TestVoiceActivityMIDMapping(t *testing.T) {
	mapping := voiceTrackMembers([]voiceTrack{{"0", "a"}, {"1", "b"}, {"2", "stranger"}, {"3", "a"}, {"3", "b"}, {"", "a"}}, []string{"a", "b"})
	if len(mapping) != 2 || mapping["0"] != "a" || mapping["1"] != "b" {
		t.Fatal(mapping)
	}
}

func TestVoiceMemberSpeakingPresentation(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			a.live, a.connected = true, true
			a.roomName = "很长的房间名称：夜の作業を続けよう"
			a.draft = "保留草稿"
			a.window = &testWindow{}
			a.voiceState = voiceUpdate{Joined: true, Microphone: true, SelfID: "k", Members: []voiceMember{{MemberID: "k", User: serverUser{ID: "k", Name: "K"}}, {MemberID: "yuki", User: serverUser{ID: "yuki", Name: "雪"}, Microphone: true, Publishing: true}}}
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			click(t, tt, "打开房间语音面板")
			if !tt.HasText("K（您）") || tt.HasText("正在说话") {
				t.Fatal("identity or quiet state wrong")
			}
			a.voiceState.Speaking = []string{"k", "yuki"}
			tt.Frame()
			count := 0
			for _, text := range tt.Texts() {
				if text == "正在说话" {
					count++
				}
			}
			if count != 2 {
				t.Fatal("simultaneous labels", count)
			}
			for _, id := range []string{"k", "yuki"} {
				r, ok := tt.Find("语音头像 " + id)
				if !ok || r.W != 28 || r.X+r.W > float32(width) {
					t.Fatal("avatar layout", id, r)
				}
			}
			capturePrivateRound(t, tt, fmt.Sprintf("voice-speaking-%d", width))
			a.voiceState.Microphone = false
			a.voiceState.Members[1].Microphone = false
			tt.Frame()
			if tt.HasText("正在说话") {
				t.Fatal("muted member retained speaking appearance")
			}
		})
	}
}

func TestVoiceIdentityMatchesWeb(t *testing.T) {
	for _, tc := range []struct{ id, name, initial, color string }{{"yuki", "雪", "雪", "#E362A6"}, {"k", "K", "K", "#00B8A5"}, {"", "ßeta", "SS", "#00B8A5"}} {
		initial, color := voiceIdentity(serverUser{ID: tc.id, Name: tc.name})
		if initial != tc.initial || color != ui.Hex(tc.color) {
			t.Errorf("%+v: %s %+v", tc, initial, color)
		}
	}
}

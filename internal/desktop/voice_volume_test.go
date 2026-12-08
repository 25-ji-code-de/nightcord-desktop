package desktop

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestVoiceVolumeSaturatesPCM(t *testing.T) {
	src := []int16{-32768, -20000, -1, 0, 1, 20000, 32767}
	for _, tc := range []struct {
		gain float64
		want []int16
	}{
		{0, []int16{0, 0, 0, 0, 0, 0, 0}},
		{.5, []int16{-16384, -10000, 0, 0, 0, 10000, 16383}},
		{1, src},
		{2, []int16{-32768, -32768, -2, 0, 2, 32767, 32767}},
		{math.NaN(), []int16{0, 0, 0, 0, 0, 0, 0}},
	} {
		dst := make([]int16, len(src))
		scaleVoicePCM(dst, src, tc.gain)
		if !slices.Equal(dst, tc.want) {
			t.Fatalf("gain %v: %v", tc.gain, dst)
		}
	}
}

func TestVoiceMemberVolumeIsolationAndConcurrency(t *testing.T) {
	v := &voiceClient{}
	v.volume.Store(200)
	v.memberVolumes.Store("a", 25)
	v.memberVolumes.Store("b", 0)
	if v.playbackVolume("a") != .5 || v.playbackVolume("b") != 0 || v.playbackVolume("unknown") != 2 {
		t.Fatal("member gain not independent or master not multiplied")
	}
	v.volume.Store(0)
	if v.playbackVolume("a") != 0 {
		t.Fatal("master mute bypassed")
	}
	v.volume.Store(200)
	if v.playbackVolume("a") != .5 {
		t.Fatal("master mute lost member gain")
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 1000 {
			v.playbackVolume("a")
			v.playbackVolume("b")
		}
	})
	for i := range 1000 {
		v.memberVolumes.Store("a", i%101)
		v.volume.Store(int32(i % 201))
	}
	wg.Wait()
	fresh := &voiceClient{}
	fresh.volume.Store(100)
	if fresh.playbackVolume("a") != 1 {
		t.Fatal("new session inherited old member volume")
	}
}

func voiceVolumeFixture() *desktop {
	a := chatVisualFixture()
	a.live, a.connected = true, true
	a.roomName = "很长的房间名称：夜の作業を続けよう"
	a.draft = "保留草稿"
	a.window = &testWindow{}
	a.voiceState = voiceUpdate{Joined: true, Microphone: true, SelfID: "k", Members: []voiceMember{
		{MemberID: "k", User: serverUser{ID: "k", Name: "K"}},
		{MemberID: "yuki", User: serverUser{ID: "yuki", Name: "雪"}, Microphone: true, Publishing: true},
		{MemberID: "ena", User: serverUser{ID: "ena", Name: "えななん · 一起完成今晚的新作品"}, Microphone: true},
	}}
	return a
}

func TestVoiceMemberVolumeNavigation(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := voiceVolumeFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTester(a.view, width, 640)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			click(t, tt, "打开房间语音面板")
			if _, ok := tt.Find("K，调整收听音量"); ok {
				t.Fatal("self gained volume control")
			}
			focusToolWithTab(t, tt, "雪，调整收听音量")
			tt.Key(0, ui.KeyEnter)
			tt.Frame()
			if a.voiceScreen != "member" || !tt.Focused("雪 的收听音量") {
				t.Fatal("member keyboard entry lost focus")
			}
			tt.Key(0, ui.KeyLeft)
			if a.voiceMemberVolumes["yuki"] != 95 {
				t.Fatal("5 percent keyboard step", a.voiceMemberVolumes)
			}
			tt.Key(0, ui.KeyHome)
			if a.voiceMemberVolumes["yuki"] != 0 {
				t.Fatal("home did not mute")
			}
			tt.Key(0, ui.KeyEnd)
			r, ok := tt.Find("雪 的收听音量")
			if !ok || r.W < 100 || r.X < 0 || r.X+r.W > float32(width) {
				t.Fatal("slider bounds", r)
			}
			tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
			if a.voiceMemberVolumes["yuki"] != 50 {
				t.Fatal("pointer volume", a.voiceMemberVolumes)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("voice-volume-%d", width))
			tt.Key(0, ui.KeyEscape)
			if !a.voiceOpen || a.voiceScreen != "" || !tt.Focused("雪，调整收听音量") {
				t.Fatal("member Escape lost parent/focus")
			}
			click(t, tt, "えななん · 一起完成今晚的新作品，调整收听音量")
			tt.Frame()
			if _, exists := a.voiceMemberVolumes["ena"]; exists {
				t.Fatal("member inherited other's volume")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("voice-volume-long-%d", width))
			click(t, tt, "返回通话")
			if !tt.Focused("えななん · 一起完成今晚的新作品，调整收听音量") {
				t.Fatal("back lost member focus")
			}
			click(t, tt, "雪，调整收听音量")
			tt.Frame()
			if a.voiceMemberVolumes["yuki"] != 50 {
				t.Fatalf("member volume reset on menu close: values=%v screen=%s texts=%v", a.voiceMemberVolumes, a.voiceScreen, tt.Texts())
			}
			a.voiceState.Members = slices.Delete(a.voiceState.Members, 1, 2)
			tt.Frame()
			if a.voiceScreen != "" || !tt.Focused("设备与音量  ›") {
				t.Fatal("departed member left stale menu/focus")
			}
			a.setVoiceMemberVolume("yuki", 75)
			if a.voiceMemberVolumes["yuki"] != 50 {
				t.Fatal("late departed slider updated volume")
			}
			tt.Key(0, ui.KeyEscape)
			if a.voiceOpen || a.draft != "保留草稿" {
				t.Fatal("close lost draft")
			}
			a.leaveVoice()
			if len(a.voiceMemberVolumes) != 0 {
				t.Fatal("leave retained volume preferences")
			}
		})
	}
}

func TestVoiceMemberVolumePlaybackBinding(t *testing.T) {
	a := voiceVolumeFixture()
	defer a.closeAccountFeatures()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := &voiceClient{ctx: ctx}
	v.volume.Store(200)
	a.voice = v
	defer func() { a.voice = nil }()
	a.voiceMember, a.voiceScreen = "yuki", "member"
	a.setVoiceMemberVolume("yuki", 35)
	if v.playbackVolume("yuki") != .7 || v.playbackVolume("ena") != 2 {
		t.Fatal("UI did not update correct playback")
	}
	a.toggleVoiceOutput()
	if v.playbackVolume("yuki") != 0 {
		t.Fatal("mute did not reach playback")
	}
	a.toggleVoiceOutput()
	if v.playbackVolume("yuki") != .35 {
		t.Fatal("unmute did not restore UI master")
	}
	cancel()
	a.setVoiceMemberVolume("yuki", 0)
	if v.playbackVolume("yuki") != .35 {
		t.Fatal("cancelled client accepted late gain")
	}
}

func TestVoiceMemberVolumeTouchShortWindowAndDisconnect(t *testing.T) {
	a := voiceVolumeFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTesterWith(a.view, 320, 320, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "打开房间语音面板")
	focusToolWithTab(t, tt, "雪，调整收听音量")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	r, ok := tt.Find("雪 的收听音量")
	if !ok || r.Y < 0 || r.Y+r.H > 320 {
		t.Fatal("short window slider not visible", r)
	}
	y := r.Y + r.H/2
	tt.FingerDown(r.X+6, y)
	tt.FingerMove(r.X+r.W-6, y)
	tt.FingerUp(r.X+r.W-6, y)
	if a.voiceMemberVolumes["yuki"] != 100 {
		t.Fatal("touch drag failed", a.voiceMemberVolumes)
	}
	tt.Key(0, ui.KeyLeft)
	if a.voiceMemberVolumes["yuki"] != 95 {
		t.Fatal("touch left keyboard unusable")
	}
	// Losing a call while the slider is focused must restore the call action.
	a.leaveVoice()
	tt.Frame()
	if a.voiceScreen != "" || !tt.Focused("加入语音") || len(a.voiceMemberVolumes) != 0 {
		t.Fatalf("disconnect lost focus or retained member state: screen=%s volumes=%v settings=%v call=%v request=%s", a.voiceScreen, a.voiceMemberVolumes, tt.Focused("设备与音量  ›"), tt.Focused("加入语音"), a.voiceControlFocus)
	}
	r, _ = tt.Find("加入语音")
	if r.Y < 0 || r.Y+r.H > 320 {
		t.Fatal("short window did not scroll to call action", r)
	}
}

func TestVoiceMemberVolumeTransition(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := voiceVolumeFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduce}})
			click(t, tt, "打开房间语音面板")
			tt.Advance(200 * time.Millisecond)
			before, _ := tt.Find("语音房间面板")
			click(t, tt, "雪，调整收听音量")
			tt.Frame()
			r, _ := tt.Find("雪 的收听音量")
			x, y := int(r.X+r.W-6), int(r.Y+r.H/2)
			start := tt.Image().RGBAAt(x, y)
			tt.Advance(75 * time.Millisecond)
			mid := tt.Image().RGBAAt(x, y)
			tt.Advance(150 * time.Millisecond)
			end := tt.Image().RGBAAt(x, y)
			if reduce && (start != end || mid != end) {
				t.Fatal("reduced motion faded content")
			}
			if !reduce && (start == mid || mid == end) {
				t.Fatal("missing intermediate opacity", start, mid, end)
			}
			after, _ := tt.Find("语音房间面板")
			if before != after {
				t.Fatal("member menu moved housing", before, after)
			}
		})
	}
}

func TestVoiceMemberDepartureKeepsOutputKeyFocus(t *testing.T) {
	a := voiceVolumeFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "打开房间语音面板")
	click(t, tt, "雪，调整收听音量")
	click(t, tt, "提高输出音量")
	a.voiceState.Members = slices.Delete(a.voiceState.Members, 1, 2)
	tt.Frame()
	if a.voiceScreen != "" || !tt.Focused("提高输出音量") {
		t.Fatal("departure stole fixed output key focus")
	}
	tt.Key(0, ui.KeyEnter)
	if a.voiceVolume != 120 {
		t.Fatal("output key no longer operable")
	}
}

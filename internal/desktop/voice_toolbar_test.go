package desktop

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestVoiceToolbarLayoutFocusAndStates(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := chatVisualFixture()
			defer a.closeAccountFeatures()
			a.live, a.connected = true, true
			a.roomName = "很长的房间名称：夜の作業を続けよう"
			a.draft = "保留草稿"
			a.window = &testWindow{}
			tt := ui.NewTester(a.view, width, 540)
			for _, state := range []struct {
				name  string
				value voiceUpdate
			}{
				{"idle", voiceUpdate{}},
				{"busy", voiceUpdate{Busy: true, Message: "正在加入语音会话…"}},
				{"listening", voiceUpdate{Joined: true}},
				{"microphone", voiceUpdate{Joined: true, Microphone: true}},
				{"error", voiceUpdate{Message: "麦克风连接中断，请重新开启"}},
			} {
				a.voiceState = state.value
				if a.voiceState.Joined {
					a.voiceState.Members = []voiceMember{{MemberID: "yuki", User: serverUser{ID: "yuki", Name: "雪"}, Microphone: true}}
					a.voiceState.JoinedAt = time.Now().Add(-65 * time.Second)
				}
				tt.Frame()
				tt.Move(float32(width-1), 539)
				tt.Advance(200 * time.Millisecond)
				for _, label := range []string{"打开房间语音面板", "窗口控制", "当前房间名称"} {
					r, ok := tt.Find(label)
					if !ok || r.W <= 0 || r.X+r.W > float32(width) {
						t.Fatal(state.name, label, r)
					}
				}
				if _, ok := tt.Find("快捷麦克风"); ok != state.value.Joined {
					t.Fatal("quick mic visibility", state.name, ok)
				}
				capturePrivateRound(t, tt, fmt.Sprintf("voice-%s-%d", state.name, width))
				click(t, tt, "打开房间语音面板")
				tt.Advance(200 * time.Millisecond)
				if !a.voiceOpen {
					t.Fatal("toolbar did not open panel")
				}
				panel, _ := tt.Find("语音房间面板")
				if panel.X < 0 || panel.Y < 40 || panel.X+panel.W > float32(width) || panel.Y+panel.H > 540 {
					t.Fatal("panel escapes", panel)
				}
				if state.name == "listening" {
					capturePrivateRound(t, tt, fmt.Sprintf("voice-panel-%d", width))
				}
				tt.Key(0, ui.KeyEscape)
				tt.Advance(200 * time.Millisecond)
				if a.voiceOpen || !tt.Focused("打开房间语音面板") {
					t.Fatal("Escape failed to restore header", state.name)
				}
				if a.draft != "保留草稿" {
					t.Fatal("voice changed composer")
				}
			}
			// Enter from the keyboard, and return from the panel's close button.
			tt.Key(0, ui.KeyEnter)
			tt.Advance(200 * time.Millisecond)
			click(t, tt, "关闭语音面板")
			tt.Advance(200 * time.Millisecond)
			if !tt.Focused("打开房间语音面板") {
				t.Fatal("close did not restore header")
			}
			if width > 768 {
				click(t, tt, "打开语音房间")
				tt.Advance(200 * time.Millisecond)
				tt.Key(0, ui.KeyEscape)
				tt.Advance(200 * time.Millisecond)
				if !tt.Focused("打开语音房间") {
					t.Fatal("account opener not restored")
				}
			} else {
				click(t, tt, "切换成员列表")
				tt.Advance(250 * time.Millisecond)
				click(t, tt, "打开语音房间")
				tt.Advance(200 * time.Millisecond)
				tt.Key(0, ui.KeyEscape)
				tt.Advance(200 * time.Millisecond)
				if !a.drawerOpen || !tt.Focused("打开语音房间") {
					t.Fatal("nested drawer voice focus lost")
				}
			}
		})
	}
}

func TestVoiceDeviceBackCancelAndShortWindow(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	a.live, a.voiceState.Busy = true, true
	tt := ui.NewTester(a.view, 360, 540)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click(t, tt, "打开房间语音面板")
	click(t, tt, "设备与音量  ›")
	entryFocus := "返回通话"
	if voiceInputSupported() {
		entryFocus = "选择麦克风"
	}
	if a.voiceScreen != "device" || !tt.Focused(entryFocus) {
		t.Fatal("device focus missing")
	}
	tt.Key(0, ui.KeyEscape)
	if !a.voiceOpen || a.voiceScreen != "" || !tt.Focused("设备与音量  ›") {
		t.Fatal("device Escape closed the whole panel")
	}
	click(t, tt, "取消连接")
	if a.voiceState.Busy || a.voiceState.Joined || !a.voiceOpen {
		t.Fatal("cancel did not return to idle panel")
	}
	if !tt.Focused("加入语音") {
		t.Fatal("cancel replaced the focused call control")
	}
	a.voiceState.Joined = true
	tt.Frame()
	if !tt.Focused("开启麦克风") {
		t.Fatal("connected state lost keyboard focus")
	}
	a.voiceState.Joined = false
	tt.Frame()
	if !tt.Focused("加入语音") {
		t.Fatal("disconnect lost keyboard focus")
	}
	a.setVoiceVolume(60)
	tt.Frame()
	click(t, tt, "静音输出")
	if a.voiceVolume != 0 {
		t.Fatal("output did not mute")
	}
	click(t, tt, "恢复收听")
	if a.voiceVolume != 60 {
		t.Fatal("mute discarded listening volume", a.voiceVolume)
	}
	a.setVoiceVolume(200)
	tt.Frame()
	click(t, tt, "提高输出音量")
	if a.voiceVolume != 200 || !tt.Focused("提高输出音量") {
		t.Fatal("endpoint changed volume or focus")
	}
	tt.SetSize(320, 280)
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	for i := 0; i < 15 && !tt.Focused("提高输出音量"); i++ {
		tt.Key(0, ui.KeyTab)
	}
	if !tt.Focused("提高输出音量") {
		t.Fatal("short panel lost output controls")
	}
	r, _ := tt.Find("提高输出音量")
	if r.Y < 0 || r.Y+r.H > 280 {
		t.Fatal("keyboard did not scroll output control into view", r)
	}
	capturePrivateRound(t, tt, "voice-short-keyboard")
	tt.Key(0, ui.KeyEscape)
	if a.voiceOpen || !tt.Focused("打开房间语音面板") {
		t.Fatalf("reduced motion Escape failed: open=%v focused=%v return=%q wasOpen=%v restore=%v", a.voiceOpen, tt.Focused("打开房间语音面板"), a.voiceReturn, a.voiceWasOpen, a.voiceRestore)
	}
}

func TestVoiceQuickMicWaitsForBackend(t *testing.T) {
	a := newDesktop()
	defer a.closeAccountFeatures()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := &voiceClient{ctx: ctx, commands: make(chan voiceCommand, 4)}
	a.voice, a.voiceState = v, voiceUpdate{Joined: true}
	defer func() { a.voice = nil }()
	tt := ui.NewTester(a.view, 760, 540)
	for _, on := range []bool{true, false} {
		click(t, tt, "快捷麦克风")
		select {
		case command := <-v.commands:
			want := "mute"
			if on {
				want = "unmute"
			}
			if command.kind != want {
				t.Fatal(command.kind, want)
			}
		case <-time.After(time.Second):
			t.Fatal("microphone command missing")
		}
		if !a.voiceState.Busy || a.voiceState.Microphone == on {
			t.Fatal("UI guessed backend success")
		}
		click(t, tt, "快捷麦克风")
		if len(v.commands) != 0 {
			t.Fatal("busy microphone accepted repeated input")
		}
		a.voiceState.Busy, a.voiceState.Microphone = false, on
		tt.Frame()
	}
}

func TestVoiceElapsedBoundaries(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		seconds int
		want    string
	}{{-5, "00:00"}, {65, "01:05"}, {3599, "59:59"}, {3600, "1:00:00"}, {90061, "25:01:01"}} {
		if got := voiceElapsed(voiceUpdate{Joined: true, JoinedAt: now.Add(-time.Duration(tc.seconds) * time.Second)}, now); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	if voiceElapsed(voiceUpdate{Joined: true}, now) != "--:--" || voiceElapsed(voiceUpdate{}, now) != "--:--" {
		t.Fatal("unknown elapsed time")
	}
}

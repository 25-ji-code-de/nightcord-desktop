package desktop

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestVoiceInputIdentityAndRemoval(t *testing.T) {
	list := func() ([]voiceInput, error) {
		return []voiceInput{{ID: "usb-a", Label: "麦克风", index: 2}, {ID: "usb-b", Label: "麦克风", index: 0}}, nil
	}
	if got, err := resolveVoiceInput("usb-a", list); err != nil || got != 2 {
		t.Fatal("device reorder lost identity", got, err)
	}
	if _, err := resolveVoiceInput("disconnected", list); err == nil {
		t.Fatal("missing microphone fell back to another device")
	}
	fail := func() ([]voiceInput, error) { return nil, errors.New("unavailable") }
	if _, err := resolveVoiceInput("usb-a", fail); err == nil {
		t.Fatal("enumeration error was hidden")
	}
	if got, err := resolveVoiceInput("", fail); err != nil || got != 0xffffffff {
		t.Fatal("default requires enumeration", got, err)
	}
}

func voiceDeviceFixture() *desktop {
	a := voiceVolumeFixture()
	a.voiceDevices.list = func() ([]voiceInput, error) {
		return []voiceInput{{ID: "usb", Label: "USB 麦克风"}, {ID: "headset", Label: "耳机麦克风 · 一起完成今晚的新作品"}}, nil
	}
	return a
}

func waitVoiceInputs(t *testing.T, a *desktop, tt *ui.Tester) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); a.voiceDevices.pending != nil; {
		if time.Now().After(deadline) {
			t.Fatal("device enumeration timed out")
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
}

func TestVoiceInputNavigation(t *testing.T) {
	for _, width := range []int{320, 360, 760, 1200} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			a := voiceDeviceFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTesterWith(a.view, width, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			click(t, tt, "打开房间语音面板")
			focusToolWithTab(t, tt, "设备与音量  ›")
			tt.Key(0, ui.KeyEnter)
			waitVoiceInputs(t, a, tt)
			if !tt.Focused("选择麦克风") {
				t.Fatal("device entry did not focus selector")
			}
			capturePrivateRound(t, tt, fmt.Sprintf("voice-device-%d", width))
			tt.Key(0, ui.KeyEnter)
			capturePrivateRound(t, tt, fmt.Sprintf("voice-device-options-%d", width))
			tt.Key(0, ui.KeyEscape)
			if a.voiceScreen != "device" || !tt.Focused("选择麦克风") {
				t.Fatal("select Escape left device page")
			}
			tt.Key(0, ui.KeyEnter)
			tt.Key(0, ui.KeyEnd)
			tt.Key(0, ui.KeyEnter)
			if a.voiceDevices.selected.ID != "headset" {
				t.Fatal("selected wrong microphone", a.voiceDevices.selected)
			}
			capturePrivateRound(t, tt, fmt.Sprintf("voice-device-selected-%d", width))
			tt.Key(0, ui.KeyEscape)
			if a.voiceScreen != "" || !a.voiceOpen || !tt.Focused("设备与音量  ›") {
				t.Fatal("device Escape lost parent focus")
			}
			click(t, tt, "设备与音量  ›")
			waitVoiceInputs(t, a, tt)
			if a.voiceDevices.selected.ID != "headset" {
				t.Fatal("navigation lost selection")
			}
			click(t, tt, "返回通话")
			tt.Key(0, ui.KeyEscape)
			if a.voiceOpen || a.draft != "保留草稿" {
				t.Fatal("closing device changed draft")
			}
		})
	}
}

func TestVoiceInputRefreshFailureAndStaleResult(t *testing.T) {
	a := voiceDeviceFixture()
	defer a.closeAccountFeatures()
	tt := ui.NewTesterWith(a.view, 320, 320, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	click(t, tt, "打开房间语音面板")
	focusToolWithTab(t, tt, "设备与音量  ›")
	tt.Key(0, ui.KeyEnter)
	waitVoiceInputs(t, a, tt)
	r, _ := tt.Find("选择麦克风")
	if r.Y < 0 || r.Y+r.H > 320 {
		t.Fatal("selector not scrolled into short window", r)
	}
	tt.FingerDown(r.X+r.W/2, r.Y+r.H/2)
	tt.FingerUp(r.X+r.W/2, r.Y+r.H/2)
	click(t, tt, "USB 麦克风")
	if a.voiceDevices.selected.ID != "usb" {
		t.Fatal("touch menu did not choose input")
	}
	a.voiceDevices.list = func() ([]voiceInput, error) { return nil, errors.New("device query failed") }
	a.refreshVoiceInputs()
	waitVoiceInputs(t, a, tt)
	if a.voiceDevices.err == nil || len(a.voiceDevices.inputs) != 2 || a.voiceDevices.selected.ID != "usb" {
		t.Fatal("failed refresh lost working list or selection")
	}
	a.voiceDevices.list = func() ([]voiceInput, error) { return nil, nil }
	a.refreshVoiceInputs()
	waitVoiceInputs(t, a, tt)
	if a.voiceDevices.selected.ID != "usb" {
		t.Fatal("removal silently chose another microphone")
	}
	if !slices.Contains(tt.Texts(), "USB 麦克风（不可用）") {
		t.Fatal("missing device not explained", tt.Texts())
	}
	block := make(chan struct{})
	a.voiceDevices.list = func() ([]voiceInput, error) { <-block; return []voiceInput{{ID: "late", Label: "Late"}}, nil }
	a.refreshVoiceInputs()
	old := a.voiceDevices.pending
	tt.Key(0, ui.KeyEscape)
	close(block)
	<-old // Enumeration can finish after navigation, without touching UI state.
	tt.Frame()
	if a.voiceDevices.pending != nil || len(a.voiceDevices.inputs) != 0 {
		t.Fatal("late enumeration entered another page")
	}
}

func TestVoiceInputChangeCancelsPendingCapture(t *testing.T) {
	a := voiceDeviceFixture()
	defer a.closeAccountFeatures()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mic, stop := context.WithCancel(ctx)
	v := &voiceClient{ctx: ctx, commands: make(chan voiceCommand, 4), micCancel: stop}
	a.voice = v
	defer func() { a.voice = nil }()
	a.voiceOpen, a.voiceScreen = true, "device"
	a.voiceState.Microphone, a.voiceState.Busy = false, true
	a.selectVoiceInput(voiceInput{ID: "usb", Label: "USB 麦克风"})
	if mic.Err() == nil {
		t.Fatal("selection did not immediately cancel capture")
	}
	select {
	case command := <-v.commands:
		if command.kind != "mute" {
			t.Fatal("selection opened a microphone")
		}
	case <-time.After(time.Second):
		t.Fatal("selection did not enqueue mute")
	}
	a.voiceScreen = ""
	a.selectVoiceInput(voiceInput{ID: "late"})
	if a.voiceDevices.selected.ID != "usb" {
		t.Fatal("unmounted selector changed selection")
	}
}

func TestVoiceInputRejectsCancelledUnmute(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v := &voiceClient{ctx: ctx, micGeneration: 2, capture: func(context.Context, string, func([]int16) error, func()) error {
		t.Error("cancelled command opened capture")
		return nil
	}}
	if err := v.startPublisher("old-device", 1); !errors.Is(err, context.Canceled) {
		t.Fatal("old command not cancelled", err)
	}
	cancel()
	if err := v.startPublisher("new-device", 2); !errors.Is(err, context.Canceled) {
		t.Fatal("closed call opened capture", err)
	}
}

func TestVoiceInputMenuMotion(t *testing.T) {
	for _, reduce := range []bool{false, true} {
		t.Run(fmt.Sprint(reduce), func(t *testing.T) {
			a := voiceDeviceFixture()
			defer a.closeAccountFeatures()
			tt := ui.NewTesterWith(a.view, 760, 640, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: reduce}})
			click(t, tt, "打开房间语音面板")
			tt.Advance(200 * time.Millisecond)
			before, _ := tt.Find("语音房间面板")
			click(t, tt, "设备与音量  ›")
			tt.Frame()
			r, _ := tt.Find("选择麦克风")
			x, y := int(r.X+2), int(r.Y+r.H/2)
			start := tt.Image().RGBAAt(x, y)
			tt.Advance(75 * time.Millisecond)
			mid := tt.Image().RGBAAt(x, y)
			tt.Advance(150 * time.Millisecond)
			end := tt.Image().RGBAAt(x, y)
			if reduce && (start != end || mid != end) {
				t.Fatal("reduced motion faded device page")
			}
			if !reduce && (start == mid || mid == end) {
				t.Fatal("device page has no intermediate fade", start, mid, end)
			}
			after, _ := tt.Find("语音房间面板")
			if before != after {
				t.Fatal("device navigation moved housing", before, after)
			}
		})
	}
}

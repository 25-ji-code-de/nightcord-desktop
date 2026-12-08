//go:build !windows && !linux

package desktop

import (
	"context"
	"errors"
)

// Windows and Linux support native voice devices. Other hosts can build and
// exercise the protocol/UI without pretending to capture or play real audio.
var errVoicePlatform = errors.New("此平台尚未支持语音设备，请使用 Windows 或 Linux 客户端")

func capturePCM(context.Context, string, func([]int16) error, func()) error { return errVoicePlatform }
func playPCM(context.Context, <-chan []int16, func() float64) error         { return errVoicePlatform }

func listVoiceInputs() ([]voiceInput, error) { return nil, errVoicePlatform }
func voiceInputSupported() bool              { return false }

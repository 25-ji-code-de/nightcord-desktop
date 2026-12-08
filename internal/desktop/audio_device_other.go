//go:build !windows && !linux

package desktop

import "errors"

func openAttachmentAudio(string, string) (attachmentAudioDevice, error) {
	return nil, errors.New("当前平台不支持音频播放，可打开原文件")
}
func attachmentAudioSupported() bool { return false }

//go:build !windows

package desktop

import "errors"

func openAttachmentAudio(string, string) (attachmentAudioDevice, error) {
	return nil, errors.New("音频播放需要 Windows 客户端，可打开原文件")
}
func attachmentAudioSupported() bool { return false }

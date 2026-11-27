//go:build windows

package desktop

func openAttachmentAudio(path, format string) (attachmentAudioDevice, error) {
	return newStreamAudioDevice(path, format)
}
func attachmentAudioSupported() bool { return true }

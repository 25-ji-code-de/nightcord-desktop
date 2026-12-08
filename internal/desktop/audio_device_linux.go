//go:build linux

package desktop

// MyGo supplies native PulseAudio (including PipeWire-Pulse) output with
// ALSA fallback. Reuse the checked streaming decoder and desktop lifecycle.
func openAttachmentAudio(path, format string) (attachmentAudioDevice, error) {
	return newStreamAudioDevice(path, format)
}
func attachmentAudioSupported() bool { return true }

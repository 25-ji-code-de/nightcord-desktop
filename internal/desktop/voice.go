package desktop

func (a *desktop) joinVoice() {
	if !a.live || a.client == nil || !a.connected {
		a.voiceState.Message = "请先连接文字聊天，再加入语音。"
		return
	}
	if a.voiceState.Busy || a.voiceState.Joined {
		return
	}
	a.resetVoiceMemberVolumes()
	a.voiceState = voiceUpdate{Busy: true, Message: "正在加入语音会话…"}
	var client *voiceClient
	client = newVoiceClient(a.client, func(update voiceUpdate) {
		a.post(func() {
			if a.voice == client {
				if a.voiceJoined != update.Joined {
					if update.Joined {
						a.entryEffect("join")
					} else {
						a.entryEffect("quit")
					}
				}
				if !update.Joined {
					a.resetVoiceMemberVolumes()
				}
				a.voiceState = update
				a.voiceJoined = update.Joined
				a.voiceMuted = !update.Microphone
			}
		})
	})
	client.volume.Store(int32(a.voiceVolume))
	a.voice = client
	go client.run()
}

func (a *desktop) leaveVoice() {
	if a.voice != nil {
		a.voice.close()
		a.voice = nil
	}
	if a.voiceJoined {
		a.entryEffect("quit")
	}
	a.voiceJoined = false
	a.voiceMuted = true
	a.voiceSpeaking = false
	a.resetVoiceMemberVolumes()
	a.voiceState = voiceUpdate{Message: "已离开语音"}
}

func (a *desktop) toggleMicrophone() {
	if a.voice == nil || a.voiceState.Busy {
		return
	}
	a.voice.microphone(!a.voiceState.Microphone, a.voiceDevices.selected.ID)
	a.voiceState.Busy = true
}

func (a *desktop) setVoiceVolume(value int) {
	a.voiceVolume = max(0, min(200, value))
	if a.voice != nil {
		a.voice.volume.Store(int32(a.voiceVolume))
	}
}

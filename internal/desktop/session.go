package desktop

func (a *desktop) connect() {
	a.publicHistory = publicHistoryState{}
	a.folds = messageFolds{}
	a.publicSuspended = false
	a.welcomeShown = false
	a.activity = roomActivity{}
	a.resetAlertFeedback()
	if a.connecting {
		return
	}
	client, err := newChatClient(a.serverURL, "https://nightcord.de5.net", a.nickname, a.roomName, a.accessToken)
	if err != nil {
		a.connectionError = err.Error()
		return
	}
	if a.client != nil {
		a.client.close()
	}
	if a.voice != nil {
		a.leaveVoice()
	}
	a.persist()
	if a.oauth == nil {
		client.restoreCookies(a.guestSessions[a.serverURL].Cookies)
	}
	if a.oauth != nil {
		client.refreshToken = a.oauth.access
		client.rejectToken = a.oauth.rejectAccess
		client.acceptToken = a.oauth.acceptedAccess
	}
	if a.pass != nil && (a.pass.oauth != a.oauth || a.pass.server != client.base) {
		a.closeAccountFeatures()
	}
	if a.pass != nil && a.activeScope == scopeKey(a.serverURL, a.roomName, a.pass.profile.ID) {
		for _, m := range a.messages {
			if !m.system {
				client.historyCursor = max(client.historyCursor, int64(m.id))
			}
		}
	}
	a.client = client
	a.live = true
	a.connecting = true
	a.connected = false
	a.sending = false
	a.connectionError = ""
	a.members = []member{memberFor(serverUser{ID: "pending", Name: a.nickname})}
	a.knownMembers = nil
	a.resetVisibility()
	client.start()
	go func() {
		for e := range client.events {
			a.post(func() {
				if a.client == client {
					a.receive(e)
				}
			})
		}
	}()
}

// The web leaves the official room before entering a managed room. Keep its
// draft/history and the account-wide DM watcher, but stop presence and retries.
func (a *desktop) suspendPublicRoom() {
	if !a.live || a.client == nil {
		return
	}
	client := a.client
	a.client = nil // queued events from this connection are no longer current
	client.close()
	a.publicSuspended = true
	a.connected, a.connecting, a.sending = false, false, false
	a.sendSequence++
	a.resetVisibility()
	a.resetAlertFeedback()
	if a.voice != nil {
		a.leaveVoice()
	}
}

func (a *desktop) returnToOfficialRoom() {
	if a.managedChat.auth != nil {
		a.closeManagedChat()
	}
	if a.publicSuspended {
		a.connect()
	}
}

package desktop

import "time"

func (a *desktop) receive(e serverEvent) {
	switch e.Type {
	case "room:history":
		a.acceptPublicHistory(e)
		return
	case "room:visibility":
		if len(a.members) > 0 && e.UserID == a.members[0].id && validVisibility(e.Visibility) {
			a.visibility.value = e.Visibility
			a.visibility.pending = ""
			a.visibility.problem = ""
			a.visibility.sequence++
		}
		return
	case "voice:state":
		if e.Snapshot != nil {
			if a.voice != nil {
				go a.voice.enqueue(voiceCommand{kind: "snapshot", snapshot: e.Snapshot})
			}
			return
		}
	case "guest-cookies":
		a.guestSessions[a.serverURL] = savedGuest{Nickname: a.nickname, Cookies: e.Cookies}
		a.persist()
		return
	case "connection-error":
		a.publicHistory.loading = false
		a.publicHistory.request = ""
		a.resetAlertFeedback()
		a.connected = false
		a.connecting = false
		a.sending = false
		a.connectionError = e.Error
		a.resetVisibility()
		if len(a.members) > 1 {
			a.members = a.members[:1]
		}
		return
	}
	if e.Error != "" {
		a.receivePublicError(e)
		return
	}
	a.receivePublicIdentity(e)
	if e.Ready {
		a.publicRoomReady()
	}
	a.receivePublicPresence(e)
	if e.Message != "" && (e.Name == "系统" || e.User.Name == "系统") && !a.devFeatures {
		a.systemNotice(e.Message)
		return
	}
	if e.Message != "" && e.Timestamp > 0 {
		a.receivePublicMessage(e)
	}
}

func (a *desktop) receivePublicError(e serverEvent) {
	a.sending = false
	a.connectionError = e.Error
	if e.Type == "auth-error" {
		a.activity = roomActivity{}
		a.closeAccountFeatures()
		a.connected = false
		a.connecting = false
		a.loginOpen = true
		a.authError = e.Error
		if a.client != nil {
			a.client.close()
			a.client = nil
		}
	}
}

func (a *desktop) receivePublicIdentity(e serverEvent) {
	if e.Type == "session" && e.User.ID != "" {
		a.bindAccountFeatures(e.User)
		if validVisibility(e.Visibility) {
			a.visibility.value = e.Visibility
		}
		me := memberFor(e.User)
		if len(a.members) == 0 {
			a.members = append(a.members, me)
		} else {
			a.members[0] = me
		}
		a.activateIdentity(me.id)
		a.nickname = me.name
		a.loginOpen = false
	}
	if e.Type == "room:members" {
		a.knownMembers = nil
		seen := map[string]bool{}
		for _, user := range e.Users {
			if user.ID != "" && user.Authenticated && !seen[user.ID] {
				a.knownMembers = append(a.knownMembers, memberFor(user))
				seen[user.ID] = true
			}
		}
	}
}

func (a *desktop) publicRoomReady() {
	if !a.connected {
		a.observePresence(true)
		if a.devFeatures {
			a.addActivity("提示: 聊天记录会被保存。账号标记表示通过 SEKAI Pass 验证；访客昵称不代表经过验证的账号身份。", "system", "welcome:0")
			a.addActivity("提示: 点击头像或成员可查看其身份和个性签名；点击你的昵称可管理登录和资料。", "system", "welcome:1")
			a.addActivity("欢迎来到聊天室: "+a.publicRoomName(), "system", "welcome:2")
		} else if !a.welcomeShown {
			a.welcomeShown = true
			a.systemNotice("警告: 此聊天室的参与者是互联网上的随机用户。用户名未经认证，任何人都可以冒充任何人。聊天记录将被保存。")
			a.systemNotice("提示: 点击头像或成员可查看其身份和个性签名；点击左侧在线用户列表中你的昵称可管理登录和资料。")
			a.systemNotice("欢迎来到聊天室: " + a.roomName)
		}
		a.entryEffect("enter")
	}
	if a.publicHistory.moreAfter {
		a.requestPublicHistory(false)
	}
	a.connected = true
	a.connecting = false
	a.connectionError = ""
	a.list.ScrollToEnd()
	a.persist()
}

func (a *desktop) receivePublicPresence(e serverEvent) {
	if e.Joined != "" || e.Type == "profile" {
		m := memberFor(e.User)
		found := false
		for i := range a.members {
			if a.members[i].id == m.id {
				a.members[i] = m
				found = true
				break
			}
		}
		if !found {
			a.members = append(a.members, m)
		}
	}
	if e.Quit != "" {
		for i := len(a.members) - 1; i > 0; i-- {
			if a.members[i].id == e.UserID {
				a.members = append(a.members[:i], a.members[i+1:]...)
			}
		}
	}
	if a.connected {
		if e.Silent {
			id := e.UserID
			if e.User.ID != "" {
				id = e.User.ID
			}
			delete(a.alerts.transitions, id)
			if e.Quit != "" {
				delete(a.alerts.presence, id)
			} else if a.alerts.presence != nil {
				a.alerts.presence[id] = memberFor(e.User)
			}
		}
		a.observePresence(false)
	}
}

func (a *desktop) receivePublicMessage(e serverEvent) {
	if a.publicHistory.moreAfter {
		a.publicHistory.buffer = append(a.publicHistory.buffer, e)
		return
	}
	if a.client != nil {
		a.client.mu.Lock()
		a.client.historyCursor = max(a.client.historyCursor, e.Timestamp)
		a.client.mu.Unlock()
	}
	acknowledged := a.acknowledgePublicSend(e)
	for _, m := range a.messages {
		if m.id == int(e.Timestamp) {
			return
		}
	}
	user := e.User
	if user.Name == "" {
		user.Name = e.Name
	}
	author, body, sender, role := a.decodePublicMessage(user, e.Message)
	if len(a.members) > 0 && e.User.ID == a.members[0].id && e.Message == a.aiPendingWire {
		for i := range a.messages {
			if a.messages[i].id == a.aiPreviewID {
				a.messages = append(a.messages[:i], a.messages[i+1:]...)
				break
			}
		}
		a.aiPendingWire = ""
	}
	when := time.UnixMilli(e.Timestamp)
	mentions, everyone := a.messageMentions(e.Message)
	a.messages = append(a.messages, message{id: int(e.Timestamp), author: author, sender: sender, role: role, when: when.Format("15:04:05"), date: when.Format("2006-01-02"), body: body, mentions: mentions, everyone: everyone})
	if a.connected {
		m := a.messages[len(a.messages)-1]
		reasons := a.messageAlertReasons(m)
		if e.Repeated {
			reasons = nil
		}
		a.noteReadingArrival(m, reasons)
		a.deliverAlert(a.alertScopeFor("chat", a.roomName), "chat", m.id, m.author.name, m.body, reasons)
	}
	if readingNearBottom(&a.list, &a.reading) {
		a.list.ScrollToEnd()
	}
	if a.connected {
		a.persist()
	}
	if acknowledged {
		a.startAI(detectAI(e.Message))
	}
}

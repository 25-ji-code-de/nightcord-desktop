package desktop

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"time"
	"unicode/utf16"
)

func utf16Length(text string) int {
	length := 0
	for _, r := range text {
		length++
		if r > 0xffff {
			length++
		}
	}
	return length
}
func (a *desktop) post(fn func()) {
	select {
	case <-a.stop:
		return
	case a.updates <- fn:
	}
	a.servicesMu.RLock()
	services := a.services
	a.servicesMu.RUnlock()
	services.Invalidate()
}
func (a *desktop) shutdown() {
	if a.dmConfig.cancel != nil {
		a.dmConfig.cancel()
	}
	a.stopOnce.Do(func() {
		a.background.quitting = true
		a.closeDesktopIntegration()
		if a.localMedia.cancel != nil {
			a.localMedia.cancel()
		}
		if a.background.tray != nil {
			a.background.tray.Destroy()
			a.background.tray = nil
		}
		a.systemNotices.closing = true
		a.resetSystemNoticeDelivery()
		a.clearUpload()
		a.clearFileDownloads()
		a.clearImageAnimation()
		a.clearImageMedia()
		audio := a.attachmentAudio
		a.clearAttachmentAudio()
		if audio != nil {
			select {
			case <-audio.done:
			case <-time.After(2 * time.Second):
			}
		}
		a.resetAlertFeedback()
		a.drainDMReads()
		a.cancelOAuth()
		a.closeAccountFeatures()
		if a.browser != nil {
			a.browser.close()
			a.browser = nil
		}
		a.captureReading()
		a.persist()
		close(a.stop)
		if a.aiCancel != nil {
			a.aiCancel()
		}
		if a.voice != nil {
			a.voice.close()
		}
		if a.client != nil {
			a.client.close()
		}
	})
}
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
func avatarColor(name string) ui.Color {
	colors := []string{"#D42F85", "#8062CD", "#00B8A5", "#E362A6", "#7C3AED", "#00B453", "#DD3135", "#9A559B"}
	hash := uint32(2166136261)
	for _, ch := range utf16.Encode([]rune("nightcord:" + name)) {
		hash ^= uint32(ch)
		hash *= 16777619
	}
	return ui.Hex(colors[hash&7])
}
func memberFor(user serverUser) member {
	name := user.Name
	if name == "" {
		name = user.Username
	}
	if name == "" {
		name = "访客"
	}
	return member{id: user.ID, name: name, initial: strings.ToUpper(string([]rune(name)[0])), color: avatarColor(name), profile: user}
}
func (a *desktop) receive(e serverEvent) {
	if e.Type == "room:history" {
		a.acceptPublicHistory(e)
		return
	}
	if e.Type == "connection-error" {
		a.publicHistory.loading = false
		a.publicHistory.request = ""
	}

	if e.Type == "room:visibility" {
		if len(a.members) > 0 && e.UserID == a.members[0].id && validVisibility(e.Visibility) {
			a.visibility.value = e.Visibility
			a.visibility.pending = ""
			a.visibility.problem = ""
			a.visibility.sequence++
		}
		return
	}
	if e.Type == "voice:state" && e.Snapshot != nil {
		if a.voice != nil {
			go a.voice.enqueue(voiceCommand{kind: "snapshot", snapshot: e.Snapshot})
		}
		return
	}
	if e.Type == "guest-cookies" {
		a.guestSessions[a.serverURL] = savedGuest{Nickname: a.nickname, Cookies: e.Cookies}
		a.persist()
		return
	}
	if e.Type == "connection-error" {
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
		return
	}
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

	if e.Ready {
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
	if e.Message != "" && (e.Name == "系统" || e.User.Name == "系统") && !a.devFeatures {
		a.systemNotice(e.Message)
		return
	}
	if e.Message != "" && e.Timestamp > 0 {
		if a.publicHistory.moreAfter {
			a.publicHistory.buffer = append(a.publicHistory.buffer, e)
			return
		}
		if a.client != nil {
			a.client.mu.Lock()
			a.client.historyCursor = max(a.client.historyCursor, e.Timestamp)
			a.client.mu.Unlock()
		}
		acknowledged := a.connected && a.sending && len(a.members) > 0 && e.User.ID == a.members[0].id && e.Message == a.pendingMessage
		if acknowledged {
			a.sending = false
			if a.draft == a.pendingDraft {
				a.draft = ""
				a.completion = completionState{}
				a.draftMentions = make(map[string]string)
			}
		}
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
}
func (a *desktop) loginDialog(c *ui.Context) {
	a.dialog(c, "login", &a.loginOpen, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(10, 8, 18, .65))
		width, height := c.Size()
		panel.Label("加入 Nightcord").Width(min(float32(478), width-32)).MaxHeight(height - 32).Padding(48).Radius(a.radius(24)).Background(a.colors.navigation).Transition(profileMotion()).Children(func() {
			ui.Column(c).FillWidth().Gap(16).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons["channel"]).Size(60, 60).Margin(0, 0, 8, 0)
				ui.Text(c, "Nightcord").FontSize(24).FontWeight(700)
				ui.Text(c, "请输入你的昵称以加入").FontSize(14).TextColor(a.theme.TextMuted)
				ui.TextInput(c, &a.nickname).Label("昵称").Placeholder("昵称").FillWidth().Height(50).Disabled(a.authBusy || a.oauth != nil).OnSubmit(func() {
					if !a.authBusy && a.oauth == nil {
						a.connect()
					}
				})
				if a.connectionError != "" {
					ui.Text(c, a.connectionError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
				}
				label := "进入 Nightcord"
				if a.connecting {
					label = "正在连接…"
				}
				if a.oauth != nil {
					label = "恢复 SEKAI Pass 连接"
				}
				ui.PrimaryButton(c, label).FillWidth().Height(48).Disabled(a.connecting || a.authBusy || a.oauth == nil && strings.TrimSpace(a.nickname) == "").OnClick(a.connect)
				ui.Button(c, "使用 SEKAI Pass 登录").FillWidth().Height(44).Disabled(a.authBusy).OnClick(func() { a.startOAuth(c) })
				ui.Button(c, "在系统浏览器中登录").FillWidth().Height(32).Disabled(a.authBusy && a.authFlow == nil).OnClick(func() { a.startOAuthMode(c, true) })
				if a.authCancel != nil {
					ui.Button(c, "取消登录").OnClick(a.cancelOAuth)
				} else if a.oauth != nil {
					ui.Button(c, "退出 SEKAI Pass").Disabled(a.authBusy).OnClick(a.logoutOAuth)
				}
				if a.authStatus != "" {
					ui.Text(c, a.authStatus).FontSize(12).TextColor(a.theme.TextMuted)
				}
				if a.authError != "" {
					ui.Text(c, a.authError).FontSize(12).TextColor(ui.Hex("#FFADB7"))
				}
			})
		})
	})
}

func (a *desktop) connectionLabel() string {
	if a.connecting {
		return "连接中…"
	}
	if a.connected {
		return ""
	}
	if a.live {
		return "连接已断开"
	}
	return ""
}

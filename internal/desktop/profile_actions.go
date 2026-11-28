package desktop

import (
	"strings"
)

func (a *desktop) canRefreshProfile() bool {
	if a.managedChat.auth != nil {
		return a.managedChat.auth == a.pass && a.managedChat.ready && a.managedChat.conn != nil && a.managedChat.conn.refresh != nil
	}
	return a.connected && a.client != nil && a.client.refreshNow != nil && a.client.refreshToken != nil
}
func (a *desktop) refreshProfile() {
	if !a.canRefreshProfile() {
		return
	}
	if d := &a.managedChat; d.auth != nil {
		select {
		case d.conn.refresh <- struct{}{}:
		default:
		}
		return
	}
	n := a.client
	n.mu.Lock()
	conn, ready := n.conn, n.ready
	n.mu.Unlock()
	if conn == nil || !ready {
		return
	}
	select {
	case n.refreshNow <- conn:
	default:
	}
}
func (a *desktop) openGuestName() {
	if !a.ownProfile(a.profile) || a.profile.profile.Authenticated || a.oauth != nil || a.connecting {
		return
	}
	a.profileOpen = false
	a.profileView.nameOpen = true
	a.profileView.name = a.profile.name
	a.profileView.nameError = ""
	a.profileView.nameErrorSequence = 0
	a.profileView.nameOwner = a.profile.id
	a.profileView.nameServer = a.serverURL
}
func (a *desktop) saveGuestName() {
	p := &a.profileView
	if a.oauth != nil || a.pass != nil || a.serverURL != p.nameServer || len(a.members) == 0 || a.members[0].id != p.nameOwner {
		a.guestNameError("身份已变化，请重新打开资料。")
		return
	}
	if a.connecting {
		a.guestNameError("正在连接，请稍后重试。")
		return
	}
	name := strings.TrimSpace(p.name)
	if name == "" {
		a.guestNameError("请输入昵称")
		return
	}
	if utf16Length(name) > 32 {
		a.guestNameError("昵称太长了，请控制在 32 个字符以内")
		return
	}
	if name == a.nickname {
		p.nameOpen = false
		return
	}
	a.nickname = name
	// Reconnect with the existing signed guest cookie, just like main setUser.
	// Preserve drafts/history through the unchanged server/room/identity scope.
	a.captureReading()
	saved := a.guestSessions[a.serverURL]
	saved.Nickname = name
	a.guestSessions[a.serverURL] = saved
	a.persist()
	p.nameOpen = false
	if a.live {
		a.connect()
	} else {
		a.members[0] = memberFor(serverUser{ID: p.nameOwner, Name: name})
	}
}
func (a *desktop) guestNameError(message string) {
	a.profileView.nameError = message
	a.profileView.nameErrorSequence++
	if a.profileView.nameFocusInput {
		a.profileView.nameInput.Focus()
	}
}

package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// Shared rendering must retain the room owning each action after the build
// scope ends. Public history/drafts remain separate from managed-room state.
type messageRenderScope struct {
	auth *passSession
	room string
	dm   string
	seq  int64
}

func (s *messageRenderScope) valid(a *desktop) bool {
	if s != nil && s.dm != "" {
		cv := a.dmSelected()
		return a.panel == "dm" && a.pass == s.auth && a.dm.auth == s.auth && a.dm.mode != "off" && cv != nil && cv.ID == s.dm && !cv.Hidden
	}
	return s == nil || a.panel == "room-chat" && a.pass == s.auth && a.managedChat.auth == s.auth && a.managedChat.room.ID == s.room && a.managedChat.ready && !a.managedChat.blocked && !a.managedChat.visibilityRequired
}
func (a *desktop) managedMessageBody(c *ui.Context, m dmMessage) {
	previous := a.messageScope
	a.messageScope = &messageRenderScope{auth: a.managedChat.auth, room: a.managedChat.room.ID, seq: m.Seq}
	defer func() { a.messageScope = previous }()
	body := m.Text
	if m.ReplyTo > 0 {
		body = fmt.Sprintf("<$SEKAI:Reply::%d> %s", m.ReplyTo, body)
	}
	ui.Column(c).Label(fmt.Sprintf("用户房消息正文 %d", m.Seq)).FillWidth().MinWidth(0).Children(func() { a.messageBody(c, body) })
}
func (a *desktop) messageRevealKey(key string) string {
	if s := a.messageScope; s != nil && s.auth != nil {
		return fmt.Sprintf("%s/%d/%s", scopeKey(s.auth.server, "managed-render:"+s.room, s.auth.profile.ID), s.seq, key)
	}
	return key
}
func (a *desktop) clearManagedMessageMedia() {
	a.clearManagedFileDownloads()
	if a.attachmentAudio != nil && a.attachmentAudio.scope != nil {
		a.clearAttachmentAudio()
	}
	if a.inlineAnimation != nil && a.inlineAnimation.scope != nil {
		a.clearInlineAnimation()
	}
	if a.managedChat.auth != nil {
		d := &a.managedChat
		prefix := scopeKey(d.auth.server, "managed-render:"+d.room.ID, d.auth.profile.ID) + "/"
		for key := range a.revealed {
			if strings.HasPrefix(key, prefix) {
				delete(a.revealed, key)
			}
		}
		a.closePrivateImage("room-chat")
		a.clearImageMedia()
	}
}

func (a *desktop) clearDMMessageMedia() {
	for id, p := range a.thumbnails {
		if p.privateID != "" && p.panel == "dm" {
			a.stopThumbnail(id)
		}
	}
	for key, p := range a.textAnimations {
		if p.scope != nil && p.scope.dm != "" {
			a.stopTextAnimation(key)
		}
	}
	for id, p := range a.autoAnimations {
		if p.scope != nil && p.scope.dm != "" {
			a.stopAutoAnimation(id)
		}
	}
	for key, entry := range a.imageMedia {
		if entry.scope != nil && entry.scope.dm != "" {
			entry.cancel()
			delete(a.imageMedia, key)
		}
	}
	a.closePrivateImage("dm")
}
func (a *desktop) openMessageImage(scope *messageRenderScope, source string, trigger ...ui.Handle) {
	if scope.valid(a) {
		a.openImage(source, scope != nil, trigger...)
	}
}
func (a *desktop) messageMention(c *ui.Context, p sekaiPart, scope *messageRenderScope) {
	if !scope.valid(a) || !mentionInteractive(p) {
		return
	}
	if mentionKind(p) == "ai" {
		token := "<$SEKAI:Mention:type=ai;display=" + encodeDescription(strings.TrimPrefix(mentionDisplay(p), "@")) + ":" + p.text + "> "
		if scope == nil {
			a.insertDraft(token, c)
		} else {
			a.insertManagedText(token, c)
		}
		return
	}
	var resolved member
	if scope != nil {
		for _, m := range a.managedChat.members {
			if m.ID == p.text {
				resolved = memberFor(m.roomProfile.serverUser())
				break
			}
		}
	} else {
		for _, list := range [][]member{a.members, a.knownMembers} {
			for _, m := range list {
				if m.id == p.text {
					resolved = m
					break
				}
			}
			if resolved.id != "" {
				break
			}
		}
	}
	if resolved.id == "" {
		resolved = memberFor(serverUser{ID: p.text, Name: strings.TrimPrefix(mentionDisplay(p), "@")})
	}
	a.showProfile(resolved, true)
}
func (a *desktop) insertManagedText(value string, c *ui.Context) {
	d := a.managedDraft()
	if d.ClientID != "" || !a.managedChat.ready || a.managedChat.mode != "on" || a.managedChat.room.Status != "active" {
		return
	}
	r := []rune(d.Text)
	start := max(0, min(d.start, len(r)))
	end := max(start, min(d.end, len(r)))
	next := string(r[:start]) + value + string(r[end:])
	if utf16Length(next) > 256 {
		a.managedChat.problem = "插入后会超过 256 个字符，草稿未修改。"
		return
	}
	d.Text = next
	caret := start + len([]rune(value))
	d.caret = &caret
	a.managedChat.focusDraft = true
	a.managedChat.composer.Focus(c)
}

func (a *desktop) managedMessageMentioned(body string) bool {
	d := &a.managedChat
	if d.auth == nil {
		return false
	}
	local := &desktop{members: []member{memberFor(serverUser{ID: d.auth.profile.ID, Name: d.auth.profile.DisplayName})}}
	ids, all := local.messageMentions(body)
	if all {
		return true
	}
	for _, id := range ids {
		if id == d.auth.profile.ID {
			return true
		}
	}
	return false
}

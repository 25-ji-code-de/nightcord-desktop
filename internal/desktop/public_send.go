package desktop

import (
	"strings"
	"time"
)

type publicSendState struct {
	sending                      bool
	pendingDraft, pendingMessage string
	sendSequence                 uint64
}

func (draft *composerState) clearPublicDraft() {
	draft.draft = ""
	draft.completion = completionState{}
	draft.draftMentions = make(map[string]string)
}

func (a *desktop) acknowledgePublicSend(event serverEvent) bool {
	if !a.connected || !a.sending || len(a.members) == 0 || event.User.ID != a.members[0].id || event.Message != a.pendingMessage {
		return false
	}
	a.sending = false
	if a.draft == a.pendingDraft {
		a.clearPublicDraft()
	}
	return true
}

func (a *desktop) send(text string) bool {
	if u := a.upload; u != nil && u.scope == a.activeScope && u.placeholder != "" && strings.Contains(text, u.placeholder) {
		a.connectionError = uploadPendingNotice
		return false
	}
	raw := text
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	text = a.serializeMentions(text)
	if utf16Length(text) > 256 {
		a.connectionError = "消息不能超过 256 个字符（含格式与提及标记）"
		return false
	}
	if strings.EqualFold(text, "/clear") {
		a.aiClearTimestamp = time.Now().UnixMilli()
		a.clearPublicDraft()
		a.systemNotice("Nako 的对话上下文已清除。下次对话将不携带历史消息。")
		a.persist()
		return true
	}
	message, ok := a.preparePublicSend(text)
	if !ok {
		return false
	}
	if a.live {
		a.sendToPublicRoom(raw, message)
		return false
	}
	a.appendDemoMessage(message)
	return true
}

func (a *desktop) preparePublicSend(text string) (string, bool) {
	trigger := detectAI(text)
	if trigger.persona == "" {
		text = formatOutgoingMessage(text)
		prefix := a.roleplayEncode("")
		if utf16Length(text)+utf16Length(prefix) > 256 {
			a.connectionError = "格式化后的消息超过 256 字符，请缩短后重试。"
			if prefix != "" {
				a.connectionError = "角色前缀计入 256 字符上限，请缩短后重试。"
			}
			return "", false
		}
		text = a.roleplayEncode(text)
	}
	if trigger.persona != "" && a.live {
		if trigger.prompt == "" {
			a.connectionError = "请输入要问 " + trigger.name + " 的问题"
			return "", false
		}
		if a.aiBusy {
			a.connectionError = "请等待当前 AI 回复结束"
			return "", false
		}
	}
	if utf16Length(text) > 256 {
		a.connectionError = "消息不能超过 256 个字符（含格式与提及标记）"
		return "", false
	}
	return text, true
}

func (a *desktop) sendToPublicRoom(raw, text string) {
	if a.sending {
		return
	}
	if a.client == nil || !a.connected {
		a.connectionError = "尚未连接，草稿已保留"
		return
	}
	client := a.client
	a.sending = true
	a.pendingDraft = raw
	a.pendingMessage = text
	a.sendSequence++
	sequence := a.sendSequence
	a.connectionError = ""
	go func() {
		err := client.send(text)
		if err != nil {
			a.post(func() {
				if a.client == client && a.sendSequence == sequence {
					a.sending = false
					a.connectionError = err.Error()
				}
			})
			return
		}
		timer := time.NewTimer(15 * time.Second)
		defer timer.Stop()
		select {
		case <-a.stop:
			return
		case <-client.done:
			return
		case <-timer.C:
		}
		a.post(func() {
			if a.client == client && a.sendSequence == sequence && a.sending {
				a.sending = false
				a.connectionError = "尚未收到发送确认，草稿已保留；请先检查消息记录。"
			}
		})
	}()
}

func (a *desktop) appendDemoMessage(text string) {
	user := a.members[0].profile
	if user.ID == "" {
		user.ID, user.Name = a.members[0].id, a.members[0].name
	}
	author, body, sender, role := a.decodePublicMessage(user, text)
	mentions, everyone := a.messageMentions(text)
	a.messages = append(a.messages, message{
		mentions: mentions, everyone: everyone,
		id: len(a.messages) + 1, author: author, sender: sender, role: role,
		when: time.Now().Format("15:04"), body: body, date: time.Now().Format("2006-01-02"),
	})
	a.clearPublicDraft()
	a.list.ScrollToEnd()
	a.persist()
}

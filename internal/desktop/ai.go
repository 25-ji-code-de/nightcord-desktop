package desktop

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type aiState struct {
	aiBusy                    bool
	aiSequence                uint64
	aiPreviewID               int
	aiPendingWire, aiEndpoint string
	aiClearTimestamp          int64
	aiCancel                  context.CancelFunc
}

var aiPersonas = []struct{ id, name string }{{"nako", "Nako"}, {"asagi", "Asagi"}, {"miku", "Miku"}, {"yui", "汤川唯"}}

type aiTurn struct {
	UserID  string `json:"userId"`
	Message string `json:"message"`
	IsBot   bool   `json:"isBot"`
}
type aiRequest struct{ persona, name, prompt string }

func aiName(id string) string {
	for _, p := range aiPersonas {
		if strings.EqualFold(id, p.id) {
			return p.name
		}
	}
	return ""
}
func detectAI(body string) aiRequest {
	for _, p := range aiPersonas {
		command := "/" + p.id
		if strings.EqualFold(body, command) {
			return aiRequest{p.id, p.name, ""}
		}
		if len(body) > len(command) && strings.EqualFold(body[:len(command)], command) && strings.ContainsRune(" \n\t", rune(body[len(command)])) {
			return aiRequest{p.id, p.name, strings.TrimSpace(readableMessage(body[len(command):]))}
		}
	}
	request := aiRequest{}
	var prompt strings.Builder
	for _, p := range sekaiParts(body) {
		if p.kind == "mention" && strings.EqualFold(p.desc["type"], "ai") {
			if request.persona == "" {
				if name := aiName(p.text); name != "" {
					request.persona = strings.ToLower(p.text)
					request.name = name
				}
			}
			continue
		}
		if p.kind == "reply" {
			continue
		}
		prompt.WriteString(readableMessage(p.raw))
	}
	request.prompt = strings.TrimSpace(prompt.String())
	return request
}
func askAI(ctx context.Context, client *http.Client, endpoint, token, userID string, request aiRequest, history []aiTurn, chunk func(string)) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("persona", request.persona)
	u.RawQuery = query.Encode()
	body, _ := json.Marshal(map[string]any{"userId": userID, "message": request.prompt, "history": history, "stream": true})
	req, err := http.NewRequestWithContext(ctx, "POST", u.String(), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != 200 {
		return "", fmt.Errorf("AI 服务返回 %d", response.StatusCode)
	}
	var full strings.Builder
	if strings.Contains(response.Header.Get("Content-Type"), "text/event-stream") {
		scanner := bufio.NewScanner(io.LimitReader(response.Body, 4<<20))
		scanner.Buffer(make([]byte, 4096), 1<<20)
		var event []string
		dispatch := func() error {
			payload := strings.Join(event, "\n")
			event = nil
			if payload == "" || payload == "[DONE]" {
				return nil
			}
			var frame struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
				Error json.RawMessage `json:"error"`
			}
			if err := json.Unmarshal([]byte(payload), &frame); err != nil {
				return errors.New("AI 返回了无效的数据片段")
			}
			if len(frame.Error) > 0 && string(frame.Error) != "null" {
				return errors.New("AI 服务报告请求失败")
			}
			for _, choice := range frame.Choices {
				if choice.Delta.Content != "" {
					full.WriteString(choice.Delta.Content)
					chunk(choice.Delta.Content)
				}
			}
			return nil
		}
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if err = dispatch(); err != nil {
					return "", err
				}
				continue
			}
			if strings.HasPrefix(line, "data:") {
				event = append(event, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
			}
		}
		if err = scanner.Err(); err != nil {
			return "", err
		}
		if err = dispatch(); err != nil {
			return "", err
		}
	} else {
		var result struct {
			Success  bool   `json:"success"`
			Response string `json:"response"`
		}
		if err = json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(&result); err != nil {
			return "", err
		}
		if !result.Success {
			return "", errors.New("AI 服务未能完成请求")
		}
		full.WriteString(result.Response)
		chunk(result.Response)
	}
	if strings.TrimSpace(full.String()) == "" {
		return "", errors.New("AI 返回了空回复")
	}
	return strings.TrimSpace(full.String()), nil
}
func (a *desktop) startAI(request aiRequest) {
	if request.persona == "" || a.aiBusy || len(a.members) == 0 {
		return
	}
	client, scope, userID, oauth, token, endpoint := a.client, a.activeScope, a.members[0].name, a.oauth, a.accessToken, a.aiEndpoint
	history := a.recentAIHistory(15)
	a.aiBusy = true
	a.aiSequence++
	id := -int(a.aiSequence)
	a.aiPreviewID = id
	a.aiPendingWire = ""
	now := time.Now()
	a.messages = append(a.messages, message{id: id, author: memberFor(serverUser{ID: "ai:" + request.persona, Name: request.name}), body: "正在思考…", date: now.Format("2006-01-02"), when: now.Format("15:04:05")})
	a.list.ScrollToEnd()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	a.aiCancel = cancel
	go func() {
		defer cancel()
		if oauth != nil {
			var err error
			token, err = oauth.access(ctx)
			if err != nil {
				a.post(func() {
					if a.activeScope == scope && a.aiPreviewID == id {
						a.aiBusy = false
						a.connectionError = err.Error()
						a.failAIPreview(id, request.name, err)
					}
				})
				return
			}
		}
		first := true
		full, err := askAI(ctx, &http.Client{Timeout: 60 * time.Second}, endpoint, token, userID, request, history, func(chunk string) {
			initial := first
			first = false
			a.post(func() {
				if a.activeScope != scope || a.aiPreviewID != id {
					return
				}
				for i := range a.messages {
					if a.messages[i].id == id {
						if initial {
							a.messages[i].body = ""
						}
						a.messages[i].body += chunk
						break
					}
				}
			})
		})
		a.post(func() {
			if a.activeScope != scope || a.aiPreviewID != id {
				return
			}
			a.aiBusy = false
			if err != nil {
				a.connectionError = request.name + "：" + err.Error()
				a.failAIPreview(id, request.name, err)
				return
			}
			wire := "[" + request.name + "]" + full
			if utf16Length(wire) > 256 {
				a.connectionError = "AI 回复已显示；超过房间 256 字符限制，未广播。"
				return
			}
			a.aiPendingWire = wire
			if client == nil {
				a.connectionError = "AI 回复已显示，聊天连接已关闭。"
				return
			}
			go func() {
				if err := client.send(wire); err != nil {
					a.post(func() {
						if a.aiPreviewID == id {
							a.connectionError = "AI 回复未能广播：" + err.Error()
						}
					})
				}
			}()
		})
	}()
}

func (a *desktop) recentAIHistory(limit int) []aiTurn {
	history := make([]aiTurn, 0, limit)
	for _, m := range a.messages {
		if m.id <= 0 || int64(m.id) <= a.aiClearTimestamp || m.author.name == "系统" {
			continue
		}
		bot := false
		for _, p := range aiPersonas {
			if m.author.name == p.name {
				bot = true
				break
			}
		}
		history = append(history, aiTurn{UserID: m.author.name, Message: m.body, IsBot: bot})
	}
	if len(history) > limit {
		history = history[len(history)-limit:]
	}
	return history
}
func (a *desktop) failAIPreview(id int, name string, err error) {
	for i := range a.messages {
		if a.messages[i].id == id {
			if a.messages[i].body == "正在思考…" {
				a.messages[i].body = name + " 回复失败：" + err.Error()
			} else {
				a.messages[i].body += "\n回复中断：" + err.Error()
			}
			return
		}
	}
}

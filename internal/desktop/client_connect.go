package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/websocket"
)

func (n *chatClient) prepareIdentity() error {
	if n.refreshToken != nil {
		token, err := n.refreshToken(n.ctx)
		if err != nil {
			return err
		}
		n.token = token
		return nil
	}
	if n.token == "" {
		return n.guestSession()
	}
	return nil
}

func (n *chatClient) guestSession() error {
	req, _ := http.NewRequestWithContext(n.ctx, "POST", n.base+"/api/guest/session", nil)
	req.Header.Set("Origin", n.origin)
	res, err := n.http.Do(req)
	if err != nil {
		return err
	}
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode == 429 {
		var limited struct {
			RetryAfter float64 `json:"retryAfter"`
		}
		_ = json.Unmarshal(raw, &limited)
		if limited.RetryAfter <= 0 {
			limited.RetryAfter, _ = strconv.ParseFloat(res.Header.Get("Retry-After"), 64)
		}
		n.mu.Lock()
		n.retryNotBefore = retryDeadline(limited.RetryAfter)
		n.mu.Unlock()
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("访客登录失败（%d）", res.StatusCode)
	}
	for _, incoming := range res.Cookies() {
		found := false
		for i, cookie := range n.cookies {
			if cookie.Name == incoming.Name {
				n.cookies[i] = incoming
				found = true
				break
			}
		}
		if !found {
			n.cookies = append(n.cookies, incoming)
		}
	}
	n.emit(serverEvent{Type: "guest-cookies", Cookies: append([]*http.Cookie(nil), n.cookies...)})

	return nil
}

func (n *chatClient) dial() (*websocket.Conn, error) {
	wsURL := strings.Replace(n.base, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	cfg, err := websocket.NewConfig(wsURL+"/api/room/"+url.PathEscape(n.room)+"/websocket", n.origin)
	if err != nil {
		return nil, err
	}
	cfg.Dialer = &net.Dialer{Timeout: 15 * time.Second}
	base, _ := url.Parse(n.base)
	req := &http.Request{Header: cfg.Header}
	for _, cookie := range n.http.Jar.Cookies(base) {
		req.AddCookie(cookie)
	}
	dialCtx, cancel := context.WithTimeout(n.ctx, 20*time.Second)
	conn, err := cfg.DialContext(dialCtx)
	cancel()
	if err != nil {
		return nil, err
	}
	conn.MaxPayloadBytes = 1 << 20
	n.mu.Lock()
	if n.ctx.Err() != nil {
		n.mu.Unlock()
		conn.Close()
		return nil, n.ctx.Err()
	}
	n.conn = conn
	n.mu.Unlock()
	return conn, nil
}

func (n *chatClient) identity() map[string]any {
	identity := map[string]any{"name": n.name, "isMobile": false}
	if n.token != "" {
		identity = map[string]any{"accessToken": n.token, "isMobile": false, "history": true}
		n.mu.Lock()
		if n.historyCursor > 0 {
			identity["after"] = n.historyCursor
		}
		n.mu.Unlock()
	}
	return identity
}

func (n *chatClient) rejectIdentity() error {
	if n.rejectToken == nil {
		return errLoginExpired
	}
	if err := n.rejectToken(n.ctx, n.token); err != nil {
		return err
	}
	return errors.New("正在刷新 SEKAI Pass 登录并重新连接")
}

func (n *chatClient) refresh(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(n.refreshDelay)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case requested := <-n.refreshNow:
			if requested != conn {
				continue
			}
		case <-ticker.C:
		}
		token := n.token
		if n.refreshToken != nil {
			var err error
			token, err = n.refreshToken(ctx)
			if err != nil {
				if errors.Is(err, errLoginExpired) {
					n.emit(serverEvent{Type: "auth-error", Error: err.Error()})
					n.cancel()
				}
				conn.Close()
				return
			}
		}
		if ctx.Err() != nil {
			return
		}
		n.token = token
		if err := n.write(conn, map[string]string{"type": "auth", "accessToken": token}); err != nil {
			conn.Close()
			return
		}
	}
}

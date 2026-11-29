package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/net/websocket"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type serverUser struct {
	ID            string `json:"id"`
	Name          string `json:"displayName"`
	Username      string `json:"username"`
	AvatarURL     string `json:"avatarUrl"`
	Bio           string `json:"bio"`
	Authenticated bool   `json:"authenticated"`
	IsMobile      bool   `json:"isMobile"`
}
type serverEvent struct {
	Messages        []serverEvent `json:"messages"`
	Initial         bool          `json:"initial"`
	Direction       string        `json:"direction"`
	More            bool          `json:"more"`
	Truncated       bool          `json:"truncated"`
	OldestTimestamp int64         `json:"oldestTimestamp"`
	RetryAfter      float64       `json:"retryAfter"`
	ReconnectAfter  float64       `json:"reconnectAfter"`
	Repeated        bool          `json:"repeated"`

	Visibility string         `json:"visibility"`
	Silent     bool           `json:"silent"`
	Type       string         `json:"type"`
	Users      []serverUser   `json:"users"`
	User       serverUser     `json:"user"`
	Name       string         `json:"name"`
	Message    string         `json:"message"`
	Timestamp  int64          `json:"timestamp"`
	Joined     string         `json:"joined"`
	Quit       string         `json:"quit"`
	UserID     string         `json:"userId"`
	Ready      bool           `json:"ready"`
	Error      string         `json:"error"`
	Code       string         `json:"code"`
	Cookies    []*http.Cookie `json:"-"`
	RequestID  string         `json:"requestId"`
	Ticket     string         `json:"ticket"`
	Snapshot   *voiceSnapshot `json:"snapshot,omitempty"`
}
type chatClient struct {
	historyCursor  int64
	retryAttempt   int
	retryNotBefore time.Time

	base, origin, name, room, token string
	http                            *http.Client
	mu                              sync.Mutex
	conn                            *websocket.Conn
	ctx                             context.Context
	cancel                          context.CancelFunc
	startOnce                       sync.Once
	events                          chan serverEvent
	done                            chan struct{}
	ready                           bool
	retryDelay, refreshDelay        time.Duration
	refreshNow                      chan *websocket.Conn
	refreshToken                    func(context.Context) (string, error)
	rejectToken                     func(context.Context, string) error
	acceptToken                     func()
	cookies                         []*http.Cookie
	requests                        map[string]chan serverEvent
}

func newChatClient(base, origin, name, room, token string) (*chatClient, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("服务器地址无效")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
		return nil, errors.New("远程服务器必须使用 HTTPS")
	}
	name = strings.TrimSpace(name)
	if token == "" && (name == "" || utf16Length(name) > 32) {
		return nil, errors.New("昵称需为 1–32 个 UTF-16 字符")
	}
	if room == "" || strings.ContainsAny(room, "/?#\\") {
		return nil, errors.New("房间名称无效")
	}
	jar, _ := cookiejar.New(nil)
	ctx, cancel := context.WithCancel(context.Background())
	return &chatClient{base: strings.TrimRight(base, "/"), origin: origin, name: name, room: room, token: token, http: &http.Client{Timeout: 20 * time.Second, Jar: jar}, ctx: ctx, cancel: cancel, events: make(chan serverEvent, 128), done: make(chan struct{}), retryDelay: 10 * time.Second, refreshDelay: 4 * time.Minute, refreshNow: make(chan *websocket.Conn, 1), requests: make(map[string]chan serverEvent)}, nil
}
func (n *chatClient) restoreCookies(cookies []*http.Cookie) {
	u, _ := url.Parse(n.base)
	n.cookies = append([]*http.Cookie(nil), cookies...)
	n.http.Jar.SetCookies(u, cookies)
}
func (n *chatClient) emit(e serverEvent) {
	select {
	case n.events <- e:
	case <-n.ctx.Done():
	}
}
func (n *chatClient) start() { n.startOnce.Do(func() { go n.run() }) }
func (n *chatClient) run() {
	defer close(n.done)
	defer close(n.events)
	for n.ctx.Err() == nil {
		err := n.session()
		n.mu.Lock()
		n.ready = false
		conn := n.conn
		n.conn = nil
		for id, pending := range n.requests {
			pending <- serverEvent{Error: "文字聊天连接已断开"}
			delete(n.requests, id)
		}
		n.mu.Unlock()
		if conn != nil {
			conn.Close()
		}
		if n.ctx.Err() != nil {
			return
		}
		detail := "连接已断开"
		if err != nil {
			detail = err.Error()
		}
		if errors.Is(err, errLoginExpired) {
			n.emit(serverEvent{Type: "auth-error", Error: detail})
			return
		}
		n.emit(serverEvent{Type: "connection-error", Error: detail})
		timer := time.NewTimer(n.reconnectWait())
		select {
		case <-n.ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}
func (n *chatClient) session() error {
	ctx := n.ctx
	if n.token == "" && n.refreshToken == nil {
		req, _ := http.NewRequestWithContext(ctx, "POST", n.base+"/api/guest/session", nil)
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
			n.retryNotBefore = time.Now().Add(time.Duration(min(3600.0, max(0.0, limited.RetryAfter)) * float64(time.Second)))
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
	} else if n.refreshToken != nil {
		token, err := n.refreshToken(ctx)
		if err != nil {
			return err
		}
		n.token = token
	}
	wsURL := strings.Replace(n.base, "https://", "wss://", 1)
	wsURL = strings.Replace(wsURL, "http://", "ws://", 1)
	cfg, err := websocket.NewConfig(wsURL+"/api/room/"+url.PathEscape(n.room)+"/websocket", n.origin)
	if err != nil {
		return err
	}
	cfg.Dialer = &net.Dialer{Timeout: 15 * time.Second}
	base, _ := url.Parse(n.base)
	req := &http.Request{Header: cfg.Header}
	for _, cookie := range n.http.Jar.Cookies(base) {
		req.AddCookie(cookie)
	}
	dialCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	conn, err := cfg.DialContext(dialCtx)
	cancel()
	if err != nil {
		return err
	}
	conn.MaxPayloadBytes = 1 << 20
	n.mu.Lock()
	if ctx.Err() != nil {
		n.mu.Unlock()
		conn.Close()
		return ctx.Err()
	}
	n.conn = conn
	n.mu.Unlock()
	defer conn.Close()
	sessionCtx, stop := context.WithCancel(ctx)
	defer stop()
	go func() { <-sessionCtx.Done(); conn.Close() }()
	identity := map[string]any{"name": n.name, "isMobile": false}
	if n.token != "" {
		identity = map[string]any{"accessToken": n.token, "isMobile": false, "history": true}
		n.mu.Lock()
		if n.historyCursor > 0 {
			identity["after"] = n.historyCursor
		}
		n.mu.Unlock()
	}
	if err = n.write(conn, identity); err != nil {
		return err
	}
	conn.SetReadDeadline(time.Now().Add(25 * time.Second))
	refreshDone := make(chan struct{})
	if n.token != "" {
		go func() { defer close(refreshDone); n.refresh(sessionCtx, conn) }()
	} else {
		close(refreshDone)
	}
	defer func() { stop(); <-refreshDone }()
	for {
		var event serverEvent
		if err = websocket.JSON.Receive(conn, &event); err != nil {
			return err
		}
		if event.Code == "auth_invalid" {
			// Stop the refresh goroutine before accessing its current token.
			stop()
			<-refreshDone
			if n.rejectToken != nil {
				if err := n.rejectToken(ctx, n.token); err != nil {
					return err
				}
				return errors.New("正在刷新 SEKAI Pass 登录并重新连接")
			}
			return errLoginExpired
		}
		if event.Type == "session" && event.User.Authenticated && n.acceptToken != nil {
			n.acceptToken()
		}
		if event.Code == "rate_limited" {
			n.mu.Lock()
			if !n.ready || event.ReconnectAfter > 0 {
				seconds := event.ReconnectAfter
				if seconds <= 0 {
					seconds = event.RetryAfter
				}
				n.retryNotBefore = time.Now().Add(time.Duration(min(3600.0, max(0.0, seconds)) * float64(time.Second)))
			}
			n.mu.Unlock()
		}
		if event.Ready {
			conn.SetReadDeadline(time.Time{})
			n.mu.Lock()
			n.ready = true
			n.retryAttempt = 0
			n.mu.Unlock()
		}
		if event.RequestID != "" {
			n.mu.Lock()
			if pending := n.requests[event.RequestID]; pending != nil {
				pending <- event
				delete(n.requests, event.RequestID)
			}
			n.mu.Unlock()
			continue
		}
		n.emit(event)
	}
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
func (n *chatClient) write(conn *websocket.Conn, body any) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.ctx.Err() != nil {
		return n.ctx.Err()
	}
	conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	defer conn.SetWriteDeadline(time.Time{})
	return websocket.JSON.Send(conn, body)
}
func (n *chatClient) send(body string) error {
	if body == "" || utf16Length(body) > 256 {
		return errors.New("消息需为 1–256 个 UTF-16 字符")
	}
	n.mu.Lock()
	conn, ready := n.conn, n.ready
	n.mu.Unlock()
	if conn == nil || !ready {
		return errors.New("尚未连接，草稿已保留")
	}
	return n.write(conn, map[string]string{"message": body, "clientMessageId": randomToken()})
}
func (n *chatClient) close() {
	n.cancel()
	n.mu.Lock()
	conn := n.conn
	n.mu.Unlock()
	if conn != nil {
		conn.Close()
	}
}
func (n *chatClient) voiceTicket(ctx context.Context) (string, error) {
	id := randomToken()
	reply := make(chan serverEvent, 1)
	n.mu.Lock()
	conn := n.conn
	if conn == nil || !n.ready {
		n.mu.Unlock()
		return "", errors.New("请等待文字聊天连接恢复")
	}
	n.requests[id] = reply
	n.mu.Unlock()
	defer func() { n.mu.Lock(); delete(n.requests, id); n.mu.Unlock() }()
	if err := n.write(conn, map[string]string{"type": "voice:ticket", "requestId": id}); err != nil {
		return "", err
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-n.done:
		return "", errors.New("文字聊天连接已断开")
	case e := <-reply:
		if e.Ticket == "" {
			if e.Error != "" {
				return "", errors.New(e.Error)
			}
			return "", voiceError(e.Code)
		}
		return e.Ticket, nil
	}
}

package desktop

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const passBase = "https://id.nightcord.de5.net"

const defaultOAuthClient = "nightcord_desktop"
const oauthProtocol = "net.de5.nightcord.desktop"
const defaultOAuthRedirect = oauthProtocol + ":/oauth/callback"

var errLoginExpired = errors.New("SEKAI Pass 登录已失效，请重新登录")

type oauthTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	Error        string `json:"error,omitempty"`
}

type tokenError struct {
	code   string
	status int
}

func (e *tokenError) Error() string {
	switch e.code {
	case "invalid_grant":
		return "授权已失效，请重新登录"
	case "invalid_client":
		return "SEKAI Pass 不接受此客户端，请检查登录配置"
	default:
		return fmt.Sprintf("SEKAI Pass 暂时无法完成授权（HTTP %d），请稍后重试", e.status)
	}
}

type oauthSession struct {
	mu             sync.Mutex
	base, clientID string
	tokens         oauthTokens
	expires        time.Time
	http           *http.Client
	store          *oauthStore
	id             string
	invalid, dirty bool
	rejections     int
}

func exchangeToken(ctx context.Context, client *http.Client, endpoint string, body url.Values) (oauthTokens, error) {
	var token oauthTokens
	req, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(body.Encode()))
	if err != nil {
		return token, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := client.Do(req)
	if err != nil {
		return token, errors.New("无法连接 SEKAI Pass，登录信息已保留，联网后会重试")
	}
	defer response.Body.Close()
	err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&token)
	if response.StatusCode != http.StatusOK {
		return oauthTokens{}, &tokenError{code: token.Error, status: response.StatusCode}
	}
	if err != nil || token.AccessToken == "" || token.ExpiresIn <= 0 || token.ExpiresIn > 366*24*3600 {
		return oauthTokens{}, errors.New("SEKAI Pass 返回了无效响应，请稍后重试")
	}
	return token, nil
}

func (s *oauthSession) record() savedOAuth {
	return savedOAuth{Version: 1, Issuer: s.base, ClientID: s.clientID, Server: s.store.server,
		ID: s.id, Tokens: s.tokens, Expires: s.expires}
}

func (s *oauthSession) access(ctx context.Context) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invalid {
		return "", errLoginExpired
	}
	if s.store != nil {
		unlock, err := s.store.lock(ctx)
		if err != nil {
			return "", err
		}
		defer unlock()
		saved, err := s.store.read()
		if os.IsNotExist(err) || err == nil && saved.ID != s.id {
			s.invalid = true
			return "", errLoginExpired
		}
		if err != nil {
			return "", err
		}
		// Another running instance may already have rotated this refresh token.
		if s.dirty {
			if err := s.store.write(s.record()); err != nil {
				return "", err
			}
			s.dirty = false
		} else {
			s.tokens, s.expires = saved.Tokens, saved.Expires
		}
	}
	if s.tokens.AccessToken != "" && time.Until(s.expires) > time.Minute {
		return s.tokens.AccessToken, nil
	}
	if s.tokens.RefreshToken == "" {
		return "", errLoginExpired
	}
	token, err := exchangeToken(ctx, s.http, s.base+"/oauth/token", url.Values{
		"grant_type": {"refresh_token"}, "client_id": {s.clientID}, "refresh_token": {s.tokens.RefreshToken},
	})
	if err != nil {
		var failure *tokenError
		if errors.As(err, &failure) && failure.status == 400 && failure.code == "invalid_grant" {
			s.invalid = true
			if s.store != nil {
				if removeErr := s.store.remove(); removeErr != nil {
					return "", errors.Join(errLoginExpired, removeErr)
				}
			}
			return "", errLoginExpired
		}
		// A temporary outage must not discard a valid login or open a browser.
		if s.tokens.AccessToken != "" && time.Until(s.expires) > 5*time.Second {
			return s.tokens.AccessToken, nil
		}
		return "", err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = s.tokens.RefreshToken
	}
	s.tokens, s.expires = token, time.Now().Add(time.Duration(token.ExpiresIn)*time.Second)
	if s.store != nil {
		s.dirty = true // Keep the rotated token in memory on disk failure and retry saving it.
		if err := s.store.write(s.record()); err != nil {
			return "", err
		}
		s.dirty = false
	}
	return token.AccessToken, nil
}

// A revoked access token can still have a valid refresh token. Force one
// refresh before asking for authorization; never loop forever on a rejected
// freshly issued token (for example, a chat service configuration problem).
func (s *oauthSession) rejectAccess(ctx context.Context, rejected string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rejections++
	if s.rejections > 1 {
		return errLoginExpired
	}
	if s.store != nil {
		unlock, err := s.store.lock(ctx)
		if err != nil {
			return err
		}
		defer unlock()
		saved, err := s.store.read()
		if os.IsNotExist(err) {
			return errLoginExpired
		}
		if err != nil {
			return err
		}
		if saved.ID != s.id {
			return errLoginExpired
		}
		if saved.Tokens.AccessToken != rejected {
			return nil
		}
		saved.Expires = time.Now().Add(-time.Second)
		return s.store.write(saved)
	}
	s.expires = time.Now().Add(-time.Second)
	return nil
}

func (s *oauthSession) acceptedAccess() {
	s.mu.Lock()
	s.rejections = 0
	s.mu.Unlock()
}

// Delete only this session: an older window must not erase a newer sign-in.
func (s *oauthSession) forget(ctx context.Context) (oauthTokens, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invalid = true
	if s.store != nil {
		unlock, err := s.store.lock(ctx)
		if err != nil {
			return oauthTokens{}, err
		}
		defer unlock()
		saved, err := s.store.read()
		if os.IsNotExist(err) {
			return oauthTokens{}, nil
		}
		if err != nil {
			return oauthTokens{}, err
		}
		if saved.ID != s.id {
			return oauthTokens{}, nil
		}
		if !s.dirty {
			s.tokens = saved.Tokens
		}
		if err := s.store.remove(); err != nil {
			return oauthTokens{}, err
		}
	}
	tokens := s.tokens
	s.tokens = oauthTokens{}
	return tokens, nil
}

func (s *oauthSession) revoke(tokens oauthTokens) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, token := range []string{tokens.AccessToken, tokens.RefreshToken} {
		if token == "" {
			continue
		}
		body := url.Values{"client_id": {s.clientID}, "token": {token}}
		req, _ := http.NewRequestWithContext(ctx, "POST", s.base+"/oauth/revoke", strings.NewReader(body.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if res, err := s.http.Do(req); err == nil {
			res.Body.Close()
		}
	}
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func (a *desktop) cancelOAuth() {
	a.authSequence++
	if a.authCancel != nil {
		a.authCancel()
		a.authCancel = nil
	}
	a.authBusy, a.authStatus = false, ""
	a.authFlow = nil
	a.closeOAuthBrowser()
	a.services.Invalidate()
}

func (a *desktop) startOAuth(c *ui.Context) {
	a.startOAuthMode(c, preferExternalBrowser())
}

func (a *desktop) startOAuthMode(c *ui.Context, external bool) {
	if a.authBusy {
		if !external || a.authFlow == nil {
			return
		}
		a.cancelOAuth() // Switching browsers creates a fresh state and PKCE verifier.
	}
	if external {
		if err := registerOAuthProtocol(); err != nil {
			a.authError = "无法注册 Nightcord 登录回调，请重试：" + err.Error()
			return
		}
	}
	flow, err := newOAuthFlow(passBase, a.oauthClient, a.oauthRedirect)
	if err != nil {
		a.authError = err.Error()
		return
	}
	a.cancelOAuth()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	a.authCancel = func() { cancel(); flow.close() }
	a.authFlow = flow
	a.authBusy, a.authError, a.authStatus = true, "", "请在登录窗口完成授权，完成后会自动连接。"
	sequence := a.authSequence
	store := newOAuthStore(a.storagePath, passBase, a.oauthClient, a.serverURL)
	if external {
		a.authStatus = "请在系统浏览器中完成授权，并允许打开 Nightcord。"
		// The caller can be the embedded window that cancelOAuth just closed.
		// Use the application shell, not that window's now-disposed UI context.
		if err := mygo.Shell.OpenExternal(flow.authorizeURL()); err != nil {
			a.cancelOAuth()
			a.authError = "无法打开系统浏览器，请检查系统默认浏览器设置。"
			return
		}
	} else if err := a.openOAuthBrowser(flow); err != nil {
		a.cancelOAuth()
		a.authError = "无法打开内置登录窗口，请选择系统浏览器登录。"
		return
	}
	go func() {
		defer cancel()
		defer flow.close()
		session, err := flow.finish(ctx, store)
		accepted := make(chan bool, 1)
		a.post(func() {
			if sequence != a.authSequence {
				accepted <- false
				return
			}
			a.authBusy, a.authCancel, a.authStatus = false, nil, ""
			a.authFlow = nil
			a.closeOAuthBrowser()
			if ctx.Err() != nil && err == nil {
				err = errors.New("登录已取消或超时，请重试")
			}
			if err != nil {
				a.authError = err.Error()
				accepted <- false
				return
			}
			a.oauth, a.accessToken, a.authError = session, session.tokens.AccessToken, ""
			a.connecting = false
			a.connect()
			a.focusWindow()
			accepted <- true
		})
		if session != nil {
			keep := false
			select {
			case keep = <-accepted:
			case <-ctx.Done():
				select {
				case keep = <-accepted:
				default:
				}
			}
			if !keep {
				cleanup, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				session.forget(cleanup)
			}
		}
	}()
}

// Demo/snapshot modes never access credentials. Chat's retry loop handles
// offline restoration without asking the user to authorize again.
func (a *desktop) restoreOAuth() {
	if !a.live {
		return
	}
	store := newOAuthStore(a.storagePath, passBase, a.oauthClient, a.serverURL)
	if store == nil {
		return
	}
	saved, err := store.read()
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		a.authError = err.Error()
		return
	}
	a.oauth = &oauthSession{base: saved.Issuer, clientID: saved.ClientID, tokens: saved.Tokens,
		expires: saved.Expires, id: saved.ID, store: store, http: &http.Client{Timeout: 20 * time.Second}}
	a.accessToken = saved.Tokens.AccessToken
	a.loginOpen = false
	a.connect()
}

func (a *desktop) logoutOAuth() {
	if a.authBusy {
		return
	}
	a.activity = roomActivity{}
	a.cancelOAuth()
	a.closeAccountFeatures()
	session := a.oauth
	if session == nil {
		return
	}
	if a.client != nil {
		a.client.close()
		a.client = nil
	}
	if a.voice != nil {
		a.leaveVoice()
	}
	a.persist()
	a.connected, a.connecting, a.profileOpen, a.loginOpen = false, false, false, true
	a.authBusy, a.authStatus = true, "正在退出登录…"
	sequence := a.authSequence
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		tokens, err := session.forget(ctx)
		a.post(func() {
			if sequence != a.authSequence {
				return
			}
			a.authBusy, a.authStatus = false, ""
			if err != nil {
				a.authError = "无法清除保存的登录信息，请重试退出：" + err.Error()
				return
			}
			a.oauth, a.accessToken, a.authError, a.connectionError = nil, "", "", ""
			a.restoreScope("")
			a.nickname = a.guestSessions[a.serverURL].Nickname
			a.members = []member{memberFor(serverUser{ID: "pending", Name: a.nickname})}
		})
		if err == nil {
			session.revoke(tokens)
		}
	}()
}

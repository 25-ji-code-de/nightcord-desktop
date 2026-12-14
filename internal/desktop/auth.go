package desktop

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
	go a.finishOAuth(ctx, cancel, flow, store, sequence)
}

func (a *desktop) finishOAuth(ctx context.Context, cancel context.CancelFunc, flow *oauthFlow, store *oauthStore, sequence uint64) {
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

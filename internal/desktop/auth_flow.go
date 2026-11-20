package desktop

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

type oauthCallback struct {
	code     string
	err      error
	response chan error
	served   chan struct{}
}

type oauthFlow struct {
	base, clientID, redirect, state, verifier, path, host string
	server                                                *http.Server
	result                                                chan oauthCallback
	accepted                                              atomic.Bool
	closed                                                atomic.Bool
}

func newOAuthFlow(base, clientID, redirectURI string) (*oauthFlow, error) {
	u, err := url.Parse(redirectURI)
	if err == nil && u.Scheme == oauthProtocol && u.Host == "" && u.Opaque == "" && u.User == nil && u.Path == "/oauth/callback" && u.RawPath == "" && u.RawQuery == "" && !u.ForceQuery && u.Fragment == "" && clientID != "" {
		return &oauthFlow{base: base, clientID: clientID, redirect: redirectURI, state: randomToken(), verifier: randomToken(), path: u.Path, result: make(chan oauthCallback, 1)}, nil
	}
	if err != nil || u.Scheme != "http" || u.User != nil || u.Port() == "" || u.Port() == "0" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") || clientID == "" {
		return nil, errors.New("OAuth 回调必须使用已注册的 Nightcord 应用协议或本机 HTTP 地址")
	}
	hosts := []string{u.Hostname()}
	if u.Hostname() == "localhost" {
		hosts = []string{"127.0.0.1", "::1"}
	}
	var listeners []net.Listener
	for _, host := range hosts {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, u.Port()))
		if err != nil {
			if host == "::1" && len(listeners) > 0 && (errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL)) {
				continue
			}
			for _, opened := range listeners {
				opened.Close()
			}
			return nil, fmt.Errorf("登录回调端口 %s 无法使用，请关闭占用该端口的程序后重试", u.Port())
		}
		listeners = append(listeners, listener)
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	f := &oauthFlow{base: base, clientID: clientID, redirect: redirectURI, state: randomToken(), verifier: randomToken(), path: path, host: u.Host, result: make(chan oauthCallback, 1)}
	f.server = &http.Server{Handler: http.HandlerFunc(f.callback), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 5 * time.Second, WriteTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	for _, listener := range listeners {
		go f.server.Serve(listener)
	}
	return f, nil
}

func (f *oauthFlow) close() {
	f.closed.Store(true)
	if f.server != nil {
		f.server.Close()
	}
}

// Both an embedded page and Windows protocol activation enter the same flow.
// The browser never receives the verifier and no TCP listener is created.
func (f *oauthFlow) acceptURL(raw string) error {
	u, err := url.Parse(raw)
	registered, _ := url.Parse(f.redirect)
	if len(raw) > 8192 || err != nil || u.Scheme != registered.Scheme || u.Host != registered.Host || u.Path != registered.Path || u.Opaque != "" || u.User != nil || u.RawPath != "" || u.Fragment != "" {
		return errors.New("登录回调地址不匹配")
	}
	result, err := f.validateResult(u.RawQuery)
	if err != nil {
		return err
	}
	if f.closed.Load() {
		return errors.New("登录已取消或超时，请重新发起授权")
	}
	if !f.accepted.CompareAndSwap(false, true) {
		return errors.New("此授权已处理")
	}
	f.result <- result
	return nil
}

func (f *oauthFlow) validateResult(query string) (oauthCallback, error) {
	result := oauthCallback{}
	q, err := url.ParseQuery(query)
	if err != nil || len(q["state"]) != 1 || subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.state)) != 1 {
		return result, errors.New("登录回调验证失败，请从 Nightcord 重新登录")
	}
	if len(q["iss"]) > 1 || len(q["iss"]) == 1 && strings.TrimRight(q.Get("iss"), "/") != f.base {
		return result, errors.New("授权服务不匹配")
	}
	result.code = q.Get("code")
	if len(q["error"]) == 1 && q.Get("error") != "" && len(q["code"]) == 0 {
		result.err = errors.New("授权未完成，请重试")
		if q.Get("error") == "access_denied" {
			result.err = errors.New("已取消 SEKAI Pass 授权")
		}
	} else if len(q["code"]) != 1 || result.code == "" || len(result.code) > 4096 || len(q["error"]) != 0 {
		return result, errors.New("缺少有效授权码")
	}
	return result, nil
}

func (f *oauthFlow) authorizeURL() string {
	sum := sha256.Sum256([]byte(f.verifier))
	query := url.Values{"client_id": {f.clientID}, "redirect_uri": {f.redirect}, "response_type": {"code"}, "scope": {"openid profile"}, "state": {f.state}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}}
	return f.base + "/oauth/authorize?" + query.Encode()
}

func (f *oauthFlow) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.Method != http.MethodGet || r.URL.Path != f.path || r.Host != f.host || f.closed.Load() {
		http.Error(w, "登录回调验证失败，请从 Nightcord 重新登录。", 400)
		return
	}
	result, err := f.validateResult(r.URL.RawQuery)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	result.response, result.served = make(chan error, 1), make(chan struct{})
	if !f.accepted.CompareAndSwap(false, true) {
		http.Error(w, "此授权已处理，请返回 Nightcord。", 409)
		return
	}
	defer close(result.served)
	f.result <- result
	select {
	case err := <-result.response:
		if err != nil {
			fmt.Fprint(w, "登录未完成，请返回 Nightcord 查看原因并重试。")
		} else {
			fmt.Fprint(w, "SEKAI Pass 登录成功，登录信息已安全保存。可以关闭此页面并返回 Nightcord。")
		}
		if flush, ok := w.(http.Flusher); ok {
			flush.Flush()
		}
	case <-r.Context().Done():
	}
}

func (f *oauthFlow) finish(ctx context.Context, store *oauthStore) (*oauthSession, error) {
	var result oauthCallback
	select {
	case <-ctx.Done():
		return nil, errors.New("登录已取消或超时，请重试")
	case result = <-f.result:
	}
	var outcome error
	defer func() {
		if result.response == nil {
			return
		}
		result.response <- outcome
		select {
		case <-result.served:
		case <-ctx.Done():
		}
	}()
	if result.err != nil {
		outcome = result.err
		return nil, outcome
	}
	if store == nil {
		outcome = errors.New("无法确定登录信息的保存位置")
		return nil, outcome
	}
	client := &http.Client{Timeout: 20 * time.Second}
	body := url.Values{"grant_type": {"authorization_code"}, "client_id": {f.clientID}, "redirect_uri": {f.redirect}, "code": {result.code}, "code_verifier": {f.verifier}}
	tokens, err := exchangeToken(ctx, client, f.base+"/oauth/token", body)
	if err != nil {
		outcome = err
		return nil, err
	}
	session := &oauthSession{base: f.base, clientID: f.clientID, tokens: tokens, expires: time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second), http: client, store: store, id: randomToken()}
	unlock, err := store.lock(ctx)
	if err != nil {
		outcome = err
		return nil, err
	}
	defer unlock()
	if err = ctx.Err(); err == nil {
		err = store.write(session.record())
	}
	if err != nil {
		outcome = err
		return nil, err
	}
	return session, nil
}

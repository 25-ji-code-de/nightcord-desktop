package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type savedOAuth struct {
	Version  int         `json:"version"`
	Issuer   string      `json:"issuer"`
	ClientID string      `json:"client_id"`
	Server   string      `json:"server"`
	ID       string      `json:"session_id"`
	Tokens   oauthTokens `json:"tokens"`
	Expires  time.Time   `json:"expires"`
}

type oauthStore struct{ path, issuer, clientID, server string }

func newOAuthStore(statePath, issuer, clientID, server string) *oauthStore {
	if statePath == "" {
		return nil
	}
	server = strings.TrimRight(server, "/")
	sum := sha256.Sum256([]byte(issuer + "\x00" + clientID + "\x00" + server))
	return &oauthStore{path: statePath + "." + hex.EncodeToString(sum[:8]) + ".sekai-pass", issuer: issuer, clientID: clientID, server: server}
}

func (s *oauthStore) lock(ctx context.Context) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return nil, err
	}
	return lockCredentials(ctx, s.path+".lock")
}

func (s *oauthStore) read() (savedOAuth, error) {
	var saved savedOAuth
	data, err := os.ReadFile(s.path)
	if err != nil {
		return saved, err
	}
	if len(data) > 1<<20 {
		return saved, errors.New("保存的登录文件过大")
	}
	plain, err := unprotectCredentials(data)
	if err != nil {
		return saved, errors.New("无法解密保存的登录信息，请使用原 Windows 账户或重新登录")
	}
	defer clear(plain)
	if json.Unmarshal(plain, &saved) != nil || saved.Version != 1 || saved.Issuer != s.issuer || saved.ClientID != s.clientID || saved.Server != s.server || saved.ID == "" || saved.Tokens.AccessToken == "" || saved.Expires.IsZero() {
		return savedOAuth{}, errors.New("保存的登录信息无效，请重新登录")
	}
	return saved, nil
}

// Callers hold the cross-process lock while reading, refreshing and writing.
func (s *oauthStore) write(saved savedOAuth) error {
	plain, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	defer clear(plain)
	sealed, err := protectCredentials(plain)
	if err == nil {
		err = atomicSave(s.path, sealed)
	}
	if err != nil {
		return errors.New("无法安全保存 SEKAI Pass 登录信息，请检查本地目录权限和磁盘空间")
	}
	return nil
}

func (s *oauthStore) remove() error {
	err := os.Remove(s.path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

//go:build linux

package desktop

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sys/unix"
)

// A per-user encryption key lives in Secret Service, never beside the tokens.
// File locks protect refresh-token rotation and first-time key creation across
// processes. Missing/locked keyrings fail closed; there is no plaintext fallback.
func credentialKey(create bool) ([]byte, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(config, "nightcord-desktop")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	unlock, err := lockCredentials(ctx, filepath.Join(dir, "credential-key.lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	secrets := mygo.Secrets.Service("net.de5.nightcord.desktop")
	key, err := secrets.Get("oauth-file-key-v1")
	if errors.Is(err, mygo.ErrSecretNotFound) && create {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err == nil {
			err = secrets.Set("oauth-file-key-v1", key)
		}
	}
	if err != nil {
		clear(key)
		return nil, err
	}
	if len(key) != 32 {
		clear(key)
		return nil, errors.New("invalid credential key")
	}
	return key, nil
}

func sealLinuxCredentials(data, key []byte, encrypt bool) ([]byte, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	header := []byte("nightcord-secret-v1\x00")
	if encrypt {
		nonce := make([]byte, gcm.NonceSize())
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
		return gcm.Seal(append(header, nonce...), nonce, data, header), nil
	}
	if len(data) < len(header)+gcm.NonceSize()+gcm.Overhead() || string(data[:len(header)]) != string(header) {
		return nil, errors.New("invalid encrypted credentials")
	}
	nonce := data[len(header) : len(header)+gcm.NonceSize()]
	return gcm.Open(nil, nonce, data[len(header)+gcm.NonceSize():], header)
}

func protectCredentials(data []byte) ([]byte, error) {
	key, err := credentialKey(true)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return sealLinuxCredentials(data, key, true)
}
func unprotectCredentials(data []byte) ([]byte, error) {
	key, err := credentialKey(false)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	return sealLinuxCredentials(data, key, false)
}
func lockCredentials(ctx context.Context, path string) (func(), error) {
	fd, err := unix.Open(path, unix.O_CREAT|unix.O_RDWR|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	for {
		if err := ctx.Err(); err != nil {
			unix.Close(fd)
			return nil, err
		}
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return func() { unix.Flock(fd, unix.LOCK_UN); unix.Close(fd) }, nil
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EAGAIN) {
			unix.Close(fd)
			return nil, err
		}
		timer := time.NewTimer(50 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			unix.Close(fd)
			return nil, ctx.Err()
		case <-timer.C:
		}
	}
}

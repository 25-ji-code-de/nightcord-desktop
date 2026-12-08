//go:build linux

package desktop

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLinuxCredentialsAuthenticatedCiphertext(t *testing.T) {
	key, plain := bytes.Repeat([]byte{42}, 32), []byte("fixture refresh token")
	sealed, err := sealLinuxCredentials(plain, key, true)
	if err != nil || bytes.Contains(sealed, plain) {
		t.Fatal("plaintext persisted", err)
	}
	again, _ := sealLinuxCredentials(plain, key, true)
	if bytes.Equal(again, sealed) {
		t.Fatal("reused nonce")
	}
	got, err := sealLinuxCredentials(sealed, key, false)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatal("roundtrip", err)
	}
	for _, data := range [][]byte{plain, sealed[:10], append([]byte(nil), sealed...)} {
		data[len(data)-1] ^= 1
		if _, err := sealLinuxCredentials(data, key, false); err == nil {
			t.Fatal("corruption accepted")
		}
	}
	if _, err := sealLinuxCredentials(again, bytes.Repeat([]byte{7}, 32), false); err == nil {
		t.Fatal("other key accepted")
	}
}

func TestLinuxCredentialLockContentionAndCancellation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.lock")
	unlock, err := lockCredentials(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	if _, err := lockCredentials(ctx, path); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("overlapping lock", err)
	}
	unlock()
	unlock, err = lockCredentials(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	alias := path + ".alias"
	if err := os.Symlink(path, alias); err != nil {
		t.Fatal(err)
	}
	if _, err := lockCredentials(context.Background(), alias); err == nil {
		t.Fatal("followed symlink")
	}
}

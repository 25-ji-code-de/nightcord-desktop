//go:build !windows && !linux

package desktop

import (
	"context"
	"errors"
)

var errSecureStorageUnavailable = errors.New("此平台尚未接入系统凭据存储")

func protectCredentials([]byte) ([]byte, error)   { return nil, errSecureStorageUnavailable }
func unprotectCredentials([]byte) ([]byte, error) { return nil, errSecureStorageUnavailable }
func lockCredentials(context.Context, string) (func(), error) {
	return nil, errSecureStorageUnavailable
}

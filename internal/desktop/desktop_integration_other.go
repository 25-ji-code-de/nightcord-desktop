//go:build !linux

package desktop

func (a *desktop) setupPlatformIntegration() {}

func preferExternalBrowser() bool { return false }

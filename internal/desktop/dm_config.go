package desktop

import (
	"context"
	"github.com/egoist/mygo/ui"
	"time"
)

// Capabilities are public and survive account logout, but never server changes.
type dmConfigState struct {
	server, mode string
	cancel       context.CancelFunc
	result       chan string
}

func (a *desktop) dmMode() string {
	if a.dm.auth != nil && a.dm.auth == a.pass && a.dm.mode != "" {
		return a.dm.mode
	}
	if a.dmConfig.server == a.serverURL && a.dmConfig.mode != "" {
		return a.dmConfig.mode
	}
	return "off"
}
func (a *desktop) dmAvailable() bool { return a.dmMode() != "off" || a.devFeatures }
func (a *desktop) pollDMConfig(c *ui.Context) {
	if !a.live {
		return
	}
	d := &a.dmConfig
	if d.server != a.serverURL {
		if d.cancel != nil {
			d.cancel()
		}
		*d = dmConfigState{server: a.serverURL, mode: "off", result: make(chan string, 1)}
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		d.cancel = cancel
		result, server := d.result, d.server
		go func() {
			defer cancel()
			response, err := dmRequest(ctx, &passSession{server: server}, accountOrigin, "GET", "/api/dm/config", nil)
			mode := "off"
			if err == nil && (response.Mode == "on" || response.Mode == "read-only") {
				mode = response.Mode
			}
			result <- mode
		}()
	}
	if d.result != nil {
		select {
		case mode := <-d.result:
			d.mode = mode
			d.result = nil
			d.cancel = nil
		default:
			schedulePoll(c, 50*time.Millisecond)
		}
	}
}

//go:build !linux

package desktop

import (
	"context"
	"github.com/egoist/mygo"
)

func showSystemNotice(ctx context.Context, value systemNotice, clicked func()) (func(), error) {
	n := mygo.NewNotification(mygo.NotificationOptions{ID: value.ID, Title: value.Title, Body: value.Body, Image: applicationIcon, Silent: true})
	n.OnClick(clicked)
	if err := n.ShowContext(ctx); err != nil {
		n.Close()
		return nil, err
	}
	return n.Close, nil
}

package desktop

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

const accountOrigin = "https://nightcord.de5.net"

type roomProfile struct {
	AvatarURL     string `json:"avatarUrl,omitempty"`
	Bio           string `json:"bio,omitempty"`
	ID            string `json:"id"`
	DisplayName   string `json:"displayName"`
	Username      string `json:"username,omitempty"`
	Authenticated bool   `json:"authenticated"`
	IsMobile      bool   `json:"isMobile"`
}

// The imported protocols share the existing OAuth refresh and Windows DPAPI
// store. This immutable binding is created only from an authenticated room
// session; its pointer identifies one account/server generation to UI jobs.
type passSession struct {
	server  string
	profile roomProfile
	oauth   *oauthSession
}

func (s *passSession) access(ctx context.Context) (string, error) {
	if s == nil || s.oauth == nil {
		return "", errLoginExpired
	}
	return s.oauth.access(ctx)
}

func passHTTP() *http.Client {
	return &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (a *desktop) bindAccountFeatures(user serverUser) {
	server := strings.TrimRight(a.serverURL, "/")
	if a.oauth == nil || !user.Authenticated || !strings.HasPrefix(user.ID, "sekai:") {
		a.closeAccountFeatures()
		return
	}
	if a.pass != nil && a.pass.oauth == a.oauth && a.pass.server == server && a.pass.profile.ID == user.ID {
		changed := a.accountProfile != user
		if changed {
			a.friends.registered = false
		}
		a.accountProfile = user
		if !a.devFeatures && changed {
			a.friendsDo("register", friendPerson{}, "")
		}
		return
	}
	var destination *roomDestination
	sharedID := ""
	sharedPending := a.panel == "friends" && !a.friends.sharedOverlay && (!a.friends.resolved || a.profileOpen || a.loginOpen)
	if a.friends.sharedOverlay {
		sharedPending = a.friends.sharedContext == a.sharedProfileContext() && (a.profileOpen || a.loginOpen)
	}
	if a.pass == nil && sharedPending && a.friends.server == a.serverURL {
		sharedID = a.friends.sharedID
	}
	if a.pass == nil && a.panel == "rooms" && a.roomDestination != nil && a.roomDestination.server == server {
		destination = a.roomDestination
	}
	a.closeAccountFeatures()
	a.roomDestination = destination
	a.accountProfile = user
	a.pass = &passSession{server: server, oauth: a.oauth, profile: roomProfile{ID: user.ID, DisplayName: user.Name, Username: user.Username, AvatarURL: user.AvatarURL, Bio: user.Bio, Authenticated: true}}
	a.ensureDM()
	if !a.devFeatures {
		if sharedID != "" {
			a.openSharedProfileDestination(sharedID)
		} else {
			a.friendsDo("register", friendPerson{}, "")
		}
	}
}

func (a *desktop) closeAccountFeatures() {
	a.closeFriends()
	a.accountProfile = serverUser{}
	a.clearFileDownloads()
	a.logoutSystemNotices()
	a.roomDestination = nil
	a.publicSuspended = false
	a.resetAlertFeedback()
	a.closeDM()
	a.closeRooms()
	a.pass = nil
}

func (a *desktop) openConnection() { a.loginOpen = true }

func (a *desktop) accountPanelHeader(c *ui.Context, title, back string, action func()) {
	ui.Row(c).Height(48).Shrink(0).DragWindow().Padding(0, 16).Gap(10).AlignItems(ui.Center).Background(a.colors.header).Children(func() {
		if a.mobile {
			a.iconButton(c, "account-navigation", "menu", "切换成员列表", 36, 22).Bind(&a.drawerToggle).OnClick(func() { a.drawerOpen = true })
		}
		ui.Text(c, title).FontSize(18).Bold().Grow(1).MinWidth(0).MaxLines(1)
		ui.Button(c, back).OnClick(action)
		a.windowButtons(c)
	})
}

func (p roomProfile) serverUser() serverUser {
	return serverUser{ID: p.ID, Name: p.DisplayName, Username: p.Username, AvatarURL: p.AvatarURL, Bio: p.Bio, Authenticated: p.Authenticated, IsMobile: p.IsMobile}
}

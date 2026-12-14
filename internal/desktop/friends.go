package desktop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/egoist/mygo/ui"
)

type friendsResult struct {
	value      friendsResponse
	err        error
	registered bool
}

type friendsJob struct {
	cancel      context.CancelFunc
	result      chan friendsResult
	kind, query string
	person      friendPerson
}

type friendsState struct {
	auth                                  *passSession
	server                                string
	registered                            bool
	job                                   *friendsJob
	people, results                       []friendPerson
	tab, query, status, previous, confirm string
	scroll                                ui.ScrollState
	profile                               *friendPerson
	resolved                              bool
	sharedID, sharedContext               string
	sharedOverlay                         bool
	nav, input                            ui.Handle
	focus                                 bool
}

func (a *desktop) closeFriends() {
	if a.friends.job != nil {
		a.friends.job.cancel()
	}
	if a.friends.profile != nil || a.friends.sharedOverlay {
		a.profileOpen = false
	}
	a.friends = friendsState{}
	a.closeProfileCard()
}

func (a *desktop) ensureFriends() {
	if a.friends.auth != a.pass || a.friends.server != a.serverURL {
		a.closeFriends()
		a.friends.auth = a.pass
		a.friends.server = a.serverURL
	}
	if a.friends.tab == "" {
		a.friends.tab = "friends"
	}
}

func (a *desktop) openFriends() {
	if a.guardRoomNavigation(a.openFriends) {
		return
	}
	a.clearSharedProfile()
	a.ensureFriends()
	if a.panel != "friends" {
		a.friends.previous = a.panel
		a.captureReading()
	}
	a.panel = "friends"
	a.drawerOpen = false
	a.mentionPicker = false
	a.completion = completionState{}
	a.friends.focus = true
	if a.pass != nil && a.friends.tab != "search" {
		a.friendsDo("list", friendPerson{}, "")
	}
}

func (a *desktop) closeFriendsPanel() {
	previous := a.friends.previous
	a.clearSharedProfile()
	if a.friends.job != nil {
		a.friends.job.cancel()
		a.friends.job = nil
	}
	if previous == "rooms" {
		a.panel = "rooms"
	} else {
		a.goCurrentChat(false)
	}
	a.friends.focus = false
}

func (a *desktop) friendsDo(kind string, person friendPerson, action string) {
	a.ensureFriends()
	f := &a.friends
	if f.job != nil {
		f.job.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &friendsJob{cancel: cancel, result: make(chan friendsResult, 1), kind: kind, query: strings.TrimSpace(f.query), person: person}
	f.job = job
	f.status = "加载中……"
	session, server, registered := a.pass, a.serverURL, f.registered
	go func() {
		defer cancel()
		var out friendsResult
		defer func() { job.result <- out }()
		call := func(path string, body any, public bool) (friendsResponse, error) {
			return friendsRequest(ctx, session, server, "/api/social"+path, body, public)
		}
		if kind == "shared" {
			out.value, out.err = call("/profile?id="+url.QueryEscape(person.Profile.ID), nil, true)
			return
		}
		if session == nil {
			out.err = errLoginExpired
			return
		}
		if !registered {
			registration, err := call("/me", map[string]string{}, false)
			out.err = err
			if err == nil && registration.Profile != nil && registration.Profile.ID != session.profile.ID {
				out.err = friendError("")
			}
			if out.err != nil {
				return
			}
			out.registered = true
		}
		switch kind {
		case "register":
			return
		case "list":
			cursor := ""
			seen := map[string]bool{}
			for pages := 0; pages < 20; pages++ {
				var page friendsResponse
				page, out.err = call("/friends?cursor="+url.QueryEscape(cursor), nil, false)
				if out.err != nil {
					return
				}
				out.value.People = append(out.value.People, page.People...)
				if page.Next == "" {
					return
				}
				if seen[page.Next] {
					out.err = friendError("")
					return
				}
				seen[page.Next] = true
				cursor = page.Next
			}
			out.err = friendError("")
		case "search":
			out.value, out.err = call("/search?q="+url.QueryEscape(job.query), nil, false)
		case "relationship":
			out.value, out.err = call("/relationship?id="+url.QueryEscape(person.Profile.ID), nil, false)
		case "action":
			out.value, out.err = call("/friends", map[string]string{"peerId": person.Profile.ID, "requestId": person.RequestID, "action": action}, false)
		}
	}()
}

func (a *desktop) pollFriends(c *ui.Context) {
	f := &a.friends
	if f.server != "" && (f.auth != a.pass || f.server != a.serverURL) {
		a.closeFriends()
		return
	}
	if f.sharedID != "" {
		if f.sharedOverlay {
			if f.sharedContext != a.sharedProfileContext() || !a.profileOpen && !a.loginOpen {
				a.clearSharedProfile()
			}
		} else if a.panel != "friends" || f.resolved && !a.profileOpen && !a.loginOpen && (f.job == nil || f.job.kind != "shared") {
			a.clearSharedProfile()
		}
	}
	job := f.job
	if job == nil {
		return
	}
	select {
	case out := <-job.result:
		job.cancel()
		f.job = nil
		if errors.Is(out.err, errLoginExpired) && job.kind != "shared" {
			a.receive(serverEvent{Type: "auth-error", Error: errLoginExpired.Error()})
			a.closeFriends()
			a.friends.status = "请重新登录 SEKAI Pass。"
			return
		}
		if out.err != nil {
			if !errors.Is(out.err, context.Canceled) {
				f.status = out.err.Error()
			}
			return
		}
		f.registered = f.registered || out.registered
		f.status = ""
		switch job.kind {
		case "list":
			f.people = out.value.People
		case "search":
			if strings.TrimSpace(f.query) != job.query {
				return
			}
			f.results = out.value.People
			f.status = fmt.Sprintf("找到 %d 位用户", len(f.results))
			if len(f.results) == 0 {
				f.status = "未找到该用户。请尝试输入完整的 SEKAI ID，或确认对方是否曾登录过 Nightcord。"
			} else if out.value.More {
				f.status = "仅显示前 20 位用户。您可以输入完整 ID 或更精确的用户名，以缩小搜索范围。"
			}
		case "action", "relationship":
			if !validFriendState(out.value.State) {
				f.status = friendError("").Error()
				return
			}
			p := job.person
			p.State = out.value.State
			p.RequestID = out.value.RequestID
			if job.kind == "action" {
				f.people = replaceFriend(f.people, p, true)
				f.results = replaceFriend(f.results, p, false)
				f.confirm = ""
			}
			if a.profileOpen && a.profile.id == p.Profile.ID {
				f.profile = &p
			}
		case "shared":
			if out.value.Profile != nil && out.value.Profile.ID == job.person.Profile.ID {
				a.showSocialProfile(*out.value.Profile)
			} else {
				f.status = friendError("").Error()
			}
		}
	default:
		if c != nil {
			c.After(40 * time.Millisecond)
		}
	}
}

func replaceFriend(people []friendPerson, p friendPerson, add bool) []friendPerson {
	out := make([]friendPerson, 0, len(people)+1)
	found := false
	for _, old := range people {
		if old.Profile.ID == p.Profile.ID {
			found = true
			if p.State != "none" || !add {
				out = append(out, p)
			}
		} else {
			out = append(out, old)
		}
	}
	if !found && add && p.State != "none" {
		out = append(out, p)
	}
	return out
}

func (a *desktop) searchFriends() {
	a.clearSharedProfile()
	if id := sharedProfileID(a.friends.query); id != "" {
		a.friends.sharedID = id
		a.friendsDo("shared", friendPerson{Profile: roomProfile{ID: id}}, "")
		return
	}
	a.friends.sharedID = ""
	q := strings.TrimSpace(a.friends.query)
	if q == "" || len(utf16.Encode([]rune(q))) > 134 {
		a.friends.status = friendError("invalid_query").Error()
		return
	}
	a.friendsDo("search", friendPerson{}, "")
}

func (a *desktop) showSocialProfile(p roomProfile) {
	sharedID, sharedContext, sharedOverlay := a.friends.sharedID, a.friends.sharedContext, a.friends.sharedOverlay
	a.showProfile(memberFor(p.serverUser()), false)
	if sharedID == p.ID {
		a.friends.sharedID, a.friends.sharedContext, a.friends.sharedOverlay = sharedID, sharedContext, sharedOverlay
	}
	a.profile = memberFor(p.serverUser())
	a.profileView.known = ""
	a.profileView.snapshot = ""
	a.friends.resolved = true
	// showProfile already started the relationship lookup. Keep the relationship
	// unknown until it succeeds, including when the request fails or is canceled.
	a.friends.profile = &friendPerson{Profile: p}
}

package desktop

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

type roomDirectoryKey struct {
	mine   bool
	cursor string
}
type roomDirectoryPage struct {
	rooms []managedRoom
	next  string
	at    time.Time
}
type roomDirectoryState struct {
	cursor, next       string
	loaded, focusTitle bool
	cache              map[roomDirectoryKey]roomDirectoryPage
}

// main lists only the chosen page and keeps each page for 30 seconds. The
// cache lives with roomsState, which is discarded on account/server changes.
func (a *desktop) loadRoomDirectory(mine bool, cursor string, refresh bool) {
	r := &a.rooms
	if r.auth != a.pass {
		return
	}
	if r.job != nil {
		if r.job.action != "directory" {
			return
		}
		r.job.cancel()
		r.job = nil
	}
	r.directoryMine = mine
	r.directory.cursor, r.directory.next = cursor, ""
	r.directory.loaded, r.directory.focusTitle = false, true
	r.screen, r.problem, r.notice = "list", "", ""
	r.scroll = ui.ScrollState{}
	if mine {
		r.mine = nil
	} else {
		r.public = nil
	}
	if mine && a.pass == nil {
		r.directory.loaded = true
		return
	}
	if !a.live && a.pass == nil {
		return
	}
	if len(cursor) > 200 {
		r.problem = "用户房分页游标无效"
		return
	}
	key := roomDirectoryKey{mine, cursor}
	if !refresh {
		if page, ok := r.directory.cache[key]; ok && time.Since(page.at) < 30*time.Second {
			a.applyRoomDirectoryPage(page)
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	job := &roomsJob{cancel: cancel, result: make(chan roomsResult, 1), action: "directory", directoryKey: key}
	r.job = job
	s, origin, config := r.auth, r.origin, r.config
	if s == nil {
		s = &passSession{server: strings.TrimRight(a.serverURL, "/")}
	}
	if origin == "" {
		origin = accountOrigin
	}
	go func() {
		out := roomsResult{config: config}
		if config.Mode == "" {
			out.config, out.err = roomsRequest(ctx, s, origin, "GET", "/api/rooms/config", nil)
		}
		if out.err == nil && (out.config.Mode == "on" || out.config.Mode == "read-only") && (mine || out.config.Discovery) {
			path := "/api/rooms"
			if mine {
				path = "/api/me/rooms"
			}
			out.response, out.err = roomsRequest(ctx, s, origin, "GET", path+"?cursor="+url.QueryEscape(cursor), nil)
			if out.err == nil && out.response.Cursor != "" && (out.response.Cursor == cursor || len(out.response.Cursor) > 200) {
				out.err = errors.New("用户房分页游标未前进，请刷新列表")
			}
		}
		job.result <- out
	}()
}
func (a *desktop) applyRoomDirectoryPage(page roomDirectoryPage) {
	r := &a.rooms
	if r.directoryMine {
		r.mine = append([]managedRoom(nil), page.rooms...)
	} else {
		r.public = append([]managedRoom(nil), page.rooms...)
	}
	r.directory.next, r.directory.loaded = page.next, true
}
func (a *desktop) finishRoomDirectory(job *roomsJob, result roomsResult) {
	r := &a.rooms
	if a.panel != "rooms" || r.screen != "list" || r.directoryMine != job.directoryKey.mine || r.directory.cursor != job.directoryKey.cursor {
		return
	}
	if result.config.Mode != "" {
		r.config = result.config
	}
	if result.err != nil {
		r.problem = result.err.Error()
		return
	}
	page := roomDirectoryPage{rooms: result.response.Rooms, next: result.response.Cursor, at: time.Now()}
	if r.directory.cache == nil {
		r.directory.cache = map[roomDirectoryKey]roomDirectoryPage{}
	}
	r.directory.cache[job.directoryKey] = page
	a.applyRoomDirectoryPage(page)
}

package desktop

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

type dmResult struct {
	response      dmResponse
	conversations []dmConversation
	err           error
}

type dmJob struct {
	cancel   context.CancelFunc
	result   chan dmResult
	kind, id string
}

func (a *desktop) dmDo(kind, id, suffix string, body any) {
	d := &a.dm
	if d.auth == nil || d.job != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	job := &dmJob{cancel: cancel, result: make(chan dmResult, 1), kind: kind, id: id}

	d.job = job
	auth, origin := d.auth, d.origin
	d.problem = ""
	after := int64(0)
	if !a.devFeatures {
		after = d.syncedSeq
	} else if len(d.messages) > 0 {
		after = d.messages[len(d.messages)-1].Seq
	}
	go func() {
		var out dmResult
		request := func(method, path string, body any) dmResponse {
			if out.err != nil {
				return dmResponse{}
			}
			r, err := dmRequest(ctx, auth, origin, method, path, body)
			out.err = err
			return r
		}
		switch kind {
		case "refresh":
			cursor := ""
			for i := 0; i < 100; i++ {
				r := request("GET", "/api/dm/conversations?cursor="+url.QueryEscape(cursor), nil)
				for i := range r.Conversations {
					r.Conversations[i].Revision = r.Revision
				}
				out.conversations = append(out.conversations, r.Conversations...)
				if out.err != nil || r.Next == "" {
					break
				}
				if r.Next <= cursor {
					out.err = fmt.Errorf("私信分页游标未前进")
					break
				}
				cursor = r.Next
				if i == 99 {
					out.err = fmt.Errorf("会话过多，请稍后重试")
				}
			}
			visible := false
			for _, cv := range out.conversations {
				if cv.ID == id && !cv.Hidden {
					visible = true
				}
			}
			if id != "" && visible {
				out.response = request("GET", dmPath(id, fmt.Sprintf("/messages?after=%d", after)), nil)
			}
		case "history", "older", "locate":
			out.response = request("GET", dmPath(id, "/messages"+suffix), nil)
		case "create":
			out.response = request("POST", "/api/dm/conversations", body)
		default:
			out.response = request("POST", dmPath(id, suffix), body)
		}
		job.result <- out
	}()
}

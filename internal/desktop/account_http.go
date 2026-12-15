package desktop

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
)

// The caller selects the endpoint and decides whether it needs an account.
type accountRequest struct {
	method, address string
	origin, token   string
}

func (r accountRequest) request(ctx context.Context, body any, invalidAddress error) (*http.Request, error) {
	var data []byte
	if body != nil {
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.method, r.address, bytes.NewReader(data))
	if err != nil {
		return nil, invalidAddress
	}
	req.Header.Set("Origin", r.origin)
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return req, nil
}

func decodeAccountResponse(body io.Reader, result any) bool {
	const limit = 1 << 20
	raw, err := io.ReadAll(io.LimitReader(body, limit+1))
	return err == nil && len(raw) <= limit && json.Unmarshal(raw, result) == nil
}

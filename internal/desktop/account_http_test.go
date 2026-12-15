package desktop

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestAccountRequestHeaders(t *testing.T) {
	endpoint := accountRequest{method: http.MethodGet, address: "https://example.test/api", origin: accountOrigin}
	badAddress := errors.New("invalid endpoint")
	req, err := endpoint.request(t.Context(), nil, badAddress)
	if err != nil {
		t.Fatal(err)
	}
	if req.Body != http.NoBody || req.Header.Get("Origin") != accountOrigin || req.Header.Get("Authorization") != "" || req.Header.Get("Content-Type") != "" {
		t.Fatalf("unexpected headers or body for public GET: %v", req.Header)
	}
	endpoint.method, endpoint.token = http.MethodPost, "fixture"
	req, err = endpoint.request(t.Context(), map[string]string{"name": "夜"}, badAddress)
	if err != nil {
		t.Fatal(err)
	}
	defer req.Body.Close()
	raw, err := io.ReadAll(req.Body)
	if err != nil || string(raw) != `{"name":"夜"}` || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("Authorization") != "Bearer fixture" {
		t.Fatalf("unexpected POST: %v %q %v", req.Header, raw, err)
	}
	endpoint.address = "://"
	if _, err := endpoint.request(t.Context(), nil, badAddress); err != badAddress {
		t.Fatalf("endpoint error = %v", err)
	}
}

func TestAccountResponseLimit(t *testing.T) {
	// Trailing whitespace is valid JSON and still counts toward the wire limit.
	full := "{}" + strings.Repeat(" ", (1<<20)-2)
	if !decodeAccountResponse(strings.NewReader(full), &struct{}{}) {
		t.Fatal("rejected a response exactly at the limit")
	}
	for _, invalid := range []string{"", "{", "{}{}", full + " "} {
		if decodeAccountResponse(strings.NewReader(invalid), &struct{}{}) {
			t.Fatalf("accepted invalid response of length %d", len(invalid))
		}
	}
}

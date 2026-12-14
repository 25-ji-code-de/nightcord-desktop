package sekai

import (
	"encoding/base64"
	"net/url"
	"regexp"
	"strings"
)

var stampShorthandPattern = regexp.MustCompile(`(?i)\[stamp_?\d+\]`)

// Fields keeps editor descriptions in wire order; empty values are omitted.
type Fields struct{ pairs []string }

func (d *Fields) Add(key, value string) {
	if value != "" {
		d.pairs = append(d.pairs, key+"="+strings.ReplaceAll(url.QueryEscape(value), "+", "%20"))
	}
}

func (d *Fields) Flag(key string, on bool) {
	if on {
		d.Add(key, "true")
	}
}

// Inline protects payloads that would end a token or expand as a legacy stamp.
func (d Fields) Inline(kind, payload string) string {
	if strings.ContainsAny(payload, ">\r\n") || stampShorthandPattern.MatchString(payload) {
		d.Add("enc", "base64")
		payload = base64.StdEncoding.EncodeToString([]byte(payload))
	}
	return "<$SEKAI:" + kind + ":" + strings.Join(d.pairs, ";") + ":" + payload + ">"
}

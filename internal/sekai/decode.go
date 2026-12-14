// Package sekai handles the v2 wire grammar, independent of rendering and identity.
package sekai

import (
	"encoding/base64"
	"net/url"
	"strings"
	"unicode/utf8"
)

const maxPayload = 64 * 1024 // JavaScript String.length before base64 decoding.

type Token struct {
	Kind, Payload string
	Description   map[string]string
}

// Decode reads one token at the start of text. Zero consumed bytes leaves
// malformed input available to the caller as literal text.
func Decode(text string) (Token, int) {
	kind, cursor := header(text)
	if cursor == 0 {
		return Token{}, 0
	}
	stop := strings.IndexAny(text[cursor:], ":>\r\n")
	if stop < 0 {
		return Token{}, 0
	}
	stop += cursor
	var payload string
	var end int
	switch text[stop] {
	case ':':
		close := strings.IndexAny(text[stop+1:], ">\r\n")
		if close < 0 || text[stop+1+close] != '>' {
			return Token{}, 0
		}
		end = stop + 1 + close + 1
		payload = text[stop+1 : end-1]
	case '>':
		payload, end = block(text, stop+1)
		if end == 0 {
			return Token{}, 0
		}
	default:
		return Token{}, 0
	}
	if UTF16Length(payload) > maxPayload {
		return Token{}, 0
	}
	desc := description(text[cursor:stop])
	if strings.EqualFold(desc["enc"], "base64") {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil || !utf8.Valid(decoded) {
			return Token{}, 0
		}
		payload = string(decoded)
	}
	return Token{Kind: kind, Payload: payload, Description: desc}, end
}

func header(text string) (string, int) {
	const open = "<$SEKAI:"
	if !strings.HasPrefix(text, open) {
		return "", 0
	}
	cursor := len(open)
	start := cursor
	for cursor < len(text) {
		c := text[cursor]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || cursor > start && (c >= '0' && c <= '9' || c == '-')) {
			break
		}
		cursor++
	}
	if cursor == start || cursor >= len(text) || text[cursor] != ':' {
		return "", 0
	}
	return strings.ToLower(text[start:cursor]), cursor + 1
}

func description(text string) map[string]string {
	desc := make(map[string]string)
	for pair := range strings.SplitSeq(text, ";") {
		key, value, ok := strings.Cut(pair, "=")
		key = strings.TrimSpace(key)
		if ok && key != "" {
			decoded, err := url.QueryUnescape(value)
			if err != nil {
				decoded = strings.ReplaceAll(value, "+", " ")
			}
			desc[key] = decoded
		}
	}
	return desc
}

// A block consumes the closing line's newline, but not the following text.
func block(text string, start int) (string, int) {
	nl := strings.IndexByte(text[start:], '\n')
	if nl < 0 || strings.TrimSpace(text[start:start+nl+1]) != "" {
		return "", 0
	}
	start += nl + 1
	for line := start; line <= len(text); {
		current, _, more := strings.Cut(text[line:], "\n")
		end := line + len(current)
		if more {
			end++
		}
		if strings.TrimSpace(current) == "<&SEKAI>" {
			payload := strings.TrimSuffix(strings.TrimSuffix(text[start:line], "\n"), "\r")
			return payload, end
		}
		if !more {
			break
		}
		line = end
	}
	return "", 0
}

// UTF16Length counts the code units used for web message and payload limits.
func UTF16Length(text string) int {
	length := 0
	for _, r := range text {
		length++
		if r > 0xffff {
			length++
		}
	}
	return length
}

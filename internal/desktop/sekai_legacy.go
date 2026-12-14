package desktop

import (
	"regexp"
	"strings"
)

var legacyToken = regexp.MustCompile(`^\[(\w+):([^\]]+)\]`)
var legacyStamp = regexp.MustCompile(`(?i)^\[stamp_?(\d+)\]`)
var outgoingStamp = regexp.MustCompile(`(?i)\[stamp_?(\d+)\]`)
var librarySticker = regexp.MustCompile(`^\[([A-Za-z0-9-]+_[^\[\]:\r\n]+)\]`)

func legacySekaiAt(text string) (sekaiPart, int) {
	if m := legacyStamp.FindStringSubmatch(text); m != nil {
		return sekaiPart{kind: "stamp", raw: m[0], text: m[1]}, len(m[0])
	}
	if m := librarySticker.FindStringSubmatch(text); m != nil {
		return sekaiPart{kind: "stamp", raw: m[0], text: m[1], desc: map[string]string{"library": "true"}}, len(m[0])
	}
	m := legacyToken.FindStringSubmatch(text)
	if m == nil {
		return sekaiPart{}, 0
	}
	fields := strings.Split(m[2], "|")
	meta := func(i int) string {
		if i+1 < len(fields) {
			return fields[i+1]
		}
		return ""
	}
	p := sekaiPart{kind: strings.ToLower(m[1]), raw: m[0], text: fields[0], desc: map[string]string{}}
	switch p.kind {
	case "img":
		p.kind = "image"
		p.desc["alt"] = meta(0)
	case "sticker":
		p.kind = "stamp"
		p.desc["custom"] = "true"
	case "stamp":
	case "file":
		p.kind = "files"
		p.desc["name"] = meta(0)
		p.desc["size"] = meta(1)
	case "audio", "music":
		kind := p.kind
		p.kind = "files"
		p.desc["type"] = "audio/*"
		if kind == "music" {
			p.desc["title"] = meta(0)
			p.desc["artist"] = meta(1)
			p.desc["duration"] = meta(2)
		} else {
			p.desc["duration"] = meta(0)
		}
	case "link":
		p.kind = "embed"
		p.desc["title"] = meta(0)
		p.desc["desc"] = meta(1)
	case "color", "truecolor":
		preserve := p.kind == "truecolor"
		p.kind = "format"
		p.desc["color"] = p.text
		p.text = meta(0)
		if preserve {
			p.desc["preserve"] = "true"
		}
	case "re":
		p.kind = "reply"
		p.desc["preview"] = meta(0)
	case "code":
		p.desc["lang"] = p.text
		p.text = meta(0)
		if p.text == "" {
			p.text, p.desc["lang"] = fields[0], "plain"
		}
	default:
		// Preserve unknown tokens as a single literal unit, including any @names.
		p.kind = "unknown"
	}
	return p, len(m[0])
}

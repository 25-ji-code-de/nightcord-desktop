// Package mediaurl selects image representations for the Nightcord storage origin.
package mediaurl

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

const storageHost = "r2.nightcord.de5.net"
const DefaultBase = "https://" + storageHost

var storageImagePath = regexp.MustCompile(`(?i)^/(images|stickers)/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/?$`)

func Preview(source string, width int) string {
	return Resolve(source, DefaultBase, width, false)
}

func Original(source string) string {
	return Resolve(source, DefaultBase, 0, true)
}

// Resolve mirrors the web renderer, including relative references to a custom base.
// Non-storage paths and external URLs keep their original spelling.
func Resolve(source, base string, width int, original bool) string {
	if base == "" {
		base = DefaultBase
	}
	b, err := url.Parse(base)
	if err != nil || b.Host == "" {
		return source
	}
	u, err := url.Parse(source)
	if err != nil {
		return source
	}
	u = b.ResolveReference(u)
	if (u.Scheme != "https" && u.Scheme != "http") || u.Scheme != b.Scheme || host(u) != host(b) || !storageImagePath.MatchString(u.EscapedPath()) {
		return source
	}
	q := parseQuery(u.RawQuery)
	if original {
		q = q.without("preview", "w", "format").set("download", "1")
	} else {
		if q.first("download") == "1" {
			return source
		}
		if width != 480 && width != 960 && width != 1600 {
			width = 1600
		}
		q = q.without("download").set("preview", "1").set("w", strconv.Itoa(width))
	}
	u.RawQuery = q.encode()
	u.ForceQuery = false
	u.Host = host(u)
	return u.String()
}

// Both URL.origin and URL.href omit the default port.
func host(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" && !(u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80") {
		host += ":" + port
	}
	return host
}

// Imported/cached originals can also satisfy their local preview variants.
// Unrelated or signed sources still require the same original URL semantics.
func SameResource(stored, requested string) bool {
	if stored == requested {
		return true
	}
	return Original(stored) == Original(requested)
}

// Resource identity does not imply interchangeable bytes. A saved preview may
// only satisfy that exact representation; a saved original can also be scaled.
func CanReuse(stored, requested string) bool {
	if stored == requested {
		return true
	}
	if !SameResource(stored, requested) {
		return false
	}
	u, err := url.Parse(stored)
	if err != nil {
		return false
	}
	q := u.Query()
	return q.Get("download") == "1" || !q.Has("preview") && !q.Has("w") && !q.Has("format")
}

// Only original representations may satisfy a compressed preview or a later
// explicit original request. Never promote preview bytes to an original file.
func OriginalSources(source string) []string {
	original := Original(source)
	if original == source {
		u, err := url.Parse(source)
		if err != nil || u.Hostname() != storageHost || !storageImagePath.MatchString(u.EscapedPath()) {
			return nil
		}
	}
	u, err := url.Parse(original)
	if err != nil {
		return nil
	}
	var query []string
	for _, part := range strings.Split(u.RawQuery, "&") {
		key, _, _ := strings.Cut(part, "=")
		decoded, _ := url.QueryUnescape(key)
		if decoded != "download" && part != "" {
			query = append(query, part)
		}
	}
	u.RawQuery = strings.Join(query, "&")
	u.ForceQuery = false
	raw := u.String()
	if raw == source {
		return []string{original}
	}
	return []string{original, raw}
}

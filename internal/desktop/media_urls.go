package desktop

import (
	"net/url"
	"regexp"
	"strings"
)

const defaultMediaBase = "https://r2.nightcord.de5.net"

var storageImagePath = regexp.MustCompile(`(?i)^/(images|stickers)/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/?$`)

// mediaURL selects a representation without changing the message resource ID.
// Only main's configured storage origin and exact image/sticker UUID paths
// accept these parameters. Signed external URLs and ordinary files stay intact.
func mediaURL(source, base string, width int, original bool) string {
	if base == "" {
		base = defaultMediaBase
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
	origin := func(v *url.URL) string {
		port := v.Port()
		scheme := strings.ToLower(v.Scheme)
		if scheme == "https" && port == "443" || scheme == "http" && port == "80" {
			port = ""
		}
		return scheme + "://" + strings.ToLower(v.Hostname()) + ":" + port
	}
	if (u.Scheme != "https" && u.Scheme != "http") || origin(u) != origin(b) || !storageImagePath.MatchString(u.EscapedPath()) {
		return source
	}
	type pair struct{ k, v string }
	var params []pair
	for _, part := range strings.Split(u.RawQuery, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		k, _ = url.QueryUnescape(k)
		v, _ = url.QueryUnescape(v)
		params = append(params, pair{k, v})
	}
	if !original {
		for _, p := range params {
			if p.k == "download" {
				if p.v == "1" {
					return source
				}
				break
			}
		}
	}
	remove := func(key string) {
		out := params[:0]
		for _, p := range params {
			if p.k != key {
				out = append(out, p)
			}
		}
		params = out
	}
	set := func(key, value string) {
		out := params[:0]
		found := false
		for _, p := range params {
			if p.k == key {
				if found {
					continue
				}
				p.v = value
				found = true
			}
			out = append(out, p)
		}
		params = out
		if !found {
			params = append(params, pair{key, value})
		}
	}
	if original {
		remove("preview")
		remove("w")
		remove("format")
		set("download", "1")
	} else {
		remove("download")
		if width != 480 && width != 960 && width != 1600 {
			width = 1600
		}
		set("preview", "1")
		w := "1600"
		if width == 480 {
			w = "480"
		} else if width == 960 {
			w = "960"
		}
		set("w", w)
	}
	escape := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(s), "~", "%7E"), "%2A", "*")
	}
	var query []string
	for _, p := range params {
		query = append(query, escape(p.k)+"="+escape(p.v))
	}
	u.RawQuery = strings.Join(query, "&")
	u.ForceQuery = false
	// URL.origin comparison ignores the default port, as does URL.href.
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" && !(u.Scheme == "https" && port == "443" || u.Scheme == "http" && port == "80") {
		host += ":" + port
	}
	u.Host = host
	return u.String()
}

// Imported/cached originals can also satisfy their local preview variants.
// Unrelated or signed sources still require the same original URL semantics.
func sameImageResource(stored, requested string) bool {
	if stored == requested {
		return true
	}
	return mediaURL(stored, "", 0, true) == mediaURL(requested, "", 0, true)
}

// Resource identity does not imply interchangeable bytes. A saved preview may
// only satisfy that exact representation; a saved original can also be scaled.
func reusableImageRepresentation(stored, requested string) bool {
	if stored == requested {
		return true
	}
	if !sameImageResource(stored, requested) {
		return false
	}
	u, err := url.Parse(stored)
	if err != nil {
		return false
	}
	q := u.Query()
	return q.Get("download") == "1" || !q.Has("preview") && !q.Has("w") && !q.Has("format")
}

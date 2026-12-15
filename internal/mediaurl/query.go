package mediaurl

import (
	"net/url"
	"slices"
	"strings"
)

// URLSearchParams preserves the order of unrelated fields and replaces only
// the first occurrence of a key when setting it, removing later duplicates.
type param struct{ key, value string }
type query []param

func parseQuery(raw string) query {
	var q query
	for part := range strings.SplitSeq(raw, "&") {
		if part == "" {
			continue
		}
		k, v, _ := strings.Cut(part, "=")
		k, _ = url.QueryUnescape(k)
		v, _ = url.QueryUnescape(v)
		q = append(q, param{k, v})
	}
	return q
}

func (q query) first(key string) string {
	for _, p := range q {
		if p.key == key {
			return p.value
		}
	}
	return ""
}

func (q query) without(keys ...string) query {
	return slices.DeleteFunc(q, func(p param) bool { return slices.Contains(keys, p.key) })
}

func (q query) set(key, value string) query {
	for i, p := range q {
		if p.key == key {
			q[i].value = value
			return append(q[:i+1], q[i+1:].without(key)...)
		}
	}
	return append(q, param{key, value})
}

func (q query) encode() string {
	escape := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(url.QueryEscape(s), "~", "%7E"), "%2A", "*")
	}
	fields := make([]string, len(q))
	for i, p := range q {
		fields[i] = escape(p.key) + "=" + escape(p.value)
	}
	return strings.Join(fields, "&")
}

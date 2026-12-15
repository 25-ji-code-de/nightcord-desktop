package desktop

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
)

var resourceUUIDSpace = regexp.MustCompile(`[` + messageJSSpace + `]|%20`)

var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func safeResource(raw, kind string) string {
	raw = strings.Trim(raw, "\t\n\v\f\r \u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000\uFEFF")
	// Only a valid repaired UUID may lose internal whitespace. Legacy paths
	// and signed absolute URLs retain their exact resource identity.
	if !strings.Contains(raw, ":") && !strings.HasPrefix(raw, "//") {
		repaired := resourceUUIDSpace.ReplaceAllString(strings.TrimPrefix(raw, "/"), "")
		if uuidPattern.MatchString(repaired) {
			switch strings.ToLower(kind) {
			case "image", "images":
				return mediaurl.DefaultBase + "/images/" + repaired
			case "stamp", "sticker", "stickers":
				return mediaurl.DefaultBase + "/stickers/" + repaired
			default:
				return mediaurl.DefaultBase + "/files/" + repaired
			}
		}
	}
	if strings.HasPrefix(raw, "//") {
		raw = "https:" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if u.Scheme != "" {
		if (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" && u.User == nil {
			return raw
		}
		return ""
	}
	clean := strings.TrimPrefix(raw, "/")
	if clean == "" || strings.Contains(clean, "..") || strings.ContainsAny(clean, "\\?#") {
		return ""
	}
	return mediaurl.DefaultBase + "/" + clean
}

var stampNumber = regexp.MustCompile(`(?i)^(?:stamp[_-]?)?(\d+)$`)

func stampResource(p sekaiPart) string {
	if descBool(p, "custom") {
		return safeResource(p.text, "stamp")
	}
	name := strings.TrimSpace(p.text)
	if name == "" {
		return ""
	}
	if descBool(p, "library") {
		category, filename, ok := strings.Cut(name, "_")
		if ok {
			return "https://sticker.nightcord.de5.net/stickers/" + encodeURIComponent(strings.ToLower(category)) + "/" + encodeURIComponent(filename) + ".png"
		}
	}
	if m := stampNumber.FindStringSubmatch(name); m != nil {
		name = "stamp" + m[1]
	}
	return "https://sticker.nightcord.de5.net/stickers/" + url.PathEscape(strings.ToLower(name)) + ".png"
}

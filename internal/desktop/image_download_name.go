package desktop

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var originalEncodedName = regexp.MustCompile(`(?i)filename\*=UTF-8''([^;]+)`)
var originalPlainName = regexp.MustCompile(`(?i)filename="([^"]+)"|filename=([^;]+)`)
var originalImageExtension = regexp.MustCompile(`(?i)\.(?:jpe?g|png|webp|gif|heic|heif|avif|svg|bmp|tiff?)$`)

// Main prioritizes RFC 5987 UTF-8 filenames, then ordinary disposition names,
// then the actual response MIME. Saving must never encode a decoded preview.
func originalDownloadName(display, disposition, contentType string) string {
	name := display
	if name == "" {
		name = "image"
	}
	encoded, plain := originalEncodedName.FindStringSubmatch(disposition), originalPlainName.FindStringSubmatch(disposition)
	switch {
	case encoded != nil:
		if decoded, err := url.PathUnescape(encoded[1]); err == nil && utf8.ValidString(decoded) {
			name = decoded
		}
	case plain != nil:
		name = strings.TrimSpace(plain[1] + plain[2])
	default:
		mime, _, _ := strings.Cut(strings.ToLower(contentType), ";")
		extension := map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif", "image/heic": "heic", "image/heif": "heif", "image/avif": "avif", "image/svg+xml": "svg", "image/bmp": "bmp", "image/tiff": "tif"}[mime]
		if extension != "" {
			name = originalImageExtension.ReplaceAllString(name, "") + "." + extension
		}
	}
	// Match the web's slash replacement before applying Windows filename limits.
	name = strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r < 32 {
			return '_'
		}
		return r
	}, name)
	return fileSaveName(name)
}

func imageDownloadClient(configured *http.Client) *http.Client {
	if configured == nil {
		configured = &http.Client{Transport: mediaClient.Transport, Timeout: 30 * time.Minute}
	}
	return fileDownloadClient(configured)
}

package desktop

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type imageCacheMeta struct {
	ETag         string    `json:"etag,omitempty"`
	LastModified string    `json:"lastModified,omitempty"`
	FreshUntil   time.Time `json:"freshUntil"`
}

var imageDiskMu sync.Mutex

func imageCacheRoot() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return dir
}

// Only original representations may satisfy a compressed preview or a later
// explicit original request. Never promote preview bytes to an original file.
func originalCacheSources(source string) []string {
	original := mediaURL(source, "", 0, true)
	if original == source {
		u, err := url.Parse(source)
		if err != nil || u.Hostname() != "r2.nightcord.de5.net" || !storageImagePath.MatchString(u.EscapedPath()) {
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

func imageCacheName(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}
func readImageCache(dir, name string) ([]byte, imageCacheMeta) {
	var meta imageCacheMeta
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return nil, meta
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, imageMediaBytes+1))
	if err != nil || len(data) > imageMediaBytes {
		return nil, meta
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".json"))
	if err != nil || json.Unmarshal(raw, &meta) != nil {
		return data, imageCacheMeta{}
	}
	return data, meta
}
func imageCachePolicy(h http.Header, old imageCacheMeta) (imageCacheMeta, bool) {
	meta := imageCacheMeta{ETag: h.Get("ETag"), LastModified: h.Get("Last-Modified")}
	if meta.ETag == "" {
		meta.ETag = old.ETag
	}
	if meta.LastModified == "" {
		meta.LastModified = old.LastModified
	}
	cacheable := h.Get("Set-Cookie") == "" && h.Get("Vary") == ""
	fresh := 7 * 24 * time.Hour
	if expires, err := http.ParseTime(h.Get("Expires")); err == nil {
		fresh = time.Until(expires)
	}
	revalidate := false
	for part := range strings.SplitSeq(strings.ToLower(h.Get("Cache-Control")), ",") {
		part = strings.TrimSpace(part)
		switch part {
		case "no-store", "private":
			cacheable = false
		case "no-cache":
			revalidate = true
		default:
			if value, ok := strings.CutPrefix(part, "max-age="); ok {
				if seconds, err := strconv.ParseInt(strings.Trim(value, "\""), 10, 64); err == nil {
					fresh = time.Duration(max(int64(0), min(seconds, int64(365*24*3600)))) * time.Second
				}
			}
		}
	}
	if age, err := strconv.ParseInt(h.Get("Age"), 10, 64); err == nil {
		fresh -= time.Duration(max(int64(0), min(age, int64(365*24*3600)))) * time.Second
	}
	if revalidate {
		fresh = 0
	}
	meta.FreshUntil = time.Now().Add(fresh)
	return meta, cacheable
}

// Only validated pictures are written. Keep the old toolkit cache readable so
// existing offline images survive migration; never write its private format.
func fetchImageBytes(ctx context.Context, client *http.Client, source, root string) ([]byte, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if raw, found, err := officialMediaBytes(source); found {
		return raw, nil, err
	}
	name := imageCacheName(source)
	dir := filepath.Join(root, "nightcord-desktop", "images")
	var cached []byte
	var meta imageCacheMeta
	if root != "" {
		imageDiskMu.Lock()
		cached, meta = readImageCache(dir, name)
		if cached == nil {
			cached, meta = readImageCache(filepath.Join(root, "mygo-netimage"), name)
		}
		if cached == nil {
			for _, candidate := range originalCacheSources(source) {
				if candidate == source {
					continue
				}
				for _, cacheDir := range []string{dir, filepath.Join(root, "mygo-netimage")} {
					data, _ := readImageCache(cacheDir, imageCacheName(candidate))
					if data != nil {
						imageDiskMu.Unlock()
						return data, nil, nil
					}
				}
			}
		}
		imageDiskMu.Unlock()
	}
	if cached != nil && time.Now().Before(meta.FreshUntil) {
		return cached, nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return nil, nil, err
	}
	if cached != nil {
		req.Header.Set("If-None-Match", meta.ETag)
		req.Header.Set("If-Modified-Since", meta.LastModified)
	}
	res, err := client.Do(req)
	if err != nil {
		if cached != nil && ctx.Err() == nil {
			return cached, nil, nil
		}
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 && cached != nil {
		return cached, nil, nil
	}
	var data []byte
	if res.StatusCode == http.StatusNotModified && cached != nil {
		data = cached
	} else if res.StatusCode == http.StatusOK {
		data, err = io.ReadAll(io.LimitReader(res.Body, imageMediaBytes+1))
		if err != nil {
			return nil, nil, err
		}
		if len(data) > imageMediaBytes {
			return nil, nil, errors.New("图片超过读取限制，可打开原图查看。")
		}
		meta = imageCacheMeta{}
	} else {
		return nil, nil, errors.New("图片加载失败，请重试。")
	}
	meta, cacheable := imageCachePolicy(res.Header, meta)
	var store func()
	if root != "" {
		if cacheable {
			store = func() {
				if ctx.Err() == nil {
					writeImageCache(dir, name, data, meta)
				}
			}
		} else {
			forgetImageDisk(source, root)
		}
	}
	return data, store, nil
}
func forgetImageDisk(source, root string) {
	if root == "" {
		return
	}
	imageDiskMu.Lock()
	defer imageDiskMu.Unlock()
	for _, dir := range []string{filepath.Join(root, "nightcord-desktop", "images"), filepath.Join(root, "mygo-netimage")} {
		name := filepath.Join(dir, imageCacheName(source))
		os.Remove(name)
		os.Remove(name + ".json")
	}
}
func writeImageCache(dir, name string, data []byte, meta imageCacheMeta) {
	imageDiskMu.Lock()
	defer imageDiskMu.Unlock()
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	write := func(path string, data []byte) error {
		f, err := os.CreateTemp(dir, "image-*.tmp")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.Write(data)
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return err
		}
		return os.Rename(f.Name(), path)
	}
	path := filepath.Join(dir, name)
	// Remove the old metadata before replacing its body. A crash or failed
	// rename must never pair new bytes with an old freshness deadline.
	os.Remove(path + ".json")
	if write(path, data) != nil {
		return
	}
	raw, _ := json.Marshal(meta)
	if write(path+".json", raw) != nil {
		os.Remove(path)
		return
	}
	files, _ := os.ReadDir(dir)
	type item struct {
		name string
		size int64
		when time.Time
	}
	var all []item
	var total int64
	for _, file := range files {
		if len(file.Name()) != 64 || file.IsDir() {
			continue
		}
		if info, err := file.Info(); err == nil {
			total += info.Size()
			all = append(all, item{file.Name(), info.Size(), info.ModTime()})
		}
	}
	sort.Slice(all, func(i, j int) bool { return all[i].when.Before(all[j].when) })
	for _, file := range all {
		if total <= 256<<20 {
			break
		}
		if file.name == name {
			continue
		}
		os.Remove(filepath.Join(dir, file.name))
		os.Remove(filepath.Join(dir, file.name+".json"))
		total -= file.size
	}
}

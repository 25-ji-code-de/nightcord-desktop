package desktop

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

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
	cached, meta, original := lookupImageCache(root, source)
	if original || cached != nil && time.Now().Before(meta.FreshUntil) {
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
	if root == "" {
		return data, nil, nil
	}
	if !cacheable {
		forgetImageDisk(source, root)
		return data, nil, nil
	}
	store := func() {
		if ctx.Err() == nil {
			writeImageCache(imageCacheDirs(root)[0], imageCacheName(source), data, meta)
		}
	}
	return data, store, nil
}

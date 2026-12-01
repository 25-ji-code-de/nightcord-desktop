package desktop

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type sticker struct{ label, category, code, search, url string }

func parseStickerCatalog(raw []byte) ([]sticker, error) {
	var catalog map[string]map[string]string
	if err := json.Unmarshal(raw, &catalog); err != nil {
		return nil, err
	}
	var result []sticker
	for category, items := range catalog {
		for label, pinyin := range items {
			code := category + "_" + label
			if match := librarySticker.FindString("[" + code + "]"); match != "["+code+"]" {
				continue
			}
			p := sekaiPart{text: code, desc: map[string]string{"library": "true"}}
			result = append(result, sticker{label: label, category: category, code: code, search: strings.ToLower(label + pinyin), url: stampResource(p)})
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("贴纸目录为空")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].code < result[j].code })
	return result, nil
}

func loadStickerCatalog(dir string, endpoints []string, client *http.Client) ([]sticker, error) {
	path := filepath.Join(dir, "stickers.json")
	if raw, err := os.ReadFile(path); err == nil {
		if entries, err := parseStickerCatalog(raw); err == nil {
			if info, e := os.Stat(path); e == nil && time.Since(info.ModTime()) < 24*time.Hour {
				return entries, nil
			}
			_ = entries
		}
	}
	var last error
	for _, endpoint := range endpoints {
		res, err := client.Get(endpoint)
		if err != nil {
			last = err
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
		res.Body.Close()
		if err != nil {
			last = err
			continue
		}
		if res.StatusCode != http.StatusOK {
			last = fmt.Errorf("HTTP %d", res.StatusCode)
			continue
		}
		entries, err := parseStickerCatalog(raw)
		if err != nil {
			last = err
			continue
		}
		// A failed disk write must not prevent using a valid online catalog.
		if os.MkdirAll(dir, 0700) == nil {
			if f, err := os.CreateTemp(dir, "stickers-*.tmp"); err == nil {
				name := f.Name()
				_, err = f.Write(raw)
				closeErr := f.Close()
				if err == nil && closeErr == nil {
					_ = os.Rename(name, path)
				}
				_ = os.Remove(name)
			}
		}
		return entries, nil
	}
	if raw, e := os.ReadFile(path); e == nil {
		if entries, e := parseStickerCatalog(raw); e == nil {
			return entries, nil
		}
	}
	return nil, last
}

func (a *desktop) loadStickers() {
	a.ensureLocalMedia()
	if a.stickersLoading || len(a.stickers) > 0 {
		return
	}
	if raw, err := officialMediaFiles.ReadFile("assets/official/stickers.json"); err == nil {
		if entries, err := parseStickerCatalog(raw); err == nil {
			a.stickers, a.stickersError = entries, ""
			return
		}
	}
	owner := a.localMediaOwner()
	a.stickersLoading = true
	a.stickersError = ""
	go func() {
		dir, err := os.UserCacheDir()
		var entries []sticker
		if err == nil {
			entries, err = loadStickerCatalog(filepath.Join(dir, "nightcord-desktop", "catalog", owner), []string{"https://api.nightcord.de5.net/sekai/stickers/autocomplete.json", "https://sticker.nightcord.de5.net/autocomplete.json"}, &http.Client{Timeout: 15 * time.Second})
		}
		a.post(func() {
			if a.localMediaOwner() != owner {
				return
			}
			a.stickersLoading = false
			a.stickers = entries
			if err != nil {
				a.stickersError = "贴纸加载失败，请重试"
			}
		})
	}()
}

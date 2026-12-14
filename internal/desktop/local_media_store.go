package desktop

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/image/draw"
)

func readLocalMedia(root string) ([]localMediaEntry, string) {
	raw, err := os.ReadFile(filepath.Join(root, "index.json"))
	if os.IsNotExist(err) {
		return nil, ""
	}
	if err != nil || len(raw) > 1<<20 {
		return nil, "本地媒体索引无法读取"
	}
	var rows []localMediaEntry
	if json.Unmarshal(raw, &rows) != nil || len(rows) > 512 {
		return nil, "本地媒体索引无效"
	}
	out := []localMediaEntry{}
	seen := map[string]bool{}
	for _, e := range rows {
		if validScopeKey(e.Hash) && e.ID == e.Hash && !seen[e.ID] && e.Size > 0 && e.Size <= localMediaItemLimit && len(e.Name) <= 512 && len(e.Group) <= 128 && utf16Length(e.Token) <= 256 && (e.URL == "" || validLocalMediaURL(e.URL)) {
			out = append(out, e)
			seen[e.ID] = true
		}
	}
	return out, ""
}

func validLocalMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Host != "" && (u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1"))
}

func atomicMediaWrite(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".media-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func mediaDiskBytes(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if s, err := e.Info(); err == nil {
				total += s.Size()
			}
		}
		return nil
	})
	return total
}

func validateLocalMedia(data []byte) error {
	if len(data) == 0 || len(data) > localMediaItemLimit {
		return errors.New("图片需小于 8 MiB")
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return errors.New("仅支持有效的 PNG、JPEG、GIF 或 WebP 图片")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 16<<20 {
		return errors.New("图片尺寸超过 1600 万像素")
	}
	if _, err := localMediaBitmap(data); err != nil {
		return errors.New("图片数据损坏或格式不受支持")
	}
	return nil
}

func localMediaBitmap(data []byte) (src ui.ImageSource, err error) {
	// The toolkit's static decoder does not support animated WebP containers.
	// Use the same bounded native first-frame decoder as chat for those files.
	if format, formatErr := animationFormat(data); formatErr == nil && format == "webp" {
		defer func() {
			if recover() != nil {
				src, err = nil, errors.New("图片解码失败")
			}
		}()
		decoder, err := parseWebPAnimation(data)
		if err != nil {
			return nil, err
		}
		frame, err := decoder.Next()
		if err != nil {
			return nil, err
		}
		bounds := frame.Image.Bounds()
		scale := min(float64(1), 512/float64(bounds.Dx()), 512/float64(bounds.Dy()))
		pixels := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(bounds.Dx())*scale)), max(1, int(float64(bounds.Dy())*scale))))
		draw.ApproxBiLinear.Scale(pixels, pixels.Bounds(), frame.Image, bounds, draw.Src, nil)
		return ui.NewBitmap(pixels), nil
	}
	return ui.DecodeBitmapScaled(data, 512)
}

func (l *localMediaLibrary) saveIndex(rows []localMediaEntry) error {
	raw, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	if err = atomicMediaWrite(filepath.Join(l.root, "index.json"), raw); err == nil {
		l.entries = rows
	}
	return err
}

func (l *localMediaLibrary) store(data []byte, e localMediaEntry) error {
	if l.root == "" {
		return errors.New("请先配置本地数据目录")
	}
	if err := validateLocalMedia(data); err != nil {
		return err
	}
	e.Hash = imageCacheName(string(data))
	e.ID = e.Hash
	e.Size = int64(len(data))
	e.Saved = time.Now().UnixMilli()
	e.Name = string([]rune(e.Name)[:min(120, len([]rune(e.Name)))])
	e.Group = strings.TrimSpace(e.Group)
	if e.Group == "" {
		e.Group = "常用"
	}
	if utf16Length(e.Group) > 32 {
		return errors.New("分组名称最多 32 字符")
	}
	rows := append([]localMediaEntry{}, l.entries...)
	oldHashes := []string{}
	if e.URL != "" {
		filtered := rows[:0]
		for _, old := range rows {
			if old.URL == e.URL && old.Hash != e.Hash {
				oldHashes = append(oldHashes, old.Hash)
			} else {
				filtered = append(filtered, old)
			}
		}
		rows = filtered
	}
	replaced := false
	for i, v := range rows {
		if v.ID == e.ID {
			rows[i] = e
			replaced = true
			break
		}
	}
	if !replaced {
		rows = append(rows, e)
	}
	if len(rows) > 512 {
		return errors.New("最多保存 512 个条目，请先删除不用的资源")
	}
	var used int64
	for _, v := range rows {
		used += v.Size
	}
	extra := e.Size
	if _, err := os.Stat(filepath.Join(l.root, e.Hash)); err == nil {
		extra = 0
	}
	if used > localMediaDiskLimit || mediaDiskBytes(filepath.Dir(l.root))+extra > localMediaGlobalLimit {
		return errors.New("媒体库已达空间上限（当前用户 128 MiB，总计 512 MiB），请先删除资源")
	}
	path := filepath.Join(l.root, e.Hash)
	if err := atomicMediaWrite(path, data); err != nil {
		return err
	}
	if err := l.saveIndex(rows); err != nil {
		if !replaced {
			_ = os.Remove(path)
		}
		return err
	}
	delete(l.bitmaps, e.ID)
	for _, hash := range oldHashes {
		_ = os.Remove(filepath.Join(l.root, hash))
		delete(l.bitmaps, hash)
	}
	return nil
}

func (l *localMediaLibrary) remove(id string) error {
	rows := []localMediaEntry{}
	for _, e := range l.entries {
		if e.ID != id {
			rows = append(rows, e)
		}
	}
	if err := l.saveIndex(rows); err != nil {
		return err
	}
	delete(l.bitmaps, id)
	if validScopeKey(id) {
		if err := os.Remove(filepath.Join(l.root, id)); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (l *localMediaLibrary) image(e localMediaEntry) (ui.ImageSource, error) {
	if p := l.bitmaps[e.ID]; p != nil {
		return p, nil
	}
	raw, err := os.ReadFile(filepath.Join(l.root, e.Hash))
	if err != nil {
		return nil, err
	}
	if imageCacheName(string(raw)) != e.Hash {
		return nil, errors.New("缓存校验失败，请删除后重新缓存")
	}
	if err = validateLocalMedia(raw); err != nil {
		return nil, err
	}
	src, err := localMediaBitmap(raw)
	if err == nil {
		if len(l.bitmaps) >= 64 {
			l.bitmaps = map[string]ui.ImageSource{}
		}
		l.bitmaps[e.ID] = src
	}
	return src, err
}

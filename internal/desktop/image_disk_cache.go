package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/25-ji-code-de/nightcord-desktop/internal/mediaurl"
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

// Exact hits keep their freshness metadata. An original used to supply a
// preview can be returned offline even if its own freshness deadline passed.
func lookupImageCache(root, source string) (data []byte, meta imageCacheMeta, original bool) {
	if root == "" {
		return nil, meta, false
	}
	imageDiskMu.Lock()
	defer imageDiskMu.Unlock()
	dirs := imageCacheDirs(root)
	read := func(url string) ([]byte, imageCacheMeta) {
		name := imageCacheName(url)
		for _, dir := range dirs {
			if raw, m := readImageCache(dir, name); raw != nil {
				return raw, m
			}
		}
		return nil, imageCacheMeta{}
	}
	if data, meta = read(source); data != nil {
		return data, meta, false
	}
	for _, candidate := range mediaurl.OriginalSources(source) {
		if candidate != source {
			if data, _ = read(candidate); data != nil {
				return data, meta, true
			}
		}
	}
	return nil, meta, false
}

func imageCacheDirs(root string) [2]string {
	return [2]string{filepath.Join(root, "nightcord-desktop", "images"), filepath.Join(root, "mygo-netimage")}
}

func forgetImageDisk(source, root string) {
	if root == "" {
		return
	}
	imageDiskMu.Lock()
	defer imageDiskMu.Unlock()
	for _, dir := range imageCacheDirs(root) {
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
	trimImageCache(dir, name)
}

func trimImageCache(dir, name string) {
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

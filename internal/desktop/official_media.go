package desktop

import (
	"archive/zip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// The pinned catalogs and content-addressed PNG archive are produced by
// scripts/bundle-official-media.py. No runtime JS or CDN lookup is needed.
//
//go:embed assets/official/manifest.json assets/official/stickers.json
var officialMediaFiles embed.FS

//go:embed assets/official/media.zip
var officialMediaArchive string

type officialResource struct {
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}
type officialManifest struct {
	Resources map[string]officialResource `json:"resources"`
}
type officialBundle struct {
	manifest officialManifest
	files    map[string]*zip.File
}

var bundledMedia = readOfficialBundle()

func readOfficialBundle() officialBundle {
	var b officialBundle
	manifest, err := officialMediaFiles.ReadFile("assets/official/manifest.json")
	if err != nil || json.Unmarshal(manifest, &b.manifest) != nil {
		panic("invalid official media manifest")
	}
	archive, err := zip.NewReader(strings.NewReader(officialMediaArchive), int64(len(officialMediaArchive)))
	if err != nil {
		panic(err)
	}
	b.files = make(map[string]*zip.File, len(archive.File))
	for _, f := range archive.File {
		b.files[f.Name] = f
	}
	return b
}

// Exact URLs only: query strings, credentials and lookalike hosts must never
// resolve to unrelated embedded artwork. Missing entries use existing network
// paths; damaged bundled entries are errors, not silent network substitutions.
func officialMediaBytes(source string) ([]byte, bool, error) {
	entry, ok := bundledMedia.manifest.Resources[source]
	if !ok {
		return nil, false, nil
	}
	f := bundledMedia.files[entry.SHA256]
	if f == nil || entry.Bytes <= 0 || entry.Bytes > localMediaItemLimit || f.UncompressedSize64 != uint64(entry.Bytes) {
		return nil, true, errors.New("内置媒体资源无效")
	}
	reader, err := f.Open()
	if err != nil {
		return nil, true, err
	}
	defer reader.Close()
	raw, err := io.ReadAll(io.LimitReader(reader, int64(entry.Bytes)+1))
	if err != nil {
		return nil, true, err
	}
	sum := sha256.Sum256(raw)
	if len(raw) != entry.Bytes || hex.EncodeToString(sum[:]) != entry.SHA256 {
		return nil, true, errors.New("内置媒体校验失败")
	}
	return raw, true, nil
}

// Decoded images are bounded independently of the immutable archive. Entries
// already referenced by a frame remain alive until that frame releases them.
var officialPictures = struct {
	sync.Mutex
	images map[officialPictureKey]ui.ImageSource
	order  []officialPictureKey
	bytes  int64
}{images: make(map[officialPictureKey]ui.ImageSource)}

type officialPictureKey struct {
	hash string
	side int
}

func officialImage(source string, side int) (ui.ImageSource, bool, error) {
	resource, ok := bundledMedia.manifest.Resources[source]
	if !ok {
		return nil, false, nil
	}
	key := officialPictureKey{resource.SHA256, side}
	officialPictures.Lock()
	defer officialPictures.Unlock()
	if image := officialPictures.images[key]; image != nil {
		return image, true, nil
	}
	raw, _, err := officialMediaBytes(source)
	if err != nil {
		return nil, true, err
	}
	image, err := ui.DecodeBitmapScaled(raw, side)
	if err != nil {
		return nil, true, err
	}
	w, h := ui.ImageSize(image)
	size := int64(w) * int64(h) * 4
	for len(officialPictures.order) > 0 && (len(officialPictures.order) >= 128 || officialPictures.bytes+size > 32<<20) {
		oldest := officialPictures.order[0]
		ow, oh := ui.ImageSize(officialPictures.images[oldest])
		officialPictures.bytes -= int64(ow) * int64(oh) * 4
		delete(officialPictures.images, oldest)
		officialPictures.order = officialPictures.order[1:]
	}
	if size <= 32<<20 {
		officialPictures.images[key] = image
		officialPictures.order = append(officialPictures.order, key)
		officialPictures.bytes += size
	}
	return image, true, nil
}

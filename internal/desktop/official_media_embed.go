//go:build !lite

package desktop

import (
	"archive/zip"
	"embed"
	"encoding/json"
	"strings"
)

const officialMediaEmbedded = true

// The pinned catalogs and content-addressed PNG archive are produced by
// scripts/bundle-official-media.py. No runtime JS or CDN lookup is needed.
//
//go:embed assets/official/manifest.json assets/official/stickers.json
var officialMediaFiles embed.FS

//go:embed assets/official/media.zip
var officialMediaArchive string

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

func officialStickerCatalog() ([]byte, error) {
	return officialMediaFiles.ReadFile("assets/official/stickers.json")
}

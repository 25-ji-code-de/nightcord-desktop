//go:build lite

package desktop

import "io/fs"

const officialMediaEmbedded = false

// Empty maps are safe to query. Every runtime caller follows the same missing
// resource path as the full build, without opening files or parsing archives.
func readOfficialBundle() officialBundle      { return officialBundle{} }
func officialStickerCatalog() ([]byte, error) { return nil, fs.ErrNotExist }

package desktop

import (
	"embed"
	"fmt"
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
)

//go:embed assets/icons/*.svg
var iconFiles embed.FS

// Parse once; UI elements themselves must never be retained between frames.
var icons = loadIcons()

func loadIcons() map[string]*ui.SVG {
	result := make(map[string]*ui.SVG)
	entries, err := iconFiles.ReadDir("assets/icons")
	if err != nil {
		panic(err)
	}
	for _, entry := range entries {
		name := strings.TrimSuffix(path.Base(entry.Name()), ".svg")
		data, err := iconFiles.ReadFile("assets/icons/" + name + ".svg")
		if err != nil {
			panic(fmt.Errorf("load icon %s: %w", name, err))
		}
		result[name] = ui.MustParseSVG(data)
	}
	return result
}

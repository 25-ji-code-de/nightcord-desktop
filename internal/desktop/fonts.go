package desktop

import (
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Match the reference CSS font fallback order without bundling system fonts.
var referenceMono = sync.OnceValue(func() string {
	available := map[string]string{}
	for _, family := range ui.FontFamilies() {
		available[strings.ToLower(family.Name)] = family.Name
	}
	for _, name := range []string{"JetBrains Mono", "Cascadia Code", "Fira Code", "Menlo", "Monaco", "Consolas", "Noto Sans Mono"} {
		if found := available[strings.ToLower(name)]; found != "" {
			return found
		}
	}
	return "monospace"
})

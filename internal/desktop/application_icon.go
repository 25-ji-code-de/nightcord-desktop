package desktop

import _ "embed"

// The same original artwork supplies the native window and Windows PE icons.
//
//go:generate python ../../scripts/build-icon.py
//go:embed assets/application/nightcord.png
var applicationIcon []byte

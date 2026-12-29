// Package noctuaplugins embeds bundled Noctua plugins for offline installation.
package noctuaplugins

import "embed"

// ZLibrary holds the bundled Z-Library content source plugin files.
//
//go:embed zlibrary/plugin.json zlibrary/main.js
var ZLibrary embed.FS

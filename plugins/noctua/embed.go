// Package noctuaplugins embeds bundled Noctua plugins for offline installation.
package noctuaplugins

import "embed"

// BundledPlugin describes one official plugin embedded in the binary.
type BundledPlugin struct {
	ID            string
	Dir           string
	Files         []string
	FS            embed.FS
	DefaultWeight float64
}

// ZLibrary holds the bundled Z-Library content source plugin files.
//
//go:embed zlibrary/plugin.json zlibrary/main.js
var ZLibrary embed.FS

// WeReadCharts holds the bundled WeRead public chart discovery plugin files.
//
//go:embed weread-charts/plugin.json weread-charts/main.js
var WeReadCharts embed.FS

// DoubanCharts holds the bundled Douban Books public chart discovery plugin files.
//
//go:embed douban-charts/plugin.json douban-charts/main.js
var DoubanCharts embed.FS

// AppleBooksCharts holds the bundled Apple Books public chart discovery plugin files.
//
//go:embed apple-books-charts/plugin.json apple-books-charts/main.js
var AppleBooksCharts embed.FS

// OpenLibraryCharts holds the bundled Open Library public chart discovery plugin files.
//
//go:embed openlibrary-charts/plugin.json openlibrary-charts/main.js
var OpenLibraryCharts embed.FS

// Bundled enumerates every official plugin installed on desktop startup.
var Bundled = []BundledPlugin{
	{
		ID:            "noctua.zlibrary",
		Dir:           "zlibrary",
		Files:         []string{"plugin.json", "main.js"},
		FS:            ZLibrary,
		DefaultWeight: 0.85,
	},
	{
		ID:            "noctua.weread-charts",
		Dir:           "weread-charts",
		Files:         []string{"plugin.json", "main.js"},
		FS:            WeReadCharts,
		DefaultWeight: 1.0,
	},
	{
		ID:            "noctua.douban-charts",
		Dir:           "douban-charts",
		Files:         []string{"plugin.json", "main.js"},
		FS:            DoubanCharts,
		DefaultWeight: 0.95,
	},
	{
		ID:            "noctua.apple-books-charts",
		Dir:           "apple-books-charts",
		Files:         []string{"plugin.json", "main.js"},
		FS:            AppleBooksCharts,
		DefaultWeight: 0.65,
	},
	{
		ID:            "noctua.openlibrary-charts",
		Dir:           "openlibrary-charts",
		Files:         []string{"plugin.json", "main.js"},
		FS:            OpenLibraryCharts,
		DefaultWeight: 0.60,
	},
}

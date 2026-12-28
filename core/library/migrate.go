package library

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/joho/godotenv"
)

// MigrationReport counts only new physical files. A repeated migration is safe.
type MigrationReport struct {
	Imported   int
	Duplicates int
	Failed     int
}

// MigrateLegacyZLibConfig imports existing libraries without changing their
// contents or loading saved credentials into the process environment. Errors
// for individual books are returned together after all roots have been read.
func (s *Store) MigrateLegacyZLibConfig(legacyConfigDir string) (MigrationReport, error) {
	var report MigrationReport
	if legacyConfigDir == "" {
		return report, errors.New("empty legacy config directory")
	}
	base, err := filepath.Abs(legacyConfigDir)
	if err != nil {
		return report, err
	}
	roots := []string{"downloads", "library", "books"}
	var failures []error
	// Read just the directory fields from the v0.1 desktop settings.
	var desktop struct {
		DownloadDir string   `json:"download_dir"`
		LibraryDirs []string `json:"library_dirs"`
	}
	data, err := os.ReadFile(filepath.Join(base, "desktop.json"))
	if err == nil {
		if err = json.Unmarshal(data, &desktop); err != nil {
			failures = append(failures, fmt.Errorf("legacy desktop settings: %w", err))
			desktop.DownloadDir = ""
			desktop.LibraryDirs = nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		failures = append(failures, err)
	}
	if dir := strings.TrimSpace(desktop.DownloadDir); dir != "" {
		roots = append(roots, dir)
	} else if home, err := os.UserHomeDir(); err == nil && base == filepath.Join(home, ".config", "zlib") {
		roots = append(roots, filepath.Join(home, "Downloads", "ZLibBooks"))
	}
	roots = append(roots, desktop.LibraryDirs...)
	env, err := godotenv.Read(filepath.Join(base, ".env"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		failures = append(failures, errors.New("cannot read legacy directory settings"))
	}
	for _, key := range []string{"ZLIB_DOWNLOAD_DIR", "ZLIB_LIBRARY_DIR"} {
		if v := strings.TrimSpace(env[key]); v != "" {
			roots = append(roots, v)
		}
	}
	seen := map[string]bool{}
	for _, root := range roots {
		root = strings.TrimSpace(root)
		if root == "" {
			continue
		}
		if strings.HasPrefix(root, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				return report, err
			}
			root = filepath.Join(home, root[2:])
		}
		if !filepath.IsAbs(root) {
			root = filepath.Join(base, root)
		}
		root = filepath.Clean(root)
		if _, err = os.Lstat(root); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				failures = append(failures, err)
				return nil
			}
			if d.IsDir() {
				if seen[p] || p == s.dir || p != root && strings.HasPrefix(d.Name(), ".") {
					return fs.SkipDir
				}
				seen[p] = true
				return nil
			}
			if !d.Type().IsRegular() || strings.HasPrefix(d.Name(), ".") {
				return nil
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".epub", ".mobi", ".azw", ".azw3", ".fb2", ".docx", ".pdf", ".cbz", ".txt", ".html", ".htm", ".md", ".markdown", ".xhtml":
			default:
				return nil
			}
			var imported bool
			if _, err := s.importFile(context.Background(), p, ImportOptions{}, &imported); err != nil {
				report.Failed++
				failures = append(failures, fmt.Errorf("import %s: %w", d.Name(), err))
				return nil
			}
			if imported {
				report.Imported++
			} else {
				report.Duplicates++
			}
			return nil
		})
		if err != nil {
			failures = append(failures, err)
		}
	}
	return report, errors.Join(failures...)
}

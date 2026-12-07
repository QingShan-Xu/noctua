package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/heartleo/zlib/internal/config"
	"github.com/heartleo/zlib/internal/zlib"
)

const maxQueryCacheBytes = 4 << 20 // 4 MiB safety cap for persisted frontend query cache

// DesktopSettings stores desktop-specific preferences in ~/.config/zlib/desktop.json
// alongside the CLI's session.json, config.json, weread.json, and kindle.json.
type DesktopSettings struct {
	DownloadDir          string            `json:"download_dir"`
	LibraryDirs          []string          `json:"library_dirs,omitempty"`
	ProxyURL             string            `json:"proxy_url,omitempty"`
	WeReadProxyURL       string            `json:"weread_proxy_url,omitempty"`
	KindlePassword       string            `json:"kindle_password,omitempty"`
	GoogleBooksKey       string            `json:"google_books_key,omitempty"`
	WeReadAPIKey         string            `json:"weread_api_key,omitempty"`
	MetaSources          []string          `json:"meta_sources,omitempty"`
	NameLayout           string            `json:"name_layout,omitempty"`
	Theme                string            `json:"theme,omitempty"`
	ColorScheme          string            `json:"color_scheme,omitempty"`
	MirrorMode           string            `json:"mirror_mode,omitempty"` // auto | manual
	RemoteMirrors        []string          `json:"remote_mirrors,omitempty"`
	IgnoredUpdateVersion string            `json:"ignored_update_version,omitempty"`
	RecentSearches       []string          `json:"recent_searches,omitempty"`
	CachedProfile        *zlib.UserProfile `json:"cached_profile,omitempty"`
	HasKindlePwdHint     bool              `json:"has_kindle_pwd_hint,omitempty"`
}

var (
	settingsMu   sync.Mutex
	queryCacheMu sync.Mutex
)

func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "ZLibBooks"
	}
	return filepath.Join(home, "Downloads", "ZLibBooks")
}

func defaultDesktopSettings() DesktopSettings {
	return DesktopSettings{
		DownloadDir: defaultDownloadDir(),
		NameLayout:  "title-author",
		Theme:       "light",
		ColorScheme: "paper",
		MirrorMode:  "auto",
	}
}

func desktopSettingsPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "desktop.json"), nil
}

// LoadDesktopSettings loads ~/.config/zlib/desktop.json with sensible defaults.
func LoadDesktopSettings() (DesktopSettings, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	return loadDesktopSettingsLocked()
}

func loadDesktopSettingsLocked() (DesktopSettings, error) {
	def := defaultDesktopSettings()
	path, err := desktopSettingsPath()
	if err != nil {
		return def, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	var s DesktopSettings
	if err := json.Unmarshal(data, &s); err != nil {
		return def, err
	}
	if strings.TrimSpace(s.DownloadDir) == "" {
		s.DownloadDir = def.DownloadDir
	}
	if strings.TrimSpace(s.NameLayout) == "" {
		s.NameLayout = def.NameLayout
	}
	if strings.TrimSpace(s.Theme) == "" {
		s.Theme = def.Theme
	}
	if strings.TrimSpace(s.ColorScheme) == "" {
		s.ColorScheme = def.ColorScheme
	}
	if s.MirrorMode != "manual" {
		s.MirrorMode = "auto"
	}
	return s, nil
}

// SaveDesktopSettings atomically persists desktop settings with 0600 permissions.
func SaveDesktopSettings(s DesktopSettings) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()

	if strings.TrimSpace(s.DownloadDir) == "" {
		s.DownloadDir = defaultDownloadDir()
	}
	if strings.TrimSpace(s.NameLayout) == "" {
		s.NameLayout = "title-author"
	}
	if strings.TrimSpace(s.Theme) == "" {
		s.Theme = "light"
	}
	if strings.TrimSpace(s.ColorScheme) == "" {
		s.ColorScheme = "paper"
	}
	if s.MirrorMode != "manual" {
		s.MirrorMode = "auto"
	}
	s.HasKindlePwdHint = strings.TrimSpace(s.KindlePassword) != ""

	path, err := desktopSettingsPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".desktop.json-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// RedactForFrontend returns a copy of settings without exposing raw Kindle SMTP password.
func (s DesktopSettings) RedactForFrontend() DesktopSettings {
	out := s
	out.HasKindlePwdHint = strings.TrimSpace(s.KindlePassword) != ""
	out.KindlePassword = ""
	out.ProxyURL = ""
	return out
}

func queryCachePath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "query_cache.json"), nil
}

// LoadQueryCacheFile reads the persisted TanStack Query snapshot from ~/.config/zlib/query_cache.json.
func LoadQueryCacheFile() (string, error) {
	queryCacheMu.Lock()
	defer queryCacheMu.Unlock()

	path, err := queryCachePath()
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if info.Size() > maxQueryCacheBytes {
		_ = os.Remove(path)
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveQueryCacheFile atomically writes the serialized TanStack Query snapshot to disk.
func SaveQueryCacheFile(raw string) error {
	queryCacheMu.Lock()
	defer queryCacheMu.Unlock()

	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return removeQueryCacheFileLocked()
	}
	if len(trimmed) > maxQueryCacheBytes {
		return nil
	}
	path, err := queryCachePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".query_cache.json-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(trimmed); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// RemoveQueryCacheFile deletes ~/.config/zlib/query_cache.json if present.
func RemoveQueryCacheFile() error {
	queryCacheMu.Lock()
	defer queryCacheMu.Unlock()
	return removeQueryCacheFileLocked()
}

func removeQueryCacheFileLocked() error {
	path, err := queryCachePath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

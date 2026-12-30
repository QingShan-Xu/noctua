package plugin

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

const maxPackage = 32 << 20
const maxRegistry = 2 << 20

type InstallRequest struct {
	Path   string   `json:"path"`
	URL    string   `json:"url"`
	SHA256 string   `json:"sha256"`
	Root   *os.Root `json:"-"`
}

type Manager struct {
	dir     string
	opts    Options
	client  *http.Client
	secrets *secretVault
	mu      sync.RWMutex
	plugins map[string]*installed
}

type installed struct {
	info    model.InstalledPlugin
	dataDir string
	code    *program
	busy    chan struct{}
	digest  string
}

type state struct {
	Enabled     bool     `json:"enabled"`
	ShowOnHome  *bool    `json:"show_on_home,omitempty"`
	ChartWeight *float64 `json:"chart_weight,omitempty"`
	InstalledAt int64    `json:"installed_at"`
	SHA256      string   `json:"sha256"`
}

// DefaultChartWeight returns the built-in fusion weight for official plugins,
// defaulting to 1.0 for third-party plugins.
func DefaultChartWeight(pluginID string) float64 {
	switch pluginID {
	case "noctua.weread-charts":
		return 1.0
	case "noctua.douban-charts":
		return 0.95
	case "noctua.zlibrary":
		return 0.85
	case "noctua.apple-books-charts":
		return 0.65
	case "noctua.openlibrary-charts":
		return 0.60
	default:
		return 1.0
	}
}

func NewManager(dataDir string, opts Options) (*Manager, error) {
	if opts.MemoryLimit <= 0 {
		opts.MemoryLimit = 32 << 20
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 60 * time.Second
	}
	client, err := newClient(opts)
	if err != nil {
		return nil, err
	}
	m := &Manager{dir: filepath.Join(dataDir, "plugins"), opts: opts, client: client, plugins: make(map[string]*installed)}
	if err = os.MkdirAll(m.dir, 0700); err != nil {
		return nil, err
	}
	if m.secrets, err = newSecretVault(m.dir, opts.VaultKey); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(m.dir)
	if err != nil {
		return nil, err
	}
	for _, d := range entries {
		if !d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			continue
		}
		base := filepath.Join(m.dir, d.Name())
		raw, e := os.ReadFile(filepath.Join(base, "state.json"))
		if e != nil {
			return nil, e
		}
		var st state
		if e = json.Unmarshal(raw, &st); e != nil {
			return nil, e
		}
		p, e := prepare(base, st)
		if e != nil {
			return nil, fmt.Errorf("load plugin %s: %w", d.Name(), e)
		}
		if p.info.Manifest.ID != d.Name() || p.digest != st.SHA256 {
			return nil, errors.New("installed plugin identity or digest mismatch")
		}
		m.plugins[d.Name()] = p
	}
	return m, nil
}

func (m *Manager) Close() { m.client.CloseIdleConnections() }

func prepare(base string, st state) (*installed, error) {
	pkg := filepath.Join(base, "pkg")
	data := filepath.Join(base, "data")
	for _, dir := range []string{pkg, data} {
		if d, err := os.Lstat(dir); err != nil || !d.IsDir() {
			return nil, errors.New("invalid plugin directory")
		}
	}
	digest, err := DirectorySHA256(pkg)
	if err != nil {
		return nil, err
	}
	if st.SHA256 != "" && !strings.EqualFold(st.SHA256, digest) {
		return nil, errors.New("plugin package SHA-256 mismatch")
	}
	manifest, err := reader.LoadPluginManifest(filepath.Join(pkg, "plugin.json"))
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(manifest.ID) {
		return nil, fs.ErrInvalid
	}
	code, err := compile(pkg, manifest.Entrypoint)
	if err != nil {
		return nil, err
	}
	showOnHome := true
	if st.ShowOnHome != nil {
		showOnHome = *st.ShowOnHome
	}
	chartWeight := DefaultChartWeight(manifest.ID)
	if st.ChartWeight != nil {
		chartWeight = model.ClampChartWeight(*st.ChartWeight)
	}
	methods := code.module.Exports()
	supportsAuth := slices.Contains(methods, "authStep") || slices.Contains(methods, "authStatus")
	info := model.InstalledPlugin{Manifest: manifest, Enabled: st.Enabled, ShowOnHome: showOnHome, ChartWeight: chartWeight, SupportsAuth: supportsAuth, InstalledAt: st.InstalledAt, Methods: methods}
	return &installed{info: info, code: code, dataDir: data, digest: digest, busy: make(chan struct{}, 1)}, nil
}

func (p *installed) save(enabled, showOnHome bool, chartWeight float64) error {
	w := model.ClampChartWeight(chartWeight)
	b, err := json.Marshal(state{Enabled: enabled, ShowOnHome: &showOnHome, ChartWeight: &w, InstalledAt: p.info.InstalledAt, SHA256: p.digest})
	if err != nil {
		return err
	}
	dir := filepath.Dir(p.dataDir)
	tmp, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, "state.json"))
}

func bounded(r io.Reader, limit int64) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("plugin size limit exceeded")
	}
	return b, err
}

func (m *Manager) fetch(ctx context.Context, src string, limit int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, m.opts.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src, nil)
	if err != nil || req.URL.Scheme != "https" || req.URL.User != nil {
		return nil, errors.New("expected a public HTTPS URL")
	}
	res, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("package server returned HTTP %d", res.StatusCode)
	}
	return bounded(res.Body, limit)
}

func (m *Manager) LoadRegistry(ctx context.Context, src string) ([]model.PluginRegistryEntry, error) {
	if u, err := url.Parse(src); err == nil && u.IsAbs() && !filepath.IsAbs(src) {
		b, e := m.fetch(ctx, src, maxRegistry)
		if e != nil {
			return nil, e
		}
		return ReadRegistry(bytes.NewReader(b))
	}
	f, err := os.Open(src)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return ReadRegistry(f)
}

func ReadRegistry(r io.Reader) ([]model.PluginRegistryEntry, error) {
	raw, err := bounded(r, maxRegistry)
	if err != nil {
		return nil, err
	}
	var registry struct {
		Plugins []model.PluginRegistryEntry `json:"plugins"`
	}
	var dst any = &registry
	if bytes.HasPrefix(bytes.TrimSpace(raw), []byte("[")) {
		dst = &registry.Plugins
	}
	if err = jsonv2.Unmarshal(raw, dst, jsonv2.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	if registry.Plugins == nil {
		return nil, fs.ErrInvalid
	}
	for _, p := range registry.Plugins {
		if b, e := hex.DecodeString(p.SHA256); e != nil || len(b) != sha256.Size || p.ID == "" || p.PackageURL == "" {
			return nil, errors.New("incomplete plugin registry entry")
		}
	}
	return registry.Plugins, nil
}

func (m *Manager) InstallFromDir(srcDir, expectedSHA256 string) (model.InstalledPlugin, error) {
	return m.Install(context.Background(), InstallRequest{Path: srcDir, SHA256: expectedSHA256})
}

func (m *Manager) Install(ctx context.Context, req InstallRequest) (model.InstalledPlugin, error) {
	var zero model.InstalledPlugin
	if (req.Path == "") == (req.URL == "") {
		return zero, errors.New("specify one package source")
	}
	var blob []byte
	var src fs.FS
	var err error
	if req.URL != "" {
		if len(req.SHA256) != 64 {
			return zero, errors.New("remote install requires SHA-256")
		}
		blob, err = m.fetch(ctx, req.URL, maxPackage)
	} else {
		var f *os.File
		if req.Root != nil {
			f, err = req.Root.Open(req.Path)
		} else {
			f, err = os.Open(req.Path)
		}
		if err != nil {
			return zero, err
		}
		defer f.Close()
		stat, e := f.Stat()
		if e != nil {
			return zero, e
		}
		switch {
		case stat.IsDir():
			var root *os.Root
			if req.Root != nil {
				root, err = req.Root.OpenRoot(req.Path)
			} else {
				root, err = os.OpenRoot(req.Path)
			}
			if err != nil {
				return zero, err
			}
			defer root.Close()
			src = root.FS()
		case stat.Mode().IsRegular():
			blob, err = bounded(f, maxPackage)
		default:
			return zero, fs.ErrInvalid
		}
	}
	if err != nil {
		return zero, err
	}
	st := state{Enabled: true, InstalledAt: time.Now().UnixMilli(), SHA256: req.SHA256}
	if src == nil {
		if req.SHA256 != "" && !strings.EqualFold(req.SHA256, fmt.Sprintf("%x", sha256.Sum256(blob))) {
			return zero, errors.New("zip SHA-256 mismatch")
		}
		st.SHA256 = ""
		z, e := zip.NewReader(bytes.NewReader(blob), int64(len(blob)))
		if e != nil {
			return zero, e
		}
		for _, f := range z.File {
			if !safeName(strings.TrimSuffix(f.Name, "/")) || f.Mode()&fs.ModeSymlink != 0 {
				return zero, fs.ErrPermission
			}
		}
		src = z
		if _, e = fs.Stat(src, "plugin.json"); e != nil {
			dirs, e := fs.ReadDir(src, ".")
			if e != nil || len(dirs) != 1 || !dirs[0].IsDir() {
				return zero, errors.New("missing plugin.json")
			}
			src, err = fs.Sub(src, dirs[0].Name())
			if err != nil {
				return zero, err
			}
		}
	}
	base, err := os.MkdirTemp(m.dir, ".install-*")
	if err != nil {
		return zero, err
	}
	defer os.RemoveAll(base)
	for _, d := range []string{"data", "pkg"} {
		if err = os.Mkdir(filepath.Join(base, d), 0700); err != nil {
			return zero, err
		}
	}
	if _, err = walkPackage(ctx, src, filepath.Join(base, "pkg")); err != nil {
		return zero, err
	}
	p, err := prepare(base, st)
	if err != nil {
		return zero, err
	}
	if req.SHA256 == "" && p.info.Manifest.SHA256 == "" {
		return zero, errors.New("missing plugin SHA-256")
	}
	if err = p.save(true, true, p.info.ChartWeight); err != nil {
		return zero, err
	}
	id := p.info.Manifest.ID
	dst := filepath.Join(m.dir, id)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, e := os.Lstat(dst); !errors.Is(e, fs.ErrNotExist) {
		return zero, fs.ErrExist
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	if err = os.Rename(base, dst); err != nil {
		return zero, err
	}
	p.dataDir = filepath.Join(dst, "data")
	p.code.dir = filepath.Join(dst, "pkg")
	m.plugins[id] = p
	return p.snapshot(), nil
}

func safeName(name string) bool {
	return name != "." && fs.ValidPath(name) && !strings.ContainsAny(name, "\\:") && filepath.IsLocal(filepath.FromSlash(name))
}

// DirectorySHA256 hashes each slash-separated name, NUL and binary file
// digest in fs.WalkDir order. Empty directories carry no executable content.
func DirectorySHA256(dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return walkPackage(context.Background(), root.FS(), "")
}

func walkPackage(ctx context.Context, src fs.FS, dst string) (string, error) {
	hash := sha256.New()
	left := int64(maxPackage)
	count := 0
	err := fs.WalkDir(src, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		count++
		if count > 1024 || len(name) > 512 || !safeName(name) || d.Type()&fs.ModeSymlink != 0 {
			return fs.ErrPermission
		}
		target := filepath.Join(dst, filepath.FromSlash(name))
		if d.IsDir() {
			if dst != "" {
				return os.Mkdir(target, 0700)
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return fs.ErrInvalid
		}
		f, e := src.Open(name)
		if e != nil {
			return e
		}
		defer f.Close()
		data, e := bounded(f, left)
		if e != nil {
			return e
		}
		left -= int64(len(data))
		h := sha256.Sum256(data)
		io.WriteString(hash, name+"\x00")
		hash.Write(h[:])
		if dst != "" {
			return os.WriteFile(target, data, 0400)
		}
		return nil
	})
	return hex.EncodeToString(hash.Sum(nil)), err
}

func (p *installed) snapshot() model.InstalledPlugin {
	info := p.info
	info.Methods = slices.Clone(info.Methods)
	info.Manifest.Permissions = slices.Clone(info.Manifest.Permissions)
	info.Manifest.Capabilities = slices.Clone(info.Manifest.Capabilities)
	return info
}

func (m *Manager) List() []model.InstalledPlugin {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]model.InstalledPlugin, 0, len(m.plugins))
	for _, p := range m.plugins {
		out = append(out, p.snapshot())
	}
	slices.SortFunc(out, func(a, b model.InstalledPlugin) int { return cmp.Compare(a.Manifest.ID, b.Manifest.ID) })
	return out
}

func (m *Manager) Get(id string) (model.InstalledPlugin, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if p := m.plugins[id]; p != nil {
		return p.snapshot(), nil
	}
	return model.InstalledPlugin{}, fs.ErrNotExist
}

func (m *Manager) SetEnabled(id string, enabled bool) (model.InstalledPlugin, error) {
	p, release, err := m.acquire(context.Background(), id)
	if err != nil {
		return model.InstalledPlugin{}, err
	}
	defer release()
	m.mu.RLock()
	showOnHome := p.info.ShowOnHome
	chartWeight := p.info.ChartWeight
	m.mu.RUnlock()
	if err = p.save(enabled, showOnHome, chartWeight); err != nil {
		return model.InstalledPlugin{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p.info.Enabled = enabled
	return p.snapshot(), nil
}

func (m *Manager) SetShowOnHome(id string, show bool) (model.InstalledPlugin, error) {
	p, release, err := m.acquire(context.Background(), id)
	if err != nil {
		return model.InstalledPlugin{}, err
	}
	defer release()
	m.mu.RLock()
	enabled := p.info.Enabled
	chartWeight := p.info.ChartWeight
	m.mu.RUnlock()
	if err = p.save(enabled, show, chartWeight); err != nil {
		return model.InstalledPlugin{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p.info.ShowOnHome = show
	return p.snapshot(), nil
}

func (m *Manager) SetChartWeight(id string, weight float64) (model.InstalledPlugin, error) {
	p, release, err := m.acquire(context.Background(), id)
	if err != nil {
		return model.InstalledPlugin{}, err
	}
	defer release()
	w := model.ClampChartWeight(weight)
	m.mu.RLock()
	enabled := p.info.Enabled
	showOnHome := p.info.ShowOnHome
	m.mu.RUnlock()
	if err = p.save(enabled, showOnHome, w); err != nil {
		return model.InstalledPlugin{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	p.info.ChartWeight = w
	return p.snapshot(), nil
}

func (m *Manager) Uninstall(id string) error {
	_, release, err := m.acquire(context.Background(), id)
	if err != nil {
		return err
	}
	defer release()
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.secrets != nil {
		_ = m.secrets.Clear(id)
	}
	if err = os.RemoveAll(filepath.Join(m.dir, id)); err != nil {
		return err
	}
	delete(m.plugins, id)
	return nil
}

// Wait only on this installation. A slow call must not prevent another
// ID from running, installing or disabling its own plugin.
func (m *Manager) acquire(ctx context.Context, id string) (*installed, func(), error) {
	m.mu.RLock()
	p := m.plugins[id]
	m.mu.RUnlock()
	if p == nil {
		return nil, nil, fs.ErrNotExist
	}
	select {
	case p.busy <- struct{}{}:
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	}
	release := func() { <-p.busy }
	m.mu.RLock()
	current := m.plugins[id]
	m.mu.RUnlock()
	if current != p {
		release()
		return nil, nil, fs.ErrNotExist
	}
	return p, release, nil
}

func (m *Manager) lock(ctx context.Context, id string, cap model.PluginCapability) (*installed, func(), error) {
	p, release, err := m.acquire(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !p.info.Enabled || cap != "" && !slices.Contains(p.info.Manifest.Capabilities, cap) {
		release()
		return nil, nil, fs.ErrPermission
	}
	return p, release, nil
}

func (m *Manager) Call(ctx context.Context, id, method string, args ...any) (model.PluginCallResult, error) {
	p, release, err := m.lock(ctx, id, "")
	if err != nil {
		return model.PluginCallResult{}, err
	}
	defer release()
	return m.invoke(ctx, p, method, args...)
}

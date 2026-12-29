package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/MoeForge/moejs"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/source"
	"github.com/heartleo/zlib/internal/ebookmeta"
)

// PublicError carries a message explicitly returned for display, never a
// JavaScript stack trace, filesystem error or transport error.
type PublicError struct{ Message string }

func (e *PublicError) Error() string { return e.Message }

type ErrAuthRequired struct {
	PluginID string `json:"plugin_id"`
	Message  string `json:"message"`
}

func (e *ErrAuthRequired) Error() string {
	return "plugin " + e.PluginID + " requires authentication: " + e.Message
}

func (e *ErrAuthRequired) AuthRequired() bool { return true }

var (
	_ source.Provider      = (*provider)(nil)
	_ source.ChartProvider = (*provider)(nil)
)

type provider struct {
	manager  *Manager
	id, name string
}

func (m *Manager) Provider(id string) (source.Provider, error) {
	info, err := m.Get(id)
	if err != nil {
		return nil, err
	}
	if !info.Enabled || !slices.Contains(info.Manifest.Capabilities, model.PluginCapContentSource) {
		return nil, fs.ErrPermission
	}
	return &provider{m, id, info.Manifest.Name}, nil
}

func (p *provider) ID() string { return p.id }

func (p *provider) Name() string { return p.name }

func (p *provider) Kind() model.SourceKind { return model.SourceKindPlugin }

func (m *Manager) business(ctx context.Context, p *installed, method string, args ...any) (model.PluginCallResult, error) {
	r, err := m.invoke(ctx, p, method, args...)
	if err == nil && r.NeedsAuth {
		err = &ErrAuthRequired{p.info.Manifest.ID, r.Message}
	} else if err == nil && len(r.Result) > 0 && r.Result[0] == '{' {
		var result struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(r.Result, &result) == nil && result.Error != "" {
			err = &PublicError{result.Error}
		}
	}
	return r, err
}

func (p *provider) read(ctx context.Context, dst any, method string, args ...any) error {
	plugin, release, err := p.manager.lock(ctx, p.id, model.PluginCapContentSource)
	if err != nil {
		return err
	}
	defer release()
	r, err := p.manager.business(ctx, plugin, method, args...)
	if errors.Is(err, moejs.ErrHookNotFound) {
		switch method {
		case "getTOC", "getChapter":
			return source.ErrAcquisitionOnly
		case "search":
			return source.ErrNoSearch
		}
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(r.Result, dst)
}

func (p *provider) books(ctx context.Context, method, value string, page int) ([]model.SourceBook, error) {
	var books []model.SourceBook
	err := p.read(ctx, &books, method, value, max(1, page))
	for i := range books {
		books[i].SourceID, books[i].SourceName = p.id, p.name
	}
	return books, err
}

func (p *provider) Search(ctx context.Context, q string, page int) ([]model.SourceBook, error) {
	return p.books(ctx, "search", q, page)
}

func (p *provider) Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error) {
	return p.books(ctx, "discover", category, page)
}

func (p *provider) Categories(ctx context.Context) ([]model.SourceCategory, error) {
	var v []model.SourceCategory
	err := p.read(ctx, &v, "categories")
	return v, err
}

func (p *provider) Charts(ctx context.Context) ([]model.SourceChart, error) {
	var charts []model.SourceChart
	err := p.read(ctx, &charts, "charts")
	if errors.Is(err, moejs.ErrHookNotFound) {
		cats, catErr := p.Categories(ctx)
		if catErr != nil {
			if errors.Is(catErr, moejs.ErrHookNotFound) {
				return []model.SourceChart{}, nil
			}
			return nil, catErr
		}
		out := make([]model.SourceChart, 0)
		for _, c := range cats {
			if strings.EqualFold(c.Kind, "chart") {
				id := c.URL
				if id == "" {
					id = c.Name
				}
				out = append(out, model.SourceChart{ID: id, Name: c.Name})
			}
		}
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	return charts, nil
}

func (p *provider) Chart(ctx context.Context, chartID, category string, page int) ([]model.SourceBook, error) {
	var books []model.SourceBook
	err := p.read(ctx, &books, "chart", chartID, category, max(1, page))
	if errors.Is(err, moejs.ErrHookNotFound) {
		if category == "" {
			return p.Discover(ctx, chartID, page)
		}
		target := category
		if !strings.HasPrefix(target, "q:") {
			target = "q:" + target
		}
		return p.Discover(ctx, target, page)
	}
	if err != nil {
		return nil, err
	}
	for i := range books {
		books[i].SourceID, books[i].SourceName = p.id, p.name
	}
	return books, nil
}

func (p *provider) GetDetail(ctx context.Context, ref string) (model.SourceBook, error) {
	var b model.SourceBook
	err := p.read(ctx, &b, "getDetail", ref)
	b.SourceID, b.SourceName = p.id, p.name
	return b, err
}

func (p *provider) GetTOC(ctx context.Context, ref string) ([]model.Chapter, error) {
	var v []model.Chapter
	err := p.read(ctx, &v, "getTOC", ref)
	return v, err
}

func (p *provider) GetContent(ctx context.Context, href string) (string, error) {
	var v string
	err := p.read(ctx, &v, "getChapter", href)
	return v, err
}

func transferDir(p *installed, name string) (*os.Root, error) {
	root, err := os.OpenRoot(p.dataDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if err = root.Mkdir(name, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	d, err := root.Lstat(name)
	if err != nil || !d.IsDir() {
		return nil, fs.ErrPermission
	}
	return root.OpenRoot(name)
}

var extension = regexp.MustCompile("^[a-zA-Z0-9]{1,12}$")

// Acquire moves the verified file out of JavaScript's reach before handing
// the path to ImportFile. The caller owns the temporary file.
func (m *Manager) Acquire(ctx context.Context, id, ref string) (string, error) {
	p, release, err := m.lock(ctx, id, model.PluginCapContentSource)
	if err != nil {
		return "", err
	}
	defer release()
	dir, err := transferDir(p, ".downloads")
	if err != nil {
		return "", err
	}
	defer dir.Close()
	const prefix = "/data/.downloads/"
	name := model.NewID() + ".bin"
	defer dir.Remove(name)
	r, err := m.business(ctx, p, "download", ref, prefix+name)
	if err != nil {
		return "", err
	}
	var result struct {
		Path   string `json:"path"`
		Format string `json:"format"`
	}
	if len(r.Result) > 0 && r.Result[0] == '"' {
		err = json.Unmarshal(r.Result, &result.Path)
	} else if len(r.Result) > 0 && r.Result[0] == '{' {
		err = json.Unmarshal(r.Result, &result)
	}
	if err != nil {
		return "", err
	}
	if result.Path != "" {
		n, ok := strings.CutPrefix(result.Path, prefix)
		if !ok || !safeName(n) || path.Base(n) != n {
			return "", fs.ErrPermission
		}
		if name != n {
			name = n
			defer dir.Remove(name)
		}
	}
	stat, err := dir.Lstat(name)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
		return "", errors.New("plugin download is missing, empty or unsafe")
	}
	ext := strings.TrimPrefix(path.Ext(name), ".")
	if result.Format != "" {
		ext = strings.TrimPrefix(result.Format, ".")
	}
	if ext == "" || strings.EqualFold(ext, "bin") {
		file, e := dir.Open(name)
		if e != nil {
			return "", e
		}
		detected, e := ebookmeta.Detect(file, stat.Size())
		file.Close()
		if e == nil {
			ext = string(detected)
		}
	}
	if !extension.MatchString(ext) {
		return "", fs.ErrInvalid
	}
	// Recheck identity after the move. A name supplied by the plugin can
	// never select the destination or overwrite another plugin's files.
	root, err := os.OpenRoot(m.dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	src := filepath.Join(id, "data", ".downloads", name)
	dst := ".import-" + model.NewID() + "." + strings.ToLower(ext)
	if err = root.Rename(src, dst); err != nil {
		return "", err
	}
	f, err := root.Lstat(dst)
	if err != nil || !os.SameFile(stat, f) {
		root.Remove(dst)
		return "", fs.ErrPermission
	}
	return filepath.Join(m.dir, dst), nil
}

func (m *Manager) Deliver(ctx context.Context, id, src string, meta any) (model.PluginCallResult, error) {
	var zero model.PluginCallResult
	p, release, err := m.lock(ctx, id, model.PluginCapDeliver)
	if err != nil {
		return zero, err
	}
	defer release()
	dir, err := transferDir(p, ".inbox")
	if err != nil {
		return zero, err
	}
	defer dir.Close()
	in, err := os.Open(src)
	if err != nil {
		return zero, err
	}
	defer in.Close()
	ext := strings.TrimPrefix(filepath.Ext(src), ".")
	name := model.NewID()
	if extension.MatchString(ext) {
		name += "." + ext
	}
	f, err := dir.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return zero, err
	}
	defer dir.Remove(name)
	_, err = io.Copy(f, in)
	if err = errors.Join(err, f.Close()); err != nil {
		return zero, err
	}
	return m.business(ctx, p, "deliver", "/data/.inbox/"+name, meta)
}

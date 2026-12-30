package service

import (
	"context"
	"io/fs"
	"os"
	"slices"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
)

func (a *App) registerPlugin(info model.InstalledPlugin) {
	if !slices.Contains(info.Manifest.Capabilities, model.PluginCapContentSource) {
		return
	}
	id := info.Manifest.ID
	if !info.Enabled {
		a.Sources.Unregister(id)
		return
	}
	if p, err := a.Plugins.Provider(id); err == nil {
		a.Sources.Register(p, true)
	}
}

func (a *App) ListPlugins() []model.InstalledPlugin { return a.Plugins.List() }

func (a *App) LoadPluginRegistry(ctx context.Context, source string) ([]model.PluginRegistryEntry, error) {
	return a.Plugins.LoadRegistry(ctx, source)
}

func (a *App) InstallPlugin(ctx context.Context, req plugin.InstallRequest) (model.InstalledPlugin, error) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	info, err := a.Plugins.Install(ctx, req)
	if err == nil {
		if _, ok := a.Sources.Provider(info.Manifest.ID); ok {
			a.Plugins.Uninstall(info.Manifest.ID)
			return model.InstalledPlugin{}, fs.ErrExist
		}
		a.registerPlugin(info)
	}
	return info, err
}

func (a *App) SetPluginEnabled(id string, enabled bool) (model.InstalledPlugin, error) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	info, err := a.Plugins.SetEnabled(id, enabled)
	if err == nil {
		a.registerPlugin(info)
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return info, err
}

func (a *App) SetPluginShowOnHome(id string, show bool) (model.InstalledPlugin, error) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	info, err := a.Plugins.SetShowOnHome(id, show)
	if err == nil {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return info, err
}

func (a *App) SetPluginChartWeight(id string, weight float64) (model.InstalledPlugin, error) {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	info, err := a.Plugins.SetChartWeight(id, weight)
	if err == nil {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return info, err
}

func (a *App) UninstallPlugin(id string) error {
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	if err := a.Plugins.Uninstall(id); err != nil {
		return err
	}
	a.Sources.Unregister(id)
	return nil
}

func (a *App) CallPlugin(ctx context.Context, id, method string, args ...any) (model.PluginCallResult, error) {
	return a.Plugins.Call(ctx, id, method, args...)
}

func (a *App) PluginAuthStatus(ctx context.Context, id string) (model.PluginAuthStatus, error) {
	return a.Plugins.AuthStatus(ctx, id)
}

func (a *App) PluginAuthStep(ctx context.Context, id, stepID string, input map[string]any) (model.PluginAuthStep, error) {
	step, err := a.Plugins.AuthStep(ctx, id, stepID, input)
	if err == nil && step.Kind == "done" {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return step, err
}

func (a *App) PluginAuthPoll(ctx context.Context, id, pollToken string) (model.PluginAuthStep, error) {
	step, err := a.Plugins.AuthPoll(ctx, id, pollToken)
	if err == nil && step.Kind == "done" {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return step, err
}

func (a *App) PluginAuthLogout(ctx context.Context, id string) (model.PluginAuthStatus, error) {
	st, err := a.Plugins.AuthLogout(ctx, id)
	if err == nil {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return st, err
}

func (a *App) PluginStartOAuth(ctx context.Context, id string, step model.PluginAuthStep, openBrowser func(string) error) (model.PluginAuthStep, error) {
	res, err := a.Plugins.StartOAuthPKCE(ctx, id, step, openBrowser)
	if err == nil && res.Kind == "done" {
		a.events.emit(Event{Type: "source:updated", ID: id})
	}
	return res, err
}

func (a *App) SearchPlugin(ctx context.Context, id, q string, page int) ([]model.SourceBook, error) {
	p, err := a.Plugins.Provider(id)
	if err != nil {
		return nil, err
	}
	return p.Search(ctx, q, page)
}

func (a *App) DiscoverPlugin(ctx context.Context, id, category string, page int) ([]model.SourceBook, error) {
	p, err := a.Plugins.Provider(id)
	if err != nil {
		return nil, err
	}
	return p.Discover(ctx, category, page)
}

func (a *App) PluginBookDetail(ctx context.Context, id, ref string) (model.SourceBook, error) {
	p, err := a.Plugins.Provider(id)
	if err != nil {
		return model.SourceBook{}, err
	}
	return p.GetDetail(ctx, ref)
}

func (a *App) AcquireFromPlugin(ctx context.Context, id, ref string) (*model.Book, error) {
	path, err := a.Plugins.Acquire(ctx, id, ref)
	if err != nil {
		return nil, err
	}
	defer os.Remove(path)
	return a.ImportFile(ctx, path)
}

func (a *App) DeliverWithPlugin(ctx context.Context, id, bookID string) (model.PluginCallResult, error) {
	b, err := a.Store.GetBook(bookID)
	if err != nil {
		return model.PluginCallResult{}, err
	}
	f, err := a.BookFile(bookID, "original")
	if err != nil {
		return model.PluginCallResult{}, err
	}
	return a.Plugins.Deliver(ctx, id, f.LocalPath, map[string]any{"book_id": b.ID, "title": b.Title, "authors": b.Authors, "format": f.Format, "isbn": b.ISBN})
}

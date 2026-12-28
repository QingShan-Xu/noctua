// Package service connects Noctua's local library, readers and optional providers.
package service

import (
	"errors"
	"path/filepath"
	"sync"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/knowledge"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/source"
	replica "github.com/heartleo/zlib/core/sync"
)

type Config struct {
	DataDir, LegacyConfigDir  string
	ObsidianDir, StarDictPath string
	AI                        assist.ChatClient
	HTTPClient                *source.SafeHTTPClient
	PluginOptions             plugin.Options
	ExternalSearch            bool
	SyncBackends              []replica.Backend
	SyncOptions               replica.Options
}

// Store owns the transaction and HLC for each local edit. SyncStore holds
// opaque objects in a separate namespace, never the SQLite files themselves.
type App struct {
	Store      *library.Store
	Sources    *source.Manager
	Plugins    *plugin.Manager
	SyncStore  replica.Backend
	Dictionary *assist.StarDict
	Migration  library.MigrationReport

	dir            string
	vault          *knowledge.Vault
	ai             assist.ChatClient
	http           *source.SafeHTTPClient
	externalSearch bool
	engines        []*replica.Engine
	backends       []replica.Backend
	inbox          replica.Merger
	syncMu         sync.Mutex
	sourceMu       sync.Mutex
	importMu       sync.Mutex
	vaultMu        sync.Mutex
	aiMu           sync.Mutex
	events         eventBus
	closeOnce      sync.Once
	closeErr       error
	cacheMu        sync.Mutex
	cachedHash     string
	cachedIR       *model.BookIR
}

func Open(cfg Config) (*App, error) {
	store, err := library.Open(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	a := &App{Store: store, Sources: source.NewManager(), http: cfg.HTTPClient, externalSearch: cfg.ExternalSearch, ai: cfg.AI}
	ok := false
	defer func() {
		if !ok {
			a.Close()
		}
	}()
	a.dir, err = filepath.Abs(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	if a.http == nil {
		a.http = &source.SafeHTTPClient{}
	}
	if a.ai.Model == "" && (a.ai.Provider == "" || a.ai.Provider == assist.Ollama) {
		a.ai.Model = "llama3.2"
	}
	if cfg.LegacyConfigDir != "" {
		a.Migration, err = store.MigrateLegacyZLibConfig(cfg.LegacyConfigDir)
		if err != nil {
			return nil, err
		}
	}
	if cfg.StarDictPath != "" {
		a.Dictionary, err = assist.OpenStarDict(cfg.StarDictPath)
		if err != nil {
			return nil, err
		}
	}
	if cfg.ObsidianDir != "" {
		a.vault = &knowledge.Vault{Dir: cfg.ObsidianDir}
	}
	a.SyncStore = replica.LocalFolderBackend{Dir: filepath.Join(a.dir, "sync")}
	if len(cfg.SyncBackends) == 0 {
		cfg.SyncBackends = []replica.Backend{a.SyncStore}
	}
	for _, backend := range cfg.SyncBackends {
		if backend == nil {
			return nil, errors.New("missing sync backend")
		}
		a.backends = append(a.backends, backend)
		a.engines = append(a.engines, replica.NewEngine(backend, cfg.SyncOptions))
	}
	configs, err := store.ListSources()
	if err != nil {
		return nil, err
	}
	for _, s := range configs {
		// Retired or newer source kinds must not block opening a local library.
		switch s.Kind {
		case model.SourceKindOPDS, model.SourceKindRSS, model.SourceKindRule:
		default:
			continue
		}
		if !s.Enabled && s.BaseURL == "" {
			continue
		}
		p, err := a.provider(s)
		if err != nil {
			return nil, err
		}
		if err = a.Sources.Register(p, s.Enabled); err != nil {
			return nil, err
		}
	}
	a.Plugins, err = plugin.NewManager(a.dir, cfg.PluginOptions)
	if err != nil {
		return nil, err
	}
	for _, p := range a.Plugins.List() {
		a.registerPlugin(p)
	}
	ok = true
	return a, nil
}

func (a *App) Close() error {
	a.closeOnce.Do(func() {
		a.events.close()
		if a.Plugins != nil {
			a.Plugins.Close()
		}
		if a.Dictionary != nil {
			a.closeErr = a.Dictionary.Close()
		}
		a.closeErr = errors.Join(a.closeErr, a.Store.Close())
	})
	return a.closeErr
}

type Event struct {
	Type   string `json:"type"`
	BookID string `json:"book_id,omitempty"`
	ID     string `json:"id,omitempty"`
}

type eventBus struct {
	mu     sync.Mutex
	closed bool
	subs   map[chan Event]struct{}
}

// SubscribeEvents returns a bounded stream of invalidations. Consumers that
// fall behind are disconnected and can refresh from the durable library.
func (a *App) SubscribeEvents() (<-chan Event, func()) {
	b := &a.events
	b.mu.Lock()
	defer b.mu.Unlock()
	ch := make(chan Event, 32)
	if b.closed {
		close(ch)
		return ch, func() {}
	}
	if b.subs == nil {
		b.subs = make(map[chan Event]struct{})
	}
	b.subs[ch] = struct{}{}
	return ch, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
	}
}

func (b *eventBus) emit(e Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- e:
		default:
			delete(b.subs, ch)
			close(ch)
		}
	}
}

func (b *eventBus) close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	for ch := range b.subs {
		close(ch)
	}
	b.subs = nil
}

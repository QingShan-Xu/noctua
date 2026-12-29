// Package source provides anonymous web readers and adapters for configured
// content services. No catalogs are enabled or contacted at package startup.
package source

import (
	"context"
	"errors"
	"net/netip"
	"strings"

	"github.com/heartleo/zlib/core/model"
)

// Provider uses one-based pages. Pass an empty category to browse the root,
// TOCURL (or BookURL when absent) for the table, and Chapter.Href for content.
// Opaque identifiers belong to the provider that returned them.
type Provider interface {
	ID() string
	Kind() model.SourceKind
	Name() string
	Search(ctx context.Context, query string, page int) ([]model.SourceBook, error)
	Discover(ctx context.Context, category string, page int) ([]model.SourceBook, error)
	Categories(ctx context.Context) ([]model.SourceCategory, error)
	GetDetail(ctx context.Context, bookURL string) (model.SourceBook, error)
	GetTOC(ctx context.Context, tocURL string) ([]model.Chapter, error)
	GetContent(ctx context.Context, href string) (string, error)
}

// ChartProvider is an optional interface implemented by content sources
// that expose curated charts or rankings with optional category filtering.
type ChartProvider interface {
	Charts(ctx context.Context) ([]model.SourceChart, error)
	Chart(ctx context.Context, chartID, category string, page int) ([]model.SourceBook, error)
}

var (
	ErrAcquisitionOnly = errors.New("source: acquire the publication before reading chapters")
	ErrNotFound        = errors.New("source: item not found")
	ErrNoSearch        = errors.New("source: no search endpoint")
)

var (
	_ Provider = (*OPDSProvider)(nil)
	_ Provider = (*RSSProvider)(nil)
	_ Provider = (*RuleProvider)(nil)
)

type identity struct{ config model.SourceConfig }

func (p identity) ID() string             { return p.config.ID }
func (p identity) Kind() model.SourceKind { return p.config.Kind }
func (p identity) Name() string           { return p.config.Name }
func (p identity) book() model.SourceBook {
	return model.SourceBook{SourceID: p.ID(), SourceName: p.Name()}
}

type webProvider struct {
	identity
	client *SafeHTTPClient
}

func web(cfg model.SourceConfig, kind model.SourceKind, c *SafeHTTPClient) webProvider {
	if c == nil {
		c = &SafeHTTPClient{}
	}
	cfg.Kind = kind
	return webProvider{identity{cfg}, c}
}

func (p webProvider) fetch(ctx context.Context, ref string) ([]byte, string, error) {
	if ref == "" {
		ref = p.config.BaseURL
	}
	return p.client.fetch(ctx, resolve(p.config.BaseURL, ref))
}

func nonempty(values ...string) string {
	for _, v := range values {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

// AllowsAddress shares the catalog network boundary with plugin fetch.
func (c *SafeHTTPClient) AllowsAddress(ip netip.Addr) bool { return c.allowed(ip) }

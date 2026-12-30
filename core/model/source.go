package model

import (
	"encoding/json"
	"math"
	"strings"
)

// ClampChartWeight constrains a source's fusion weight to [0.1, 3.0] rounded to
// two decimals, falling back to 1.0 when unset or non-finite.
func ClampChartWeight(w float64) float64 {
	if math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
		return 1.0
	}
	if w < 0.1 {
		w = 0.1
	} else if w > 3.0 {
		w = 3.0
	}
	return math.Round(w*100) / 100
}

// SourceKind identifies the protocol behind a ContentSource.
type SourceKind string

const (
	SourceKindLocal  SourceKind = "local"
	SourceKindOPDS   SourceKind = "opds"
	SourceKindRSS    SourceKind = "rss"
	SourceKindPlugin SourceKind = "plugin"
	SourceKindRule   SourceKind = "rule"
)

// SourceConfig persists one user-configured content source.
type SourceConfig struct {
	ID         string     `json:"id"`
	Kind       SourceKind `json:"kind"`
	Name       string     `json:"name"`
	Group      string     `json:"group,omitempty"`
	BaseURL    string     `json:"base_url,omitempty"`
	ConfigJSON string     `json:"config_json"`
	Enabled    bool       `json:"enabled"`
	Priority   int        `json:"priority"`
	HealthJSON string     `json:"health_json,omitempty"`
	UpdatedAt  int64      `json:"updated_at"`
}

// ShowOnHome reports whether this content source participates in Home aggregation.
// Sources without an explicit show_on_home flag default to true.
func (s SourceConfig) ShowOnHome() bool {
	if s.ConfigJSON == "" {
		return true
	}
	var cfg struct {
		ShowOnHome *bool `json:"show_on_home"`
	}
	if err := json.Unmarshal([]byte(s.ConfigJSON), &cfg); err != nil || cfg.ShowOnHome == nil {
		return true
	}
	return *cfg.ShowOnHome
}

// SetShowOnHome records the show_on_home preference inside ConfigJSON while
// preserving all other existing JSON fields.
func (s *SourceConfig) SetShowOnHome(show bool) {
	if s == nil {
		return
	}
	obj := make(map[string]json.RawMessage)
	if trimmed := strings.TrimSpace(s.ConfigJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
			obj = make(map[string]json.RawMessage)
		}
	}
	if show {
		obj["show_on_home"] = json.RawMessage("true")
	} else {
		obj["show_on_home"] = json.RawMessage("false")
	}
	if raw, err := json.Marshal(obj); err == nil {
		s.ConfigJSON = string(raw)
	}
}

// ChartWeight returns the source's weighted fusion multiplier (default 1.0).
func (s SourceConfig) ChartWeight() float64 {
	if s.ConfigJSON == "" {
		return 1.0
	}
	var cfg struct {
		ChartWeight *float64 `json:"chart_weight"`
	}
	if err := json.Unmarshal([]byte(s.ConfigJSON), &cfg); err != nil || cfg.ChartWeight == nil {
		return 1.0
	}
	return ClampChartWeight(*cfg.ChartWeight)
}

// SetChartWeight records the chart_weight preference inside ConfigJSON while
// preserving all other existing JSON fields.
func (s *SourceConfig) SetChartWeight(w float64) {
	if s == nil {
		return
	}
	obj := make(map[string]json.RawMessage)
	if trimmed := strings.TrimSpace(s.ConfigJSON); trimmed != "" {
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil || obj == nil {
			obj = make(map[string]json.RawMessage)
		}
	}
	clamped := ClampChartWeight(w)
	if rawW, err := json.Marshal(clamped); err == nil {
		obj["chart_weight"] = rawW
	}
	if raw, err := json.Marshal(obj); err == nil {
		s.ConfigJSON = string(raw)
	}
}

// SourceBook is a normalized search or discovery entry returned by any ContentSource.
type SourceBook struct {
	SourceID      string   `json:"source_id"`
	SourceName    string   `json:"source_name,omitempty"`
	BookURL       string   `json:"book_url"`
	TOCURL        string   `json:"toc_url,omitempty"`
	Title         string   `json:"title"`
	Authors       []string `json:"authors,omitempty"`
	ISBN          string   `json:"isbn,omitempty"`
	Channel       string   `json:"channel,omitempty"`
	CoverURL      string   `json:"cover_url,omitempty"`
	Description   string   `json:"description,omitempty"`
	Tags          []string `json:"tags,omitempty"`
	LatestChapter string   `json:"latest_chapter,omitempty"`
	WordCount     string   `json:"word_count,omitempty"`
	DownloadURL   string   `json:"download_url,omitempty"`
	Format        string   `json:"format,omitempty"`
}

// SourceCategory describes one discoverable shelf/feed inside a ContentSource.
type SourceCategory struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Channel  string `json:"channel,omitempty"`
	Standard string `json:"standard,omitempty"`
	Kind     string `json:"kind,omitempty"`
}

// SourceChart describes one ranked chart or editorial list inside a ContentSource.
type SourceChart struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// ChartRankSource attributes a book's placement on one upstream leaderboard.
type ChartRankSource struct {
	SourceID   string  `json:"source_id"`
	SourceName string  `json:"source_name"`
	Rank       int     `json:"rank"`
	Weight     float64 `json:"weight"`
}

// MergedBook groups identical books returned across multiple content sources.
type MergedBook struct {
	Key          string            `json:"key"`
	Primary      SourceBook        `json:"primary"`
	Sources      []SourceBook      `json:"sources"`
	FusionScore  float64           `json:"fusion_score,omitempty"`
	ChartSources []ChartRankSource `json:"chart_sources,omitempty"`
}

// HomeSourceInfo describes an enabled content source and its discovery surfaces.
type HomeSourceInfo struct {
	ID          string           `json:"id"`
	Name        string           `json:"name"`
	Kind        SourceKind       `json:"kind"`
	Enabled     bool             `json:"enabled"`
	ShowOnHome  bool             `json:"show_on_home"`
	Priority    int              `json:"priority"`
	ChartWeight float64          `json:"chart_weight,omitempty"`
	CanSearch   bool             `json:"can_search,omitempty"`
	CanDownload bool             `json:"can_download,omitempty"`
	ChartOnly   bool             `json:"chart_only,omitempty"`
	Charts      []SourceChart    `json:"charts,omitempty"`
	Categories  []SourceCategory `json:"categories,omitempty"`
}

// RouteSourceHint reports an enabled acquisition source that could not be
// queried for routes (for example, when user authentication is required).
type RouteSourceHint struct {
	SourceID   string `json:"source_id"`
	SourceName string `json:"source_name"`
	NeedsAuth  bool   `json:"needs_auth,omitempty"`
	Error      string `json:"error,omitempty"`
}

// BookRoutesResult lists all local and remote acquisition routes matched for a
// discovered book (catalog-to-routes resolution).
type BookRoutesResult struct {
	Title           string            `json:"title"`
	Author          string            `json:"author,omitempty"`
	ISBN            string            `json:"isbn,omitempty"`
	Local           *Book             `json:"local,omitempty"`
	Routes          []SourceBook      `json:"routes"`
	AuthNeeded      []RouteSourceHint `json:"auth_needed,omitempty"`
	SearchableCount int               `json:"searchable_count"`
}

// PurifyScope defines where a text purification rule applies.
type PurifyScope string

const (
	PurifyScopeGlobal PurifyScope = "global"
	PurifyScopeSource PurifyScope = "source"
	PurifyScopeBook   PurifyScope = "book"
)

// PurifyRule defines one ordered text cleanup rule.
type PurifyRule struct {
	ID          string      `json:"id"`
	Scope       PurifyScope `json:"scope"`
	ScopeID     string      `json:"scope_id,omitempty"`
	Name        string      `json:"name"`
	Pattern     string      `json:"pattern"`
	Replacement string      `json:"replacement"`
	IsRegex     bool        `json:"is_regex"`
	Enabled     bool        `json:"enabled"`
	OrderIndex  int         `json:"order_index"`
}

// SyncOpKind identifies state mutation types in the append-only OpLog.
type SyncOpKind string

const (
	SyncOpUpsert SyncOpKind = "upsert"
	SyncOpDelete SyncOpKind = "delete"
)

// SyncOp is one atomic, CRDT-mergeable state change synced across devices.
type SyncOp struct {
	OpID        string     `json:"op_id"`
	HLCTS       string     `json:"hlc_ts"` // Hybrid Logical Clock sortable string
	DeviceID    string     `json:"device_id"`
	EntityType  string     `json:"entity_type"` // book, collection, progress, annotation, session, source, purify_rule
	EntityID    string     `json:"entity_id"`
	OpKind      SyncOpKind `json:"op_kind"`
	PayloadJSON string     `json:"payload_json"`
	SyncedAt    int64      `json:"synced_at,omitempty"`
}

// CharacterCard is extracted incrementally up to the reader's current chapter.
type CharacterCard struct {
	Name            string   `json:"name"`
	Aliases         []string `json:"aliases,omitempty"`
	Role            string   `json:"role,omitempty"`
	Summary         string   `json:"summary"`
	FirstAppearance int      `json:"first_appearance_chapter"`
	Relations       []string `json:"relations,omitempty"`
}

// AIContext caches spoiler-free incremental book understanding.
type AIContext struct {
	BookID      string          `json:"book_id"`
	UpToChapter int             `json:"up_to_chapter"`
	Summary     string          `json:"summary"`
	Characters  []CharacterCard `json:"characters,omitempty"`
	Outline     []string        `json:"outline,omitempty"`
	UpdatedAt   int64           `json:"updated_at"`
}

// PluginCapability enumerates the official plugin extension points.
type PluginCapability string

const (
	PluginCapContentSource PluginCapability = "content_source"
	PluginCapMetadata      PluginCapability = "metadata_provider"
	PluginCapPurify        PluginCapability = "purify_transform"
	PluginCapAssist        PluginCapability = "assist"
	PluginCapExport        PluginCapability = "export_knowledge"
	PluginCapDeliver       PluginCapability = "deliver_book"
)

// PluginManifest defines plugin.json metadata and sandbox permissions.
type PluginManifest struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	Description  string             `json:"description"`
	Author       string             `json:"author,omitempty"`
	License      string             `json:"license,omitempty"`
	Capabilities []PluginCapability `json:"capabilities"`
	Icon         string             `json:"icon,omitempty"`
	Entrypoint   string             `json:"entrypoint"`
	Permissions  []string           `json:"permissions,omitempty"` // e.g. "network:https", "storage:plugin", "secrets", "auth:oauth"
	SHA256       string             `json:"sha256,omitempty"`
}

// OmniSearchHit is a unified result item returned by the ⌘K command bar.
type OmniSearchHit struct {
	Kind     string   `json:"kind"` // book, passage, annotation, source_book, command, ai_ask
	ID       string   `json:"id"`
	BookID   string   `json:"book_id,omitempty"`
	Title    string   `json:"title"`
	Subtitle string   `json:"subtitle,omitempty"`
	Snippet  string   `json:"snippet,omitempty"`
	Locator  *Locator `json:"locator,omitempty"`
	Score    float64  `json:"score"`
}

// PluginRegistryEntry describes a package without loading its code.
type PluginRegistryEntry struct {
	ID           string             `json:"id"`
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	Description  string             `json:"description"`
	Author       string             `json:"author,omitempty"`
	Icon         string             `json:"icon,omitempty"`
	Capabilities []PluginCapability `json:"capabilities"`
	PackageURL   string             `json:"package_url"`
	SHA256       string             `json:"sha256"`
}

type InstalledPlugin struct {
	Manifest     PluginManifest `json:"manifest"`
	Enabled      bool           `json:"enabled"`
	ShowOnHome   bool           `json:"show_on_home"`
	ChartWeight  float64        `json:"chart_weight,omitempty"`
	SupportsAuth bool           `json:"supports_auth"`
	Methods      []string       `json:"methods"`
	InstalledAt  int64          `json:"installed_at"`
}

type PluginCallResult struct {
	Result    json.RawMessage `json:"result"`
	NeedsAuth bool            `json:"needs_auth"`
	Message   string          `json:"message"`
}

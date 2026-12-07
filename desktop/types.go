package main

import (
	"github.com/heartleo/zlib/internal/metasource"
	"github.com/heartleo/zlib/internal/zlib"
)

// AuthState describes the active Z-Library session.
type AuthState struct {
	LoggedIn bool              `json:"logged_in"`
	Domain   string            `json:"domain"`
	Email    string            `json:"email"`
	Profile  *zlib.UserProfile `json:"profile,omitempty"`
}

// WeReadState describes the saved WeRead account connection.
type WeReadState struct {
	LoggedIn bool   `json:"logged_in"`
	VID      string `json:"vid,omitempty"`
	Name     string `json:"name,omitempty"`
}

// KindleState exposes non-secret Kindle delivery configuration to the UI.
type KindleState struct {
	Config      zlib.KindleConfig `json:"config"`
	HasPassword bool              `json:"has_password"`
}

// MirrorHealthStatus describes the live background health & latency of the active mirror.
type MirrorHealthStatus struct {
	Domain    string `json:"domain"`
	Status    string `json:"status"` // checking, healthy, unhealthy
	Online    bool   `json:"online"`
	LatencyMs int64  `json:"latency_ms"`
	Detail    string `json:"detail,omitempty"`
	CheckedAt int64  `json:"checked_at"`
}

// WindowFocusResult summarizes what OnWindowFocus did when the app window regained focus.
type WindowFocusResult struct {
	ProxyChanged       bool   `json:"proxy_changed"`
	RecheckedHealth    bool   `json:"rechecked_health"`
	Throttled          bool   `json:"throttled"`
	CurrentHealthState string `json:"current_health_state"`
}

// UpdateStatus describes the latest GitHub Release check and in-app installer download state.
type UpdateStatus struct {
	CurrentVersion string  `json:"current_version"`
	LatestVersion  string  `json:"latest_version,omitempty"`
	HasUpdate      bool    `json:"has_update"`
	Ignored        bool    `json:"ignored"`
	State          string  `json:"state"` // idle, checking, available, up_to_date, downloading, verifying, installing, ready, error
	ReleaseURL     string  `json:"release_url,omitempty"`
	ReleaseNotes   string  `json:"release_notes,omitempty"`
	PublishedAt    string  `json:"published_at,omitempty"`
	AssetName      string  `json:"asset_name,omitempty"`
	AssetURL       string  `json:"asset_url,omitempty"`
	AssetSize      int64   `json:"asset_size,omitempty"`
	ChecksumURL    string  `json:"checksum_url,omitempty"`
	Downloaded     int64   `json:"downloaded,omitempty"`
	Total          int64   `json:"total,omitempty"`
	Percent        float64 `json:"percent,omitempty"`
	FilePath       string  `json:"file_path,omitempty"`
	SHA256Verified bool    `json:"sha256_verified,omitempty"`
	CheckedAt      int64   `json:"checked_at,omitempty"`
	Error          string  `json:"error,omitempty"`
}

// BootstrapState is fetched on startup to hydrate the desktop UI.
type BootstrapState struct {
	AppVersion   string             `json:"app_version"`
	Auth         AuthState          `json:"auth"`
	WeRead       WeReadState        `json:"weread"`
	Kindle       KindleState        `json:"kindle"`
	Settings     DesktopSettings    `json:"settings"`
	KnownDomains []string           `json:"known_domains"`
	UserMirrors  []string           `json:"user_mirrors"`
	Tasks        []TransferTask     `json:"tasks"`
	MirrorHealth MirrorHealthStatus `json:"mirror_health"`
	UpdateStatus UpdateStatus       `json:"update_status"`
}

// ProbeApplyResult returns sorted mirror check results and the updated bootstrap state.
type ProbeApplyResult struct {
	Results       []MirrorCheckResult `json:"results"`
	AppliedDomain string              `json:"applied_domain"`
	AutoSwitched  bool                `json:"auto_switched"`
	Bootstrap     BootstrapState      `json:"bootstrap"`
}

// SearchRequest holds search parameters sent from the frontend.
type SearchRequest struct {
	Query      string   `json:"query"`
	Page       int      `json:"page"`
	Count      int      `json:"count"`
	Exact      bool     `json:"exact"`
	FromYear   int      `json:"from_year"`
	ToYear     int      `json:"to_year"`
	Languages  []string `json:"languages"`
	Extensions []string `json:"extensions"`
	Order      string   `json:"order"`
}

// MirrorCheckResult reports health, EAPI readiness, and latency for a domain.
type MirrorCheckResult struct {
	Domain      string `json:"domain"`
	Status      string `json:"status"`
	HTTPStatus  int    `json:"http_status,omitempty"`
	FinalURL    string `json:"final_url,omitempty"`
	Detail      string `json:"detail,omitempty"`
	ZLibEAPI    bool   `json:"zlib_eapi"`
	LatencyMs   int64  `json:"latency_ms"`
	Recommended bool   `json:"recommended"`
}

// TransferTask tracks a background download, WeRead import, or Kindle delivery.
type TransferTask struct {
	ID         string  `json:"id"`
	Kind       string  `json:"kind"` // download, weread, kindle, download_weread, download_kindle
	BookRef    string  `json:"book_ref,omitempty"`
	SourcePath string  `json:"source_path,omitempty"`
	Title      string  `json:"title"`
	Authors    string  `json:"authors,omitempty"`
	Status     string  `json:"status"` // queued, running, completed, failed, cancelled
	StageText  string  `json:"stage_text"`
	Written    int64   `json:"written"`
	Total      int64   `json:"total"`
	Percent    float64 `json:"percent"`
	FilePath   string  `json:"file_path,omitempty"`
	Error      string  `json:"error,omitempty"`
	CreatedAt  int64   `json:"created_at"`
}

// DroppedBooksEvent notifies the frontend when external files are dropped into the window.
type DroppedBooksEvent struct {
	Count int         `json:"count"`
	Books []LocalBook `json:"books"`
}

// WeReadQRStart returns the initial QR image data URL and session UUID.
type WeReadQRStart struct {
	UUID        string `json:"uuid"`
	QRImageData string `json:"qr_image_data"`
}

// WeReadQREvent broadcasts login status updates to the frontend.
type WeReadQREvent struct {
	UUID   string `json:"uuid"`
	State  string `json:"state"` // waiting, scanned, confirmed, expired, declined, error
	Name   string `json:"name,omitempty"`
	VID    string `json:"vid,omitempty"`
	Detail string `json:"detail,omitempty"`
}

// LocalBook summarizes an e-book discovered in local library directories.
type LocalBook struct {
	Path        string   `json:"path"`
	FileName    string   `json:"file_name"`
	Format      string   `json:"format"`
	Size        int64    `json:"size"`
	ModTime     int64    `json:"mod_time"`
	Title       string   `json:"title"`
	Authors     []string `json:"authors,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	Published   string   `json:"published,omitempty"`
	Languages   []string `json:"languages,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Series      string   `json:"series,omitempty"`
	SeriesIndex float64  `json:"series_index,omitempty"`
	ISBN        string   `json:"isbn,omitempty"`
	ZlibID      string   `json:"zlib_id,omitempty"`
	Description string   `json:"description,omitempty"`
	Rating      float64  `json:"rating,omitempty"`
	HasCover    bool     `json:"has_cover"`
}

// MetaChangeDTO serializes one proposed metadata diff row.
type MetaChangeDTO struct {
	Field           string `json:"field"`
	Old             string `json:"old"`
	New             string `json:"new"`
	Fill            bool   `json:"fill"`
	DefaultSelected bool   `json:"default_selected"`
	Editable        bool   `json:"editable"`
	Note            string `json:"note,omitempty"`
	CoverURL        string `json:"cover_url,omitempty"`
}

// MetaCandidateDTO serializes a candidate returned by a metadata source.
type MetaCandidateDTO struct {
	Index       int             `json:"index"`
	Sources     []string        `json:"sources"`
	Match       string          `json:"match"`
	Score       float64         `json:"score"`
	Title       string          `json:"title"`
	Authors     []string        `json:"authors,omitempty"`
	Publisher   string          `json:"publisher,omitempty"`
	Published   string          `json:"published,omitempty"`
	Languages   []string        `json:"languages,omitempty"`
	Tags        []string        `json:"tags,omitempty"`
	SeriesLabel string          `json:"series_label,omitempty"`
	ISBN        string          `json:"isbn,omitempty"`
	Description string          `json:"description,omitempty"`
	CoverURL    string          `json:"cover_url,omitempty"`
	Diff        []MetaChangeDTO `json:"diff"`
}

// MetaLookupResponse carries query extraction details and ranked candidates.
type MetaLookupResponse struct {
	Query        metasource.Query   `json:"query"`
	TitleFrom    string             `json:"title_from,omitempty"`
	AuthorsFrom  string             `json:"authors_from,omitempty"`
	AltTitle     string             `json:"alt_title,omitempty"`
	UsedSources  []string           `json:"used_sources"`
	Candidates   []MetaCandidateDTO `json:"candidates"`
	SourceErrors []string           `json:"source_errors,omitempty"`
}

// ApplyMetaRequest applies chosen/edited metadata fields to a local e-book.
type ApplyMetaRequest struct {
	Path            string            `json:"path"`
	Fields          map[string]string `json:"fields"`
	CoverURL        string            `json:"cover_url,omitempty"`
	CustomCoverPath string            `json:"custom_cover_path,omitempty"`
	Rename          bool              `json:"rename"`
	NameLayout      string            `json:"name_layout,omitempty"`
}

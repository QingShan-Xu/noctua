package model

// BookStatus tracks a logical book's lifecycle in the personal library.
type BookStatus string

const (
	BookStatusUnread   BookStatus = "unread"
	BookStatusReading  BookStatus = "reading"
	BookStatusFinished BookStatus = "finished"
	BookStatusShelved  BookStatus = "shelved"
)

// Book represents a single logical title in Noctua's personal library.
// Multiple physical formats (EPUB, PDF, AZW3, TXT) and live sources aggregate under one Book.
type Book struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	SortTitle    string            `json:"sort_title,omitempty"`
	Authors      []string          `json:"authors,omitempty"`
	Publisher    string            `json:"publisher,omitempty"`
	PublishedAt  string            `json:"published_at,omitempty"`
	Languages    []string          `json:"languages,omitempty"`
	Tags         []string          `json:"tags,omitempty"`
	Series       string            `json:"series,omitempty"`
	SeriesIndex  float64           `json:"series_index,omitempty"`
	ISBN         string            `json:"isbn,omitempty"`
	Description  string            `json:"description,omitempty"`
	Rating       float64           `json:"rating,omitempty"`
	Status       BookStatus        `json:"status"`
	CoverHash    string            `json:"cover_hash,omitempty"`
	AmbientColor string            `json:"ambient_color,omitempty"` // Subtle hex extracted from cover, e.g. "#3A5F7D"
	CustomMeta   map[string]string `json:"custom_meta,omitempty"`
	CreatedAt    int64             `json:"created_at"`
	UpdatedAt    int64             `json:"updated_at"`
	DeletedAt    int64             `json:"deleted_at,omitempty"`

	// Hydrated relations (populated by library queries)
	Files       []BookFile       `json:"files,omitempty"`
	Collections []string         `json:"collections,omitempty"`
	Progress    *ReadingProgress `json:"progress,omitempty"`
}

// BookFile links one physical format file or remote source binding to a logical Book.
type BookFile struct {
	ID            string `json:"id"`
	BookID        string `json:"book_id"`
	Format        string `json:"format"` // EPUB, PDF, TXT, AZW3, MOBI, MD, FB2, DOCX, CBZ, RULE, RSS, etc.
	SHA256        string `json:"sha256,omitempty"`
	FileSize      int64  `json:"file_size"`
	LocalPath     string `json:"local_path,omitempty"`
	RemoteKey     string `json:"remote_key,omitempty"`
	SourceID      string `json:"source_id,omitempty"`
	SourceBookURL string `json:"source_book_url,omitempty"`
	IsPrimary     bool   `json:"is_primary"`
	AddedAt       int64  `json:"added_at"`
}

// Collection is a user-curated shelf or nested collection.
type Collection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ParentID  string `json:"parent_id,omitempty"`
	Kind      string `json:"kind,omitempty"` // manual, smart
	QueryJSON string `json:"query_json,omitempty"`
	SortOrder int    `json:"sort_order"`
	BookCount int    `json:"book_count,omitempty"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// Chapter indexes one navigable section of a book or serialized source.
type Chapter struct {
	BookID       string `json:"book_id"`
	ChapterIndex int    `json:"chapter_index"`
	Title        string `json:"title"`
	Href         string `json:"href,omitempty"`
	WordCount    int    `json:"word_count"`
	CachedHash   string `json:"cached_hash,omitempty"`
	Level        int    `json:"level,omitempty"`
	UpdatedAt    int64  `json:"updated_at"`
}

// IRBlockKind describes semantic text blocks inside BookIR.
type IRBlockKind string

const (
	IRBlockParagraph IRBlockKind = "paragraph"
	IRBlockHeading   IRBlockKind = "heading"
	IRBlockQuote     IRBlockKind = "quote"
	IRBlockCode      IRBlockKind = "code"
	IRBlockImage     IRBlockKind = "image"
	IRBlockDivider   IRBlockKind = "divider"
	IRBlockFootnote  IRBlockKind = "footnote"
	IRBlockVerse     IRBlockKind = "verse"
)

// IRBlock is a single semantic element in a normalized chapter.
type IRBlock struct {
	Kind     IRBlockKind `json:"kind"`
	Level    int         `json:"level,omitempty"`
	Text     string      `json:"text,omitempty"`
	HTML     string      `json:"html,omitempty"`
	ImageRef string      `json:"image_ref,omitempty"`
	Alt      string      `json:"alt,omitempty"`
}

// IRChapter holds one parsed, normalized chapter of a BookIR.
type IRChapter struct {
	Index  int       `json:"index"`
	Title  string    `json:"title"`
	Href   string    `json:"href"`
	Level  int       `json:"level,omitempty"`
	Blocks []IRBlock `json:"blocks"`
	RawCSS string    `json:"raw_css,omitempty"`
}

// IRResource stores an embedded image, font, or stylesheet referenced by a BookIR.
type IRResource struct {
	Path      string `json:"path"`
	MediaType string `json:"media_type"`
	Data      []byte `json:"-"`
}

// BookIR is Noctua's format-agnostic intermediate representation used across
// format conversion, CJK typography layout, FTS5 indexing, and AI chunking.
type BookIR struct {
	Title          string                `json:"title"`
	Authors        []string              `json:"authors,omitempty"`
	Language       string                `json:"language,omitempty"`
	Publisher      string                `json:"publisher,omitempty"`
	Description    string                `json:"description,omitempty"`
	ISBN           string                `json:"isbn,omitempty"`
	SourceFormat   string                `json:"source_format"`
	ComplexLayout  bool                  `json:"complex_layout"` // Hint for WebView/Tile fallback
	CoverData      []byte                `json:"-"`
	CoverMediaType string                `json:"cover_media_type,omitempty"`
	Chapters       []IRChapter           `json:"chapters"`
	Resources      map[string]IRResource `json:"-"`
}

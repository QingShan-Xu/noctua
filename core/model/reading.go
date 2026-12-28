package model

// QuoteAnchor provides context-fingerprinted text matching so progress and highlights
// survive font changes, format conversion, and source switching.
type QuoteAnchor struct {
	Exact  string `json:"exact"`
	Prefix string `json:"prefix,omitempty"`
	Suffix string `json:"suffix,omitempty"`
}

// Locator uniquely addresses a point inside any book across devices and formats.
type Locator struct {
	ChapterIndex     int          `json:"chapter_index"`
	ChapterHref      string       `json:"chapter_href,omitempty"`
	EPUBCFI          string       `json:"epub_cfi,omitempty"`
	CharOffset       int          `json:"char_offset,omitempty"`
	Progression      float64      `json:"progression"`       // 0..1 within chapter
	TotalProgression float64      `json:"total_progression"` // 0..1 across book
	Quote            *QuoteAnchor `json:"quote,omitempty"`
}

// ReadingProgress records where a user stopped reading a book.
type ReadingProgress struct {
	BookID    string  `json:"book_id"`
	DeviceID  string  `json:"device_id,omitempty"`
	Locator   Locator `json:"locator"`
	Percent   float64 `json:"percent"` // 0..100
	UpdatedAt int64   `json:"updated_at"`
}

// AnnotationKind distinguishes highlights, notes, and bookmarks.
type AnnotationKind string

const (
	AnnotationHighlight AnnotationKind = "highlight"
	AnnotationNote      AnnotationKind = "note"
	AnnotationBookmark  AnnotationKind = "bookmark"
)

// Annotation stores a user's highlight, thought/margin note, or bookmark.
type Annotation struct {
	ID           string         `json:"id"`
	BookID       string         `json:"book_id"`
	BookTitle    string         `json:"book_title,omitempty"`
	BookAuthors  []string       `json:"book_authors,omitempty"`
	Kind         AnnotationKind `json:"kind"`
	Locator      Locator        `json:"locator"`
	EndLocator   *Locator       `json:"end_locator,omitempty"`
	StyleColor   string         `json:"style_color,omitempty"` // amber, sage, rose, sky, ink
	StyleMode    string         `json:"style_mode,omitempty"`  // multiply, underline, wave
	SelectedText string         `json:"selected_text,omitempty"`
	NoteMarkdown string         `json:"note_markdown,omitempty"`
	Tags         []string       `json:"tags,omitempty"`
	CreatedAt    int64          `json:"created_at"`
	UpdatedAt    int64          `json:"updated_at"`
	DeletedAt    int64          `json:"deleted_at,omitempty"`
}

// ReadingSession records one quiet reading stretch for personal timeline statistics.
type ReadingSession struct {
	ID          string `json:"id"`
	BookID      string `json:"book_id"`
	DeviceID    string `json:"device_id,omitempty"`
	StartedAt   int64  `json:"started_at"`
	EndedAt     int64  `json:"ended_at"`
	DurationSec int64  `json:"duration_sec"`
	WordsRead   int    `json:"words_read"`
}

// ReadingStats summarizes personal reading habits without social pressure.
type ReadingStats struct {
	TotalSeconds    int64            `json:"total_seconds"`
	TodaySeconds    int64            `json:"today_seconds"`
	WeekSeconds     int64            `json:"week_seconds"`
	BooksFinished   int              `json:"books_finished"`
	BooksReading    int              `json:"books_reading"`
	AnnotationCount int              `json:"annotation_count"`
	DailyHeatmap    map[string]int64 `json:"daily_heatmap,omitempty"` // YYYY-MM-DD -> seconds
}

// ReadingSurface identifies the four APCA-calibrated optical surfaces plus e-ink monochrome.
type ReadingSurface string

const (
	SurfacePurePaper  ReadingSurface = "pure_paper"  // #FDFDFB / #1A1A1A
	SurfaceSoftIvory  ReadingSurface = "soft_ivory"  // #F5F1E8 / #23201B
	SurfaceQuietSlate ReadingSurface = "quiet_slate" // #252629 / #CFCFD4
	SurfaceTrueNight  ReadingSurface = "true_night"  // #000000 / #C4C4C8
	SurfaceEInk       ReadingSurface = "eink"        // #FFFFFF / #000000 zero shadow
)

// TypographyPreset identifies the three curated editorial presets.
type TypographyPreset string

const (
	PresetClassicSerif TypographyPreset = "classic_serif" // 经典文学·宋体
	PresetModernSans   TypographyPreset = "modern_sans"   // 现代精读·黑体
	PresetVertical     TypographyPreset = "vertical"      // 典籍竖排
)

// PageMode defines reading flow mode.
type PageMode string

const (
	PageModeSingle   PageMode = "single"
	PageModeDual     PageMode = "dual"
	PageModeScroll   PageMode = "scroll"
	PageModeVertical PageMode = "vertical"
)

// PageTurnStyle controls the physics animation on page turn.
type PageTurnStyle string

const (
	PageTurnCurl   PageTurnStyle = "curl"
	PageTurnSlide  PageTurnStyle = "slide"
	PageTurnScroll PageTurnStyle = "scroll"
	PageTurnNone   PageTurnStyle = "none"
)

// ReaderPreferences captures editorial typography and surface choices.
type ReaderPreferences struct {
	Surface              ReadingSurface   `json:"surface"`
	Preset               TypographyPreset `json:"preset"`
	PageMode             PageMode         `json:"page_mode"`
	PageTurn             PageTurnStyle    `json:"page_turn"`
	FontSize             float64          `json:"font_size"`
	LineHeight           float64          `json:"line_height"`
	ParagraphSpacing     float64          `json:"paragraph_spacing"`
	ParagraphIndentEm    float64          `json:"paragraph_indent_em"`
	MarginHorizontal     float64          `json:"margin_horizontal"`
	MarginVertical       float64          `json:"margin_vertical"`
	FontFamilyCJK        string           `json:"font_family_cjk,omitempty"`
	FontFamilyLatin      string           `json:"font_family_latin,omitempty"`
	FontFamilyMono       string           `json:"font_family_mono,omitempty"`
	PunctuationCompress  bool             `json:"punctuation_compress"`
	OpticalMarginAlign   bool             `json:"optical_margin_align"`
	AutoCJKLatinSpace    bool             `json:"auto_cjk_latin_space"`
	OverridePublisherCSS bool             `json:"override_publisher_css"`
}

// DefaultReaderPreferences returns Noctua's calibrated out-of-the-box editorial defaults.
func DefaultReaderPreferences() ReaderPreferences {
	return ReaderPreferences{
		Surface:              SurfacePurePaper,
		Preset:               PresetClassicSerif,
		PageMode:             PageModeSingle,
		PageTurn:             PageTurnSlide,
		FontSize:             18,
		LineHeight:           1.75,
		ParagraphSpacing:     12,
		ParagraphIndentEm:    2,
		MarginHorizontal:     48,
		MarginVertical:       44,
		PunctuationCompress:  true,
		OpticalMarginAlign:   true,
		AutoCJKLatinSpace:    true,
		OverridePublisherCSS: false,
	}
}

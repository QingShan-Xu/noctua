package library

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"github.com/heartleo/zlib/internal/metasource"
	_ "golang.org/x/image/webp"
)

type ImportOptions struct {
	Title        string
	Authors      []string
	ISBN         string
	Tags         []string
	CollectionID string
	SkipIndex    bool
	ParseOptions format.Options
}

type contextReader struct {
	ctx context.Context
	r   io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(p)
}

// ImportFile stages a private snapshot. The parser, digest and stored file all
// see identical bytes even when another program is replacing the original.
func (s *Store) ImportFile(ctx context.Context, srcPath string, opt ImportOptions) (*model.Book, error) {
	return s.importFile(ctx, srcPath, opt, nil)
}

func (s *Store) importFile(ctx context.Context, srcPath string, opt ImportOptions, imported *bool) (*model.Book, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	src, err := os.Open(srcPath)
	if err != nil {
		return nil, err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular book file")
	}
	tmp, err := os.CreateTemp(filepath.Join(s.dir, "blobs"), ".import-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, hash), contextReader{ctx, src})
	if err != nil {
		return nil, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	var id string
	err = s.db.QueryRowContext(ctx, "SELECT book_id FROM book_files WHERE sha256=?", sum).Scan(&id)
	if err == nil {
		if opt.CollectionID != "" {
			if err = s.AddToCollection(id, opt.CollectionID); err != nil {
				return nil, err
			}
		}
		return s.GetBook(id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(srcPath))
	ir, err := format.ParseReaderWithOptions(tmp, n, ext, filepath.Base(srcPath), opt.ParseOptions)
	if err != nil {
		return nil, err
	}
	incoming := model.Book{Title: ir.Title, Authors: ir.Authors, ISBN: ir.ISBN, Publisher: ir.Publisher, Description: ir.Description}
	if ir.Language != "" && ir.Language != "und" {
		incoming.Languages = []string{ir.Language}
	}
	if slices.Contains(ebookmeta.Extensions, ext) {
		m, _, err := ebookmeta.ReadFile(tmp.Name())
		if err == nil {
			incoming.SortTitle = m.TitleSort
			incoming.Tags = m.Tags
			incoming.Series = m.Series
			incoming.SeriesIndex = m.SeriesIndex
			incoming.Rating = m.Rating
			incoming.PublishedAt = m.Published
			if len(m.Languages) > 0 && m.Languages[0] != "und" {
				incoming.Languages = m.Languages
			}
			if incoming.ISBN == "" {
				incoming.ISBN = m.Identifier("isbn")
			}
			if len(ir.CoverData) == 0 && m.Cover != "" {
				cover, err := ebookmeta.CoverFile(tmp.Name())
				if err != nil {
					return nil, err
				}
				ir.CoverData = cover.Data
			}
		} else if !errors.Is(err, ebookmeta.ErrUnsupportedFormat) && !errors.Is(err, ebookmeta.ErrMalformed) {
			return nil, err
		}
	}
	if opt.Title != "" {
		incoming.Title = opt.Title
	}
	if len(opt.Authors) > 0 {
		incoming.Authors = opt.Authors
	}
	if opt.ISBN != "" {
		incoming.ISBN = opt.ISBN
	}
	if len(opt.Tags) > 0 {
		incoming.Tags = opt.Tags
	}
	if err = tmp.Sync(); err != nil {
		return nil, err
	}
	if err = tmp.Close(); err != nil {
		return nil, err
	}
	if len(ir.CoverData) > 0 {
		if err = s.storeCover(&incoming, ir.CoverData); err != nil {
			return nil, err
		}
	}
	dest := filepath.Join(s.dir, "blobs", "sha256", sum[:2], sum+ext)
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return nil, err
	}
	err = s.write(ctx, func(tx *sql.Tx) error {
		// Recheck inside the write transaction for concurrent imports.
		err := tx.QueryRow("SELECT book_id FROM book_files WHERE sha256=?", sum).Scan(&id)
		if err == nil {
			if opt.CollectionID != "" {
				return s.membership(tx, id, opt.CollectionID, true)
			}
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		isbn, title, author := keys(&incoming)
		err = tx.QueryRow(`SELECT id FROM books WHERE deleted_at=0 AND
   ((?1<>'' AND isbn_key=?1) OR (?2<>'' AND title_key=?2 AND author_key=?3))
   ORDER BY (?1<>'' AND isbn_key=?1) DESC,created_at,id LIMIT 1`, isbn, title, author).Scan(&id)
		b := &incoming
		if err == nil {
			b, err = getBook(tx, id)
			if err != nil {
				return err
			}
			if err = fill(tx, b, incoming); err != nil {
				return err
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err = s.saveBook(tx, b); err != nil {
			return err
		}
		id = b.ID
		file := model.BookFile{ID: model.NewID(), BookID: id, Format: ir.SourceFormat, SHA256: sum, FileSize: n,
			LocalPath: dest, IsPrimary: len(b.Files) == 0, AddedAt: now()}
		if err = s.saveFile(tx, &file); err != nil {
			return err
		}
		if opt.CollectionID != "" {
			if err = s.membership(tx, id, opt.CollectionID, true); err != nil {
				return err
			}
		}
		if file.IsPrimary {
			if err = indexChapters(tx, id, ir, !opt.SkipIndex); err != nil {
				return err
			}
		}
		if imported != nil {
			*imported = true
		}
		return os.Rename(tmp.Name(), dest)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBook(id)
}

func (s *Store) saveFile(tx *sql.Tx, f *model.BookFile) error {
	_, err := tx.Exec(`INSERT INTO book_files(id,book_id,format,sha256,file_size,local_path,remote_key,source_id,source_book_url,is_primary,added_at)
 VALUES(?,?,?,?,?,?,?,nullif(?,''),?,?,?)`, f.ID, f.BookID, f.Format, f.SHA256, f.FileSize, f.LocalPath, f.RemoteKey, f.SourceID, f.SourceBookURL, f.IsPrimary, f.AddedAt)
	if err != nil {
		return err
	}
	clean := *f
	clean.LocalPath = ""
	return s.record(tx, "book_file", f.ID, clean)
}

// AmbientColor returns the most populous quantized color's average in sRGB.
// Transparent pixels are ignored. UI surfaces control tint strength via opacity.
func AmbientColor(data []byte) string {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32_000_000/cfg.Height {
		return ""
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	type bin struct{ n, r, g, b uint64 }
	var bins [4096]bin
	var best bin
	rect := img.Bounds()
	for y := rect.Min.Y; y < rect.Max.Y; y += max(1, rect.Dy()/128) {
		for x := rect.Min.X; x < rect.Max.X; x += max(1, rect.Dx()/128) {
			r, g, b, a := img.At(x, y).RGBA()
			if a < 32768 {
				continue
			}
			r, g, b = r*255/a, g*255/a, b*255/a
			p := &bins[(r>>4)<<8|(g>>4)<<4|b>>4]
			p.n++
			p.r += uint64(r)
			p.g += uint64(g)
			p.b += uint64(b)
			if p.n > best.n {
				best = *p
			}
		}
	}
	if best.n == 0 {
		return ""
	}
	return fmt.Sprintf("#%02X%02X%02X", best.r/best.n, best.g/best.n, best.b/best.n)
}

func (s *Store) CoverPath(hash string) string {
	if len(hash) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return ""
	}
	return filepath.Join(s.dir, "covers", hash)
}
func (s *Store) storeCover(b *model.Book, data []byte) error {
	sum := fmt.Sprintf("%x", sha256.Sum256(data))
	path := s.CoverPath(sum)
	f, err := os.CreateTemp(filepath.Dir(path), ".cover-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	b.CoverHash = sum
	b.AmbientColor = AmbientColor(data)
	return nil
}

// EnrichConfig allows callers to supply offline catalogues or select the
// standard language-aware sources. Network access only occurs on explicit lookup.
type EnrichConfig struct {
	Sources    []metasource.Source
	Config     metasource.SourceConfig
	Options    metasource.Options
	FetchCover bool
}

func fill(tx *sql.Tx, b *model.Book, m model.Book) error {
	c, err := cleared(tx, b.ID)
	if err != nil {
		return err
	}
	if !c.Publisher && b.Publisher == "" {
		b.Publisher = m.Publisher
	}
	if !c.PublishedAt && b.PublishedAt == "" {
		b.PublishedAt = m.PublishedAt
	}
	if !c.Description && b.Description == "" {
		b.Description = m.Description
	}
	if !c.ISBN && b.ISBN == "" {
		b.ISBN = m.ISBN
	}
	if !c.Authors && len(b.Authors) == 0 {
		b.Authors = m.Authors
	}
	if !c.Languages && len(b.Languages) == 0 {
		b.Languages = m.Languages
	}
	if !c.Tags && len(b.Tags) == 0 {
		b.Tags = m.Tags
	}
	if !c.Series && b.Series == "" {
		b.Series = m.Series
		b.SeriesIndex = m.SeriesIndex
	}
	if !c.Cover && b.CoverHash == "" {
		b.CoverHash = m.CoverHash
		b.AmbientColor = m.AmbientColor
	}
	return nil
}

func (s *Store) EnrichMetadata(ctx context.Context, bookID string, cfg EnrichConfig) (*model.Book, error) {
	b, err := s.GetBook(bookID)
	if err != nil {
		return nil, err
	}
	m := &ebookmeta.Metadata{Title: b.Title, Authors: b.Authors}
	m.SetIdentifier("isbn", b.ISBN)
	q := metasource.QueryFromMetadata(m)
	q.Publisher = b.Publisher
	if len(b.PublishedAt) >= 4 {
		q.Year = b.PublishedAt[:4]
	}
	if cfg.Sources == nil {
		zh := metasource.ChineseBook(b.Languages, b.Title, b.Authors)
		cfg.Sources = metasource.NewSources(metasource.DefaultSourceNamesFor(zh, cfg.Config.GoogleKey != ""), cfg.Config)
	}
	if cfg.Options.MinScore == 0 {
		cfg.Options.MinScore = 0.85
	}
	res, err := metasource.Lookup(ctx, cfg.Sources, q, cfg.Options)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	if len(res.Candidates) == 0 {
		return b, nil
	}
	c := res.Candidates[0]
	incoming := model.Book{Authors: c.Authors, Languages: c.Languages, Publisher: c.Publisher, PublishedAt: c.Published, Description: c.Description, Tags: c.Tags, Series: c.Series, SeriesIndex: c.SeriesIndex}
	if c.EditionLevel {
		incoming.ISBN = c.ISBN()
	}
	if cfg.FetchCover && b.CoverHash == "" && c.CoverURL != "" {
		img, err := metasource.FetchCover(ctx, cfg.Config.Transport, c.CoverURL)
		if err != nil {
			return nil, err
		}
		if err = s.storeCover(&incoming, img.Data); err != nil {
			return nil, err
		}
	}
	// A user may have edited fields while the provider was responding.
	err = s.write(ctx, func(tx *sql.Tx) error {
		current, err := getBook(tx, bookID)
		if err != nil {
			return err
		}
		if current.Title != b.Title || !slices.Equal(current.Authors, b.Authors) || current.ISBN != b.ISBN {
			return nil
		}
		if err = fill(tx, current, incoming); err != nil {
			return err
		}
		return s.saveBook(tx, current)
	})
	if err != nil {
		return nil, err
	}
	return s.GetBook(bookID)
}

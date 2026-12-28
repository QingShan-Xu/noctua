package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/format"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
	replica "github.com/heartleo/zlib/core/sync"
)

func (a *App) ImportBytes(ctx context.Context, filename string, data []byte) (*model.Book, error) {
	return a.ImportReader(ctx, filename, bytes.NewReader(data))
}

// ImportReader preserves the display name for TXT metadata without granting
// upload names control over directories or retaining an upload in memory.
func (a *App) ImportReader(ctx context.Context, filename string, src io.Reader) (*model.Book, error) {
	name := filepath.Base(strings.ReplaceAll(filename, "\\", "/"))
	if !filepath.IsLocal(name) || name == "." || strings.Contains(name, ":") {
		return nil, os.ErrInvalid
	}
	dir, err := os.MkdirTemp(a.dir, ".upload-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, src)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	return a.ImportFile(ctx, path)
}

func (a *App) ImportFile(ctx context.Context, path string) (*model.Book, error) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	b, err := a.Store.ImportFile(ctx, path, library.ImportOptions{})
	if err != nil {
		return nil, err
	}
	if len(b.Files) > 0 && b.Files[0].Format == "TXT" {
		b, err = a.convert(ctx, b)
		if err != nil {
			return nil, err
		}
	}
	return a.finishImport(b)
}

func (a *App) finishImport(b *model.Book) (*model.Book, error) {
	if b.AmbientColor == "" && len(b.Files) > 0 {
		// Coverless books use the same muted paper color on every device.
		sum := sha256.Sum256([]byte(b.Files[0].SHA256))
		b.AmbientColor = fmt.Sprintf("#%02X%02X%02X", 60+sum[0]%65, 60+sum[1]%65, 60+sum[2]%65)
		if err := a.Store.SaveBook(b); err != nil {
			return nil, err
		}
	}
	a.events.emit(Event{Type: "book:imported", BookID: b.ID})
	return b, nil
}

func (a *App) ImportURL(ctx context.Context, rawURL string) (*model.Book, error) {
	data, err := a.http.Get(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	art, err := source.ExtractArticle(string(data), rawURL)
	if err != nil {
		return nil, err
	}
	if art.Title == "" {
		art.Title = fmt.Sprintf("Article %x", sha256.Sum256([]byte(art.Text)))[:16]
	}
	ch := model.IRChapter{Title: art.Title}
	for line := range strings.SplitSeq(art.Text, "\n") {
		ch.Blocks = append(ch.Blocks, model.IRBlock{Kind: model.IRBlockParagraph, Text: line})
	}
	ir := &model.BookIR{Title: art.Title, Chapters: []model.IRChapter{ch}}
	if art.Byline != "" {
		ir.Authors = []string{art.Byline}
	}
	// EPUB writers generate a fresh publication UUID. Compare extracted
	// content before writing so a repeated URL doesn't add a new edition.
	a.importMu.Lock()
	defer a.importMu.Unlock()
	existing, err := a.Store.ListBooks(library.BookFilter{Query: art.Title, Format: "EPUB"})
	if err != nil {
		return nil, err
	}
	for i := range existing {
		b := &existing[i]
		if b.Title != art.Title || strings.Join(b.Authors, ", ") != art.Byline {
			continue
		}
		if prev, err := a.parse(b); err == nil && len(prev.Chapters) == 1 && reader.ChapterText(&prev.Chapters[0]) == art.Text {
			return b, nil
		}
	}
	b, err := a.writeEPUB(ctx, ir, "")
	if err != nil {
		return nil, err
	}
	return a.finishImport(b)
}

func (a *App) ConvertToEPUB(ctx context.Context, bookID string) (*model.Book, error) {
	a.importMu.Lock()
	defer a.importMu.Unlock()
	b, err := a.Store.GetBook(bookID)
	if err != nil {
		return nil, err
	}
	return a.convert(ctx, b)
}

func (a *App) convert(ctx context.Context, b *model.Book) (*model.Book, error) {
	for _, f := range b.Files {
		if f.Format == "EPUB" {
			return b, nil
		}
	}
	ir, err := a.parse(b)
	if err != nil {
		return nil, err
	}
	out := *ir
	out.Title, out.Authors, out.ISBN = b.Title, b.Authors, b.ISBN
	out.Publisher, out.Description = b.Publisher, b.Description
	if len(b.Languages) > 0 {
		out.Language = b.Languages[0]
	}
	return a.writeEPUB(ctx, &out, b.ID)
}

func (a *App) writeEPUB(ctx context.Context, ir *model.BookIR, bookID string) (*model.Book, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp(a.dir, ".convert-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "book.epub")
	if err = format.WriteEPUB(ir, path); err != nil {
		return nil, err
	}
	if bookID == "" {
		return a.Store.ImportFile(ctx, path, library.ImportOptions{Title: ir.Title, Authors: ir.Authors})
	}
	if err = a.attachEdition(ctx, bookID, path); err != nil {
		return nil, err
	}
	return a.Store.GetBook(bookID)
}

// Title and author are editable, and two editions can have the same ISBN.
// Attach by ID and record the device-independent file in the same commit.
func (a *App) attachEdition(ctx context.Context, id, path string) error {
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	size, err := io.Copy(hash, src)
	if err = errors.Join(err, src.Close()); err != nil {
		return err
	}
	f := model.BookFile{BookID: id, ID: model.NewID(), Format: "EPUB", SHA256: fmt.Sprintf("%x", hash.Sum(nil)), FileSize: size, AddedAt: time.Now().UnixMilli()}
	dest, err := a.assetPath(f.SHA256, f.Format)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
		return err
	}
	return a.transaction(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM book_files WHERE book_id=? AND format='EPUB')", id).Scan(&exists); err != nil || exists {
			return err
		}
		var last string
		if err := tx.QueryRow("SELECT coalesce(max(hlc_ts),'') FROM sync_oplog").Scan(&last); err != nil {
			return err
		}
		clock := replica.NewHLC(a.Store.DeviceID())
		ts, err := clock.Observe(last)
		if err != nil {
			return err
		}
		op := model.SyncOp{DeviceID: a.Store.DeviceID(), OpID: model.NewID(), HLCTS: ts, EntityType: "book_file", EntityID: f.ID, OpKind: model.SyncOpUpsert, PayloadJSON: asJSON(f)}
		if err = record(tx, op); err != nil {
			return err
		}
		if err = saveFile(tx, f, dest); err != nil {
			return err
		}
		if _, err = tx.Exec("UPDATE books SET updated_at=? WHERE id=?", f.AddedAt, id); err != nil {
			return err
		}
		return os.Rename(path, dest)
	})
}

// BookFile selects the original by default. A file ID disambiguates multiple
// editions in the same format.
func (a *App) BookFile(bookID, formatOrID string) (model.BookFile, error) {
	b, err := a.Store.GetBook(bookID)
	if err != nil {
		return model.BookFile{}, err
	}
	for _, f := range b.Files {
		if f.LocalPath != "" && (formatOrID == "" || formatOrID == "original" || f.ID == formatOrID || strings.EqualFold(f.Format, formatOrID)) {
			return f, nil
		}
	}
	return model.BookFile{}, sql.ErrNoRows
}

// The last immutable blob is shared by chapter requests. ParseReader prevents
// relative image references in uploaded HTML from reading adjacent files.
func (a *App) parse(b *model.Book) (*model.BookIR, error) {
	if len(b.Files) == 0 || b.Files[0].LocalPath == "" {
		return nil, sql.ErrNoRows
	}
	bf := b.Files[0]
	a.cacheMu.Lock()
	defer a.cacheMu.Unlock()
	if bf.SHA256 != "" && a.cachedHash == bf.SHA256 {
		return a.cachedIR, nil
	}
	f, err := os.Open(bf.LocalPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ir, err := format.ParseReader(f, bf.FileSize, bf.Format, b.Title+"."+bf.Format)
	if err != nil {
		return nil, err
	}
	if bf.FileSize <= 32<<20 {
		a.cachedHash, a.cachedIR = bf.SHA256, ir
	}
	return ir, nil
}

func (a *App) read(bookID string, index int, opts purify.ApplyOptions) (*model.BookIR, *model.Book, error) {
	b, err := a.Store.GetBook(bookID)
	if err != nil {
		return nil, nil, err
	}
	ir, err := a.parse(b)
	if err != nil {
		return nil, nil, err
	}
	view := *ir
	if index >= 0 {
		if index >= len(ir.Chapters) {
			return nil, nil, sql.ErrNoRows
		}
		view.Chapters = ir.Chapters[index : index+1]
	}
	opts.BookID = bookID
	if opts.SourceID == "" {
		opts.SourceID = b.Files[0].SourceID
	}
	rules, err := a.Store.ListPurifyRules()
	if err != nil {
		return nil, nil, err
	}
	return purify.NewEngine(rules).PurifyBookIR(&view, opts), b, nil
}

func (a *App) GetBookChapters(bookID string) ([]model.IRChapter, error) {
	ir, _, err := a.read(bookID, -1, purify.ApplyOptions{})
	if err != nil {
		return nil, err
	}
	return ir.Chapters, nil
}

func (a *App) GetChapterContent(bookID string, chapterIdx int, opts purify.ApplyOptions) (*model.IRChapter, error) {
	if chapterIdx < 0 {
		return nil, sql.ErrNoRows
	}
	ir, _, err := a.read(bookID, chapterIdx, opts)
	if err != nil {
		return nil, err
	}
	return &ir.Chapters[0], nil
}

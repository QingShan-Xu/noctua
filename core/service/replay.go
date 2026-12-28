package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/heartleo/zlib/core/model"
	replica "github.com/heartleo/zlib/core/sync"
	"github.com/heartleo/zlib/internal/metasource"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Store's public mutations mint new local operations. Incoming changes must
// instead commit the original operation and its projection together, or every
// round trip would send the same edit back with a higher clock.
func (a *App) transaction(ctx context.Context, write func(*sql.Tx) error) error {
	path := filepath.ToSlash(filepath.Join(a.dir, "library.db"))
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var version int
	if err = tx.QueryRow("SELECT max(version) FROM schema_migrations").Scan(&version); err != nil {
		return err
	}
	if version != 1 {
		return errors.New("unsupported library replay schema")
	}
	if err = write(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func (a *App) replay(ctx context.Context, batch []model.SyncOp, merged *replica.Merger) error {
	for _, op := range batch {
		if latest, _ := merged.Latest(op.EntityType, op.EntityID); latest.OpID == op.OpID {
			if err := a.fetchRevision(ctx, op, merged); err != nil {
				return err
			}
		}
	}
	a.sourceMu.Lock()
	defer a.sourceMu.Unlock()
	var removed []string
	err := a.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("PRAGMA defer_foreign_keys=ON"); err != nil {
			return err
		}
		for _, op := range batch {
			if err := record(tx, op); err != nil {
				return err
			}
			if latest, _ := merged.Latest(op.EntityType, op.EntityID); latest.OpID != op.OpID {
				continue
			}
			// A local edit may have committed during a slow pull.
			var newer bool
			if err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM sync_oplog WHERE entity_type=? AND entity_id=? AND hlc_ts>?)", op.EntityType, op.EntityID, op.HLCTS).Scan(&newer); err != nil {
				return err
			}
			if newer {
				continue
			}
			if op.EntityType == "source" && op.OpKind == model.SyncOpDelete {
				removed = append(removed, op.EntityID)
			}
			if err := a.project(tx, op, merged); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		for _, id := range removed {
			if p, ok := a.Sources.Provider(id); ok && p.Kind() != model.SourceKindPlugin {
				a.Sources.Unregister(id)
			}
		}
	}
	return err
}

func normalized(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return r
	}, cases.Fold().String(norm.NFKC.String(s)))
}

func asJSON(v any) string { data, _ := json.Marshal(v); return string(data) }

func (a *App) project(tx *sql.Tx, op model.SyncOp, merged *replica.Merger) error {
	id := op.EntityID
	exec := func(query string, args ...any) error { _, err := tx.Exec(query, args...); return err }
	if op.OpKind == model.SyncOpDelete {
		switch op.EntityType {
		case "book":
			return exec("DELETE FROM books WHERE id=?", id)
		case "book_file":
			return exec("DELETE FROM book_files WHERE id=?", id)
		case "progress":
			return exec("DELETE FROM reading_progress WHERE book_id=?", id)
		case "session":
			return exec("DELETE FROM reading_sessions WHERE id=?", id)
		case "annotation":
			return exec("UPDATE annotations SET deleted_at=1 WHERE id=?", id)
		case "source":
			return exec("DELETE FROM sources WHERE id=?", id)
		case "collection":
			return exec("DELETE FROM collections WHERE id=?", id)
		case "book_collection":
			return exec("DELETE FROM book_collections WHERE book_id||'/'||collection_id=?", id)
		case "purify_rule":
			return exec("DELETE FROM purify_rules WHERE id=?", id)
		}
		return nil
	}
	raw := []byte(op.PayloadJSON)
	var parent struct {
		BookID       string `json:"book_id"`
		CollectionID string `json:"collection_id"`
	}
	if err := json.Unmarshal(raw, &parent); err != nil {
		return err
	}
	for kind, key := range map[string]string{"book": parent.BookID, "collection": parent.CollectionID} {
		if rev, ok := merged.Latest(kind, key); ok && rev.OpKind == model.SyncOpDelete {
			return nil
		}
	}
	switch op.EntityType {
	case "book":
		var b model.Book
		if err := json.Unmarshal(raw, &b); err != nil {
			return err
		}
		isbn := metasource.NormalizeISBN(b.ISBN)
		if isbn == "" {
			isbn = normalized(b.ISBN)
		}
		var names []string
		for _, s := range b.Authors {
			if n := normalized(s); n != "" {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		return exec(`INSERT INTO books(id,title,sort_title,authors_json,publisher,published_at,languages_json,tags_json,
			series,series_index,isbn,description,rating,status,cover_hash,ambient_color,custom_meta_json,created_at,updated_at,isbn_key,title_key,author_key)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET title=excluded.title,sort_title=excluded.sort_title,authors_json=excluded.authors_json,
			publisher=excluded.publisher,published_at=excluded.published_at,languages_json=excluded.languages_json,tags_json=excluded.tags_json,
			series=excluded.series,series_index=excluded.series_index,isbn=excluded.isbn,description=excluded.description,rating=excluded.rating,
			status=excluded.status,cover_hash=excluded.cover_hash,ambient_color=excluded.ambient_color,custom_meta_json=excluded.custom_meta_json,
			updated_at=excluded.updated_at,isbn_key=excluded.isbn_key,title_key=excluded.title_key,author_key=excluded.author_key`,
			id, b.Title, b.SortTitle, asJSON(b.Authors), b.Publisher, b.PublishedAt, asJSON(b.Languages), asJSON(b.Tags), b.Series, b.SeriesIndex, b.ISBN,
			b.Description, b.Rating, b.Status, b.CoverHash, b.AmbientColor, asJSON(b.CustomMeta), b.CreatedAt, b.UpdatedAt, isbn, normalized(b.Title), strings.Join(slices.Compact(names), "\n"))
	case "book_file":
		var f model.BookFile
		if err := json.Unmarshal(raw, &f); err != nil {
			return err
		}
		path, err := a.assetPath(f.SHA256, f.Format)
		if err != nil {
			return err
		}
		return saveFile(tx, f, path)
	case "progress":
		var p model.ReadingProgress
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
		return exec("INSERT OR REPLACE INTO reading_progress VALUES(?,?,?,?,?)", id, p.DeviceID, asJSON(p.Locator), p.Percent, p.UpdatedAt)
	case "annotation":
		var n model.Annotation
		if err := json.Unmarshal(raw, &n); err != nil {
			return err
		}
		return exec(`INSERT INTO annotations VALUES(?,?,?,?,?,?,?,?,?,?,?,?,0)
            ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,locator_json=excluded.locator_json,end_locator_json=excluded.end_locator_json,
            style_color=excluded.style_color,style_mode=excluded.style_mode,selected_text=excluded.selected_text,note_markdown=excluded.note_markdown,
            tags_json=excluded.tags_json,updated_at=excluded.updated_at,deleted_at=0`, id, n.BookID, n.Kind, asJSON(n.Locator), asJSON(n.EndLocator), n.StyleColor, n.StyleMode, n.SelectedText, n.NoteMarkdown, asJSON(n.Tags), n.CreatedAt, n.UpdatedAt)
	case "session":
		var v model.ReadingSession
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return exec("INSERT OR REPLACE INTO reading_sessions VALUES(?,?,?,?,?,?,?)", id, v.BookID, v.DeviceID, v.StartedAt, v.EndedAt, v.DurationSec, v.WordsRead)
	case "purify_rule":
		var v model.PurifyRule
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return exec("INSERT OR REPLACE INTO purify_rules VALUES(?,?,?,?,?,?,?,?,?)", id, v.Scope, v.ScopeID, v.Name, v.Pattern, v.Replacement, v.IsRegex, v.Enabled, v.OrderIndex)
	case "source":
		// URLs and credentials are local. A new remote source stays disabled
		// until the reader configures it on this device.
		var v model.SourceConfig
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return exec(`INSERT INTO sources VALUES(?,?,?,?,'','{}',0,?,'',?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name,group_name=excluded.group_name,priority=excluded.priority`, id, v.Kind, v.Name, v.Group, v.Priority, v.UpdatedAt)
	case "collection":
		var v model.Collection
		if err := json.Unmarshal(raw, &v); err != nil {
			return err
		}
		return exec(`INSERT INTO collections VALUES(?,?,nullif(?,''),?,?,?,?,?)
			ON CONFLICT(id) DO UPDATE SET name=excluded.name,parent_id=excluded.parent_id,kind=excluded.kind,query_json=excluded.query_json,sort_order=excluded.sort_order,updated_at=excluded.updated_at`, id, v.Name, v.ParentID, v.Kind, v.QueryJSON, v.SortOrder, v.CreatedAt, v.UpdatedAt)
	case "book_collection":
		return exec("INSERT OR IGNORE INTO book_collections VALUES(?,?)", parent.BookID, parent.CollectionID)
	}
	// Preserve future entity types in the log even on older readers.
	return nil
}

func record(tx *sql.Tx, op model.SyncOp) error {
	_, err := tx.Exec(`INSERT INTO sync_oplog(op_id,hlc_ts,device_id,entity_type,entity_id,op_kind,payload_json,synced_at)
				VALUES(?,?,?,?,?,?,?,0)`, op.OpID, op.HLCTS, op.DeviceID, op.EntityType, op.EntityID, op.OpKind, op.PayloadJSON)
	return err
}

func saveFile(tx *sql.Tx, f model.BookFile, path string) error {
	_, err := tx.Exec(`INSERT INTO book_files(id,book_id,format,sha256,file_size,local_path,remote_key,source_id,source_book_url,is_primary,added_at)
			VALUES(?,?,?,?,?,?,?,(SELECT id FROM sources WHERE id=?),'',?,?)
			ON CONFLICT(id) DO UPDATE SET local_path=excluded.local_path,sha256=excluded.sha256,file_size=excluded.file_size,format=excluded.format,is_primary=excluded.is_primary`,
		f.ID, f.BookID, f.Format, f.SHA256, f.FileSize, path, f.RemoteKey, f.SourceID, f.IsPrimary, f.AddedAt)
	return err
}

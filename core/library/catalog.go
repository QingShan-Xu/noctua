package library

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"
	"strings"

	"github.com/heartleo/zlib/core/model"
)

const collectionSelect = `SELECT id,name,coalesce(parent_id,''),kind,query_json,sort_order,created_at,updated_at,
 (SELECT count(*) FROM book_collections WHERE collection_id=collections.id) FROM collections `

func scanCollection(r scanner) (model.Collection, error) {
	var c model.Collection
	err := r.Scan(&c.ID, &c.Name, &c.ParentID, &c.Kind, &c.QueryJSON, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &c.BookCount)
	return c, err
}
func (s *Store) GetCollection(id string) (*model.Collection, error) {
	return one(s.db, scanCollection, collectionSelect+"WHERE id=?", id)
}
func (s *Store) ListCollections() ([]model.Collection, error) {
	return list(s.db, scanCollection, collectionSelect+"ORDER BY sort_order,name,id")
}
func (s *Store) SaveCollection(c *model.Collection) error {
	if c == nil {
		return errors.New("nil collection")
	}
	defaults(&c.ID, &c.CreatedAt)
	c.UpdatedAt = now()
	if c.Kind == "" {
		c.Kind = "manual"
	}
	if c.QueryJSON != "" && !json.Valid([]byte(c.QueryJSON)) {
		return errors.New("invalid collection query")
	}
	return s.write(context.Background(), func(tx *sql.Tx) error {
		if c.ParentID != "" {
			var cycle bool
			err := tx.QueryRow(`WITH RECURSIVE parents(id) AS (SELECT ? UNION
    SELECT parent_id FROM collections c JOIN parents p ON c.id=p.id)
    SELECT EXISTS(SELECT 1 FROM parents WHERE id=?)`, c.ParentID, c.ID).Scan(&cycle)
			if err != nil {
				return err
			}
			if cycle {
				return errors.New("collection parent cycle")
			}
		}
		err := tx.QueryRow(`INSERT INTO collections(id,name,parent_id,kind,query_json,sort_order,created_at,updated_at)
  VALUES(?,?,nullif(?,''),?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,parent_id=excluded.parent_id,
  kind=excluded.kind,query_json=excluded.query_json,sort_order=excluded.sort_order,updated_at=excluded.updated_at RETURNING created_at`,
			c.ID, c.Name, c.ParentID, c.Kind, c.QueryJSON, c.SortOrder, c.CreatedAt, c.UpdatedAt).Scan(&c.CreatedAt)
		if err != nil {
			return err
		}
		return s.record(tx, "collection", c.ID, c)
	})
}
func (s *Store) DeleteCollection(id string) error {
	return s.delete("collection", id, "DELETE FROM collections WHERE id=?")
}
func (s *Store) AddToCollection(bookID, collectionID string) error {
	return s.write(context.Background(), func(tx *sql.Tx) error { return s.membership(tx, bookID, collectionID, true) })
}
func (s *Store) RemoveFromCollection(bookID, collectionID string) error {
	return s.write(context.Background(), func(tx *sql.Tx) error { return s.membership(tx, bookID, collectionID, false) })
}
func (s *Store) membership(tx *sql.Tx, book, collection string, add bool) error {
	key := book + "/" + collection
	if add {
		result, err := tx.Exec("INSERT INTO book_collections(book_id,collection_id) VALUES(?,?) ON CONFLICT DO NOTHING", book, collection)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		return s.record(tx, "book_collection", key, map[string]string{"book_id": book, "collection_id": collection})
	}
	if err := changed(tx.Exec("DELETE FROM book_collections WHERE book_id=? AND collection_id=?", book, collection)); err != nil {
		return err
	}
	return s.record(tx, "book_collection", key, nil)
}

const sourceSelect = `SELECT id,kind,name,group_name,base_url,config_json,enabled,priority,health_json,updated_at FROM sources `

func scanSource(r scanner) (model.SourceConfig, error) {
	var v model.SourceConfig
	err := r.Scan(&v.ID, &v.Kind, &v.Name, &v.Group, &v.BaseURL, &v.ConfigJSON, &v.Enabled, &v.Priority, &v.HealthJSON, &v.UpdatedAt)
	return v, err
}
func (s *Store) GetSource(id string) (*model.SourceConfig, error) {
	return one(s.db, scanSource, sourceSelect+"WHERE id=?", id)
}
func (s *Store) ListSources() ([]model.SourceConfig, error) {
	return list(s.db, scanSource, sourceSelect+"ORDER BY priority DESC,name,id")
}
func (s *Store) DeleteSource(id string) error {
	return s.delete("source", id, "DELETE FROM sources WHERE id=?")
}

func (s *Store) SaveSource(v *model.SourceConfig) error {
	if v == nil || v.Kind == "" || strings.TrimSpace(v.Name) == "" {
		return errors.New("missing source kind or name")
	}
	if v.ConfigJSON == "" {
		v.ConfigJSON = "{}"
	}
	if !json.Valid([]byte(v.ConfigJSON)) || (v.HealthJSON != "" && !json.Valid([]byte(v.HealthJSON))) {
		return errors.New("invalid source JSON")
	}
	defaults(&v.ID, nil)
	v.UpdatedAt = now()
	return s.write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO sources(id,kind,name,group_name,base_url,config_json,enabled,priority,health_json,updated_at)
  VALUES(?,?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,name=excluded.name,
  group_name=excluded.group_name,base_url=excluded.base_url,config_json=excluded.config_json,enabled=excluded.enabled,
  priority=excluded.priority,health_json=excluded.health_json,updated_at=excluded.updated_at`,
			v.ID, v.Kind, v.Name, v.Group, v.BaseURL, v.ConfigJSON, v.Enabled, v.Priority, v.HealthJSON, v.UpdatedAt)
		if err != nil {
			return err
		}
		// Opaque provider settings and URLs may contain credentials. Keep them local.
		clean := *v
		clean.ConfigJSON = "{}"
		clean.HealthJSON = ""
		clean.BaseURL = ""
		return s.record(tx, "source", v.ID, clean)
	})
}

const ruleSelect = `SELECT id,scope,scope_id,name,pattern,replacement,is_regex,enabled,order_index FROM purify_rules `

func scanRule(r scanner) (model.PurifyRule, error) {
	var v model.PurifyRule
	err := r.Scan(&v.ID, &v.Scope, &v.ScopeID, &v.Name, &v.Pattern, &v.Replacement, &v.IsRegex, &v.Enabled, &v.OrderIndex)
	return v, err
}
func (s *Store) GetPurifyRule(id string) (*model.PurifyRule, error) {
	return one(s.db, scanRule, ruleSelect+"WHERE id=?", id)
}
func (s *Store) ListPurifyRules() ([]model.PurifyRule, error) {
	return list(s.db, scanRule, ruleSelect+"ORDER BY order_index,id")
}
func (s *Store) DeletePurifyRule(id string) error {
	return s.delete("purify_rule", id, "DELETE FROM purify_rules WHERE id=?")
}
func (s *Store) SavePurifyRule(v *model.PurifyRule) error {
	if v == nil || v.Pattern == "" {
		return errors.New("empty purify pattern")
	}
	if v.IsRegex {
		if _, err := regexp.Compile(v.Pattern); err != nil {
			return err
		}
	}
	if v.Scope == "" {
		v.Scope = model.PurifyScopeGlobal
	}
	if v.Scope != model.PurifyScopeGlobal && v.ScopeID == "" {
		return errors.New("missing rule scope id")
	}
	defaults(&v.ID, nil)
	return s.write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO purify_rules(id,scope,scope_id,name,pattern,replacement,is_regex,enabled,order_index)
  VALUES(?,?,?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET scope=excluded.scope,scope_id=excluded.scope_id,
  name=excluded.name,pattern=excluded.pattern,replacement=excluded.replacement,is_regex=excluded.is_regex,
  enabled=excluded.enabled,order_index=excluded.order_index`,
			v.ID, v.Scope, v.ScopeID, v.Name, v.Pattern, v.Replacement, v.IsRegex, v.Enabled, v.OrderIndex)
		if err != nil {
			return err
		}
		return s.record(tx, "purify_rule", v.ID, v)
	})
}

const aiSelect = `SELECT book_id,up_to_chapter,summary_json,characters_json,outline_json,updated_at FROM ai_context WHERE book_id=? `

func scanAI(r scanner) (model.AIContext, error) {
	var v model.AIContext
	err := r.Scan(&v.BookID, &v.UpToChapter, jsonField{&v.Summary}, jsonField{&v.Characters}, jsonField{&v.Outline}, &v.UpdatedAt)
	return v, err
}

// GetAIContext returns the newest snapshot that does not exceed the reader's position.
func (s *Store) GetAIContext(bookID string, upToChapter int) (*model.AIContext, error) {
	return one(s.db, scanAI, aiSelect+"AND up_to_chapter<=? ORDER BY up_to_chapter DESC LIMIT 1", bookID, upToChapter)
}
func (s *Store) ListAIContexts(bookID string) ([]model.AIContext, error) {
	return list(s.db, scanAI, aiSelect+"ORDER BY up_to_chapter", bookID)
}
func (s *Store) SaveAIContext(v *model.AIContext) error {
	if v == nil {
		return errors.New("nil AI context")
	}
	for _, c := range v.Characters {
		if c.FirstAppearance > v.UpToChapter {
			return errors.New("character beyond context boundary")
		}
	}
	v.UpdatedAt = now()
	_, err := s.db.Exec(`INSERT INTO ai_context(book_id,up_to_chapter,summary_json,characters_json,outline_json,updated_at)
 VALUES(?,?,?,?,?,?) ON CONFLICT(book_id,up_to_chapter) DO UPDATE SET summary_json=excluded.summary_json,
 characters_json=excluded.characters_json,outline_json=excluded.outline_json,updated_at=excluded.updated_at`,
		v.BookID, v.UpToChapter, jsonField{v.Summary}, jsonField{v.Characters}, jsonField{v.Outline}, v.UpdatedAt)
	return err
}
func (s *Store) DeleteAIContext(bookID string, upToChapter int) error {
	return changed(s.db.Exec("DELETE FROM ai_context WHERE book_id=? AND up_to_chapter=?", bookID, upToChapter))
}

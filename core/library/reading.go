package library

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/model"
)

func validLocator(l model.Locator) bool {
	return l.ChapterIndex >= 0 && l.CharOffset >= 0 && l.Progression >= 0 && l.Progression <= 1 && l.TotalProgression >= 0 && l.TotalProgression <= 1
}

func (s *Store) SaveReadingProgress(p *model.ReadingProgress) error {
	if p == nil || !validLocator(p.Locator) || p.Percent < 0 || p.Percent > 100 {
		return errors.New("invalid reading progress")
	}
	if p.DeviceID == "" {
		p.DeviceID = s.device
	}
	p.UpdatedAt = now()
	return s.write(context.Background(), func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO reading_progress(book_id,device_id,locator_json,percent,updated_at) VALUES(?,?,?,?,?)
   ON CONFLICT(book_id) DO UPDATE SET device_id=excluded.device_id,locator_json=excluded.locator_json,
   percent=excluded.percent,updated_at=excluded.updated_at`, p.BookID, p.DeviceID, jsonField{p.Locator}, p.Percent, p.UpdatedAt)
		if err != nil {
			return err
		}
		var status model.BookStatus
		if err = tx.QueryRow("SELECT status FROM books WHERE id=?", p.BookID).Scan(&status); err != nil {
			return err
		}
		next := model.BookStatusReading
		if p.Percent >= 100 {
			next = model.BookStatusFinished
		}
		if status != next && status != model.BookStatusShelved {
			b, err := getBook(tx, p.BookID)
			if err != nil {
				return err
			}
			b.Status = next
			if err = s.saveBook(tx, b); err != nil {
				return err
			}
		}
		return s.record(tx, "progress", p.BookID, p)
	})
}

func (s *Store) GetReadingProgress(bookID string) (*model.ReadingProgress, error) {
	var p model.ReadingProgress
	err := s.db.QueryRow("SELECT book_id,device_id,locator_json,percent,updated_at FROM reading_progress WHERE book_id=?", bookID).
		Scan(&p.BookID, &p.DeviceID, jsonField{&p.Locator}, &p.Percent, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}
func (s *Store) DeleteReadingProgress(bookID string) error {
	return s.delete("progress", bookID, "DELETE FROM reading_progress WHERE book_id=?")
}

type AnnotationFilter struct {
	BookID, Tag, Query string
	Kind               model.AnnotationKind
	Limit, Offset      int
}

const annotationSelect = `SELECT a.id,a.book_id,b.title,b.authors_json,a.kind,a.locator_json,a.end_locator_json,
 a.style_color,a.style_mode,a.selected_text,a.note_markdown,a.tags_json,a.created_at,a.updated_at,a.deleted_at
 FROM annotations a JOIN books b ON b.id=a.book_id WHERE b.deleted_at=0 AND a.deleted_at=0 `

func scanAnnotation(r scanner) (model.Annotation, error) {
	var a model.Annotation
	err := r.Scan(&a.ID, &a.BookID, &a.BookTitle, jsonField{&a.BookAuthors}, &a.Kind, jsonField{&a.Locator}, jsonField{&a.EndLocator},
		&a.StyleColor, &a.StyleMode, &a.SelectedText, &a.NoteMarkdown, jsonField{&a.Tags}, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt)
	return a, err
}
func (s *Store) GetAnnotation(id string) (*model.Annotation, error) {
	return one(s.db, scanAnnotation, annotationSelect+"AND a.id=?", id)
}
func (s *Store) ListAnnotations(f AnnotationFilter) ([]model.Annotation, error) {
	q := annotationSelect
	args := []any{}
	if f.BookID != "" {
		q += " AND a.book_id=?"
		args = append(args, f.BookID)
	}
	if f.Kind != "" {
		q += " AND a.kind=?"
		args = append(args, f.Kind)
	}
	if f.Tag != "" {
		q += " AND EXISTS(SELECT 1 FROM json_each(a.tags_json) WHERE value=?)"
		args = append(args, f.Tag)
	}
	if strings.TrimSpace(f.Query) != "" {
		cond, v := match("annotations_fts", "selected_text,note_markdown,tags", f.Query)
		q += " AND a.rowid IN (SELECT rowid FROM annotations_fts WHERE " + cond + ")"
		args = append(args, v)
	}
	return list(s.db, scanAnnotation, q+" ORDER BY a.updated_at DESC,a.id LIMIT ? OFFSET ?", append(args, bound(f.Limit), max(f.Offset, 0))...)
}
func (s *Store) SaveAnnotation(a *model.Annotation) error {
	if a == nil || a.DeletedAt != 0 || !validLocator(a.Locator) || a.EndLocator != nil && !validLocator(*a.EndLocator) {
		return errors.New("invalid annotation")
	}
	defaults(&a.ID, &a.CreatedAt)
	a.UpdatedAt = now()
	return s.write(context.Background(), func(tx *sql.Tx) error {
		err := tx.QueryRow(`INSERT INTO annotations(id,book_id,kind,locator_json,end_locator_json,style_color,style_mode,
   selected_text,note_markdown,tags_json,created_at,updated_at,deleted_at)
   VALUES(?,?,?,?,?,?,?,?,?,?,?,?,0) ON CONFLICT(id) DO UPDATE SET kind=excluded.kind,
   locator_json=excluded.locator_json,end_locator_json=excluded.end_locator_json,style_color=excluded.style_color,
   style_mode=excluded.style_mode,selected_text=excluded.selected_text,note_markdown=excluded.note_markdown,
   tags_json=excluded.tags_json,updated_at=excluded.updated_at
   WHERE annotations.book_id=excluded.book_id AND annotations.deleted_at=0 RETURNING created_at`,
			a.ID, a.BookID, a.Kind, jsonField{a.Locator}, jsonField{a.EndLocator}, a.StyleColor, a.StyleMode, a.SelectedText,
			a.NoteMarkdown, jsonField{a.Tags}, a.CreatedAt, a.UpdatedAt).Scan(&a.CreatedAt)
		if err != nil {
			return err
		}
		clean := *a
		clean.BookTitle = ""
		clean.BookAuthors = nil
		return s.record(tx, "annotation", a.ID, clean)
	})
}
func (s *Store) DeleteAnnotation(id string) error {
	return s.write(context.Background(), func(tx *sql.Tx) error {
		at := now()
		if err := changed(tx.Exec("UPDATE annotations SET deleted_at=?,updated_at=? WHERE id=? AND deleted_at=0", at, at, id)); err != nil {
			return err
		}
		return s.record(tx, "annotation", id, nil)
	})
}

const sessionSelect = `SELECT id,book_id,device_id,started_at,ended_at,duration_sec,words_read FROM reading_sessions `

func scanSession(r scanner) (model.ReadingSession, error) {
	var v model.ReadingSession
	err := r.Scan(&v.ID, &v.BookID, &v.DeviceID, &v.StartedAt, &v.EndedAt, &v.DurationSec, &v.WordsRead)
	return v, err
}
func (s *Store) GetReadingSession(id string) (*model.ReadingSession, error) {
	return one(s.db, scanSession, sessionSelect+"WHERE id=?", id)
}
func (s *Store) ListReadingSessions(bookID string, limit int) ([]model.ReadingSession, error) {
	return list(s.db, scanSession, sessionSelect+"WHERE (?1='' OR book_id=?1) ORDER BY started_at DESC,id LIMIT ?2", bookID, bound(limit))
}
func (s *Store) DeleteReadingSession(id string) error {
	return s.delete("session", id, "DELETE FROM reading_sessions WHERE id=?")
}

// sessionTime also accepts Unix seconds from older session exporters.
func sessionTime(stamp int64) time.Time {
	if stamp > 0 && stamp < 100_000_000_000 {
		return time.Unix(stamp, 0)
	}
	return time.UnixMilli(stamp)
}
func (s *Store) SaveReadingSession(v *model.ReadingSession) error {
	if v == nil || v.StartedAt < 0 || v.EndedAt != 0 && v.EndedAt < v.StartedAt {
		return errors.New("invalid session interval")
	}
	defaults(&v.ID, nil)
	if v.DeviceID == "" {
		v.DeviceID = s.device
	}
	if v.StartedAt == 0 {
		v.StartedAt = now()
	}
	if v.DurationSec == 0 && v.EndedAt > v.StartedAt {
		v.DurationSec = sessionTime(v.EndedAt).Unix() - sessionTime(v.StartedAt).Unix()
	}
	return s.write(context.Background(), func(tx *sql.Tx) error {
		err := changed(tx.Exec(`INSERT INTO reading_sessions(id,book_id,device_id,started_at,ended_at,duration_sec,words_read)
   VALUES(?,?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET device_id=excluded.device_id,started_at=excluded.started_at,
   ended_at=excluded.ended_at,duration_sec=excluded.duration_sec,words_read=excluded.words_read
   WHERE reading_sessions.book_id=excluded.book_id`, v.ID, v.BookID, v.DeviceID, v.StartedAt, v.EndedAt, v.DurationSec, v.WordsRead))
		if err != nil {
			return err
		}
		return s.record(tx, "session", v.ID, v)
	})
}

// ComputeStats uses local calendar days and Monday as the start of the week.
func (s *Store) ComputeStats() (*model.ReadingStats, error) {
	stats := &model.ReadingStats{DailyHeatmap: map[string]int64{}}
	t := time.Now()
	today := t.Format(time.DateOnly)
	monday := t.AddDate(0, 0, -(int(t.Weekday())+6)%7).Format(time.DateOnly)
	err := s.write(context.Background(), func(tx *sql.Tx) error {
		err := tx.QueryRow(`SELECT count(*) FILTER(WHERE status='finished'),count(*) FILTER(WHERE status='reading'),
   (SELECT count(*) FROM annotations WHERE deleted_at=0) FROM books WHERE deleted_at=0`).
			Scan(&stats.BooksFinished, &stats.BooksReading, &stats.AnnotationCount)
		if err != nil {
			return err
		}
		rows, err := tx.Query("SELECT started_at,duration_sec FROM reading_sessions")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var stamp, seconds int64
			if err = rows.Scan(&stamp, &seconds); err != nil {
				return err
			}
			day := sessionTime(stamp).Format(time.DateOnly)
			stats.DailyHeatmap[day] += seconds
			stats.TotalSeconds += seconds
			if day == today {
				stats.TodaySeconds += seconds
			}
			if day >= monday && day <= today {
				stats.WeekSeconds += seconds
			}
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return stats, nil
}

package service

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
)

var ErrBoundary = errors.New("outside reading progress")

// The model receives neither the book metadata nor a caller-supplied list
// of passages. The optional offset counts runes in the purified chapter.
func (a *App) request(id string, current int, end []int) (assist.ReaderRequest, error) {
	var r assist.ReaderRequest
	if current < 0 || len(end) > 1 || len(end) == 1 && end[0] < 0 {
		return r, ErrBoundary
	}
	chapters, err := a.GetBookChapters(id)
	if err != nil {
		return r, err
	}
	if current >= len(chapters) {
		return r, ErrBoundary
	}
	chapters = chapters[: current+1 : current+1]
	if len(end) > 0 {
		ch := &chapters[current]
		left := end[0]
		for i, b := range ch.Blocks {
			n := utf8.RuneCountInString(b.Text)
			if left <= n {
				ch.Blocks = ch.Blocks[:i+1]
				ch.Blocks[i].Text = string([]rune(b.Text)[:left])
				break
			}
			left -= n + 1
		}
	}
	r.Client, r.Chapters, r.CurrentChapterIndex = a.ai, chapters, current
	for _, ch := range chapters {
		for _, block := range ch.Blocks {
			if strings.TrimSpace(block.Text) != "" {
				return r, nil
			}
		}
	}
	return r, ErrBoundary
}

// AIContext stores durable chapter summaries and character cards. Keep the
// exact answer and its validated citations together in a bounded local cache.
// Hash only eligible evidence and reader input, never the model's credentials.
func (a *App) answer(ctx context.Context, id, task string, r assist.ReaderRequest, run func(context.Context, assist.ReaderRequest) (assist.Answer, error)) (assist.Answer, error) {
	hash := sha256.New()
	enc := json.NewEncoder(hash)
	enc.Encode([]any{task, r.Client.Provider, r.Client.Model, r.Client.BaseURL, r.CurrentChapterIndex, r.Query, r.Selection})
	for _, ch := range r.Chapters {
		enc.Encode(ch.Href)
		for _, b := range ch.Blocks {
			enc.Encode(b.Text)
		}
		enc.Encode(nil)
	}
	key := hash.Sum(nil)
	var result assist.Answer
	err := a.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS service_answers (
            book_id TEXT NOT NULL REFERENCES books(id) ON DELETE CASCADE,
            fingerprint BLOB NOT NULL, answer TEXT NOT NULL,
            PRIMARY KEY(book_id,fingerprint))`); err != nil {
			return err
		}
		var raw string
		err := tx.QueryRow("SELECT answer FROM service_answers WHERE book_id=? AND fingerprint=?", id, key).Scan(&raw)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return json.Unmarshal([]byte(raw), &result)
	})
	if err != nil || result.Text != "" {
		return result, err
	}
	result, err = run(ctx, r)
	if err != nil {
		return result, err
	}
	err = a.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.Exec("INSERT OR REPLACE INTO service_answers VALUES(?,?,?)", id, key, asJSON(result)); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM service_answers WHERE rowid IN
            (SELECT rowid FROM service_answers WHERE book_id=? ORDER BY rowid DESC LIMIT -1 OFFSET 64)`, id)
		return err
	})
	return result, err
}

func (a *App) AskBook(ctx context.Context, id string, current int, question string, end ...int) (assist.Answer, error) {
	r, err := a.request(id, current, end)
	if err != nil {
		return assist.Answer{}, err
	}
	r.Query = question
	return a.answer(ctx, id, "ask", r, assist.AskBook)
}

func (a *App) MarginGloss(ctx context.Context, id string, current int, selection string, end ...int) (assist.Answer, error) {
	r, err := a.request(id, current, end)
	if err != nil {
		return assist.Answer{}, err
	}
	for _, ch := range r.Chapters {
		for _, b := range ch.Blocks {
			if strings.TrimSpace(selection) != "" && strings.Contains(b.Text, selection) {
				r.Selection = selection
				return a.answer(ctx, id, "gloss", r, assist.MarginGloss)
			}
		}
	}
	return assist.Answer{}, ErrBoundary
}

// Chapter snapshots have no offset column. Partial chapters must neither
// consume nor replace a complete snapshot. Read/modify/write under one lock
// so overlapping recap and character requests preserve each other's fields.
func (a *App) snapshot(id string, current int, edit func(*model.AIContext)) (*model.AIContext, error) {
	a.aiMu.Lock()
	defer a.aiMu.Unlock()
	v, err := a.Store.GetAIContext(id, current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if v == nil || v.UpToChapter != current {
		v = &model.AIContext{BookID: id, UpToChapter: current}
	}
	if edit != nil {
		edit(v)
		if err = a.Store.SaveAIContext(v); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (a *App) Recap(ctx context.Context, id string, current int, end ...int) (assist.Answer, error) {
	r, err := a.request(id, current, end)
	if err != nil {
		return assist.Answer{}, err
	}
	result, err := a.answer(ctx, id, "recap", r, assist.Recap)
	if err == nil && len(end) == 0 {
		_, err = a.snapshot(id, current, func(v *model.AIContext) { v.Summary = result.Text })
	}
	return result, err
}

func (a *App) ExtractCharacters(ctx context.Context, id string, current int, end ...int) (*model.AIContext, error) {
	r, err := a.request(id, current, end)
	if err != nil {
		return nil, err
	}
	if len(end) == 0 {
		v, err := a.snapshot(id, current, nil)
		if err != nil {
			return nil, err
		}
		if len(v.Characters) > 0 || len(v.Outline) > 0 {
			return v, nil
		}
	}
	cards, outline, err := assist.ExtractCharactersAndOutline(ctx, r)
	if err != nil {
		return nil, err
	}
	if len(end) != 0 {
		return &model.AIContext{BookID: id, UpToChapter: current, Characters: cards, Outline: outline}, nil
	}
	return a.snapshot(id, current, func(v *model.AIContext) { v.Characters, v.Outline = cards, outline })
}

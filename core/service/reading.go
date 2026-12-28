package service

import (
	"context"
	"errors"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/internal/weread"
)

func (a *App) OpenReader(id string, preset model.TypographyPreset, surface model.ReadingSurface, width, height float64) (*reader.Session, reader.Surface, error) {
	ir, b, err := a.read(id, -1, purify.ApplyOptions{})
	if err != nil {
		return nil, reader.Surface{}, err
	}
	prefs := reader.Preset(preset)
	if surface != "" {
		prefs.Surface = surface
	}
	s := reader.NewSession(ir, prefs, width, height, nil)
	if b.Progress != nil {
		s.Restore(b.Progress.Locator)
	}
	return s, reader.SurfaceFor(prefs.Surface), nil
}

func (a *App) Sentences(id string, index int) ([]assist.Sentence, error) {
	ch, err := a.GetChapterContent(id, index, purify.ApplyOptions{})
	if err != nil {
		return nil, err
	}
	return assist.SplitSentences(reader.ChapterText(ch)), nil
}

func (a *App) SaveProgress(p *model.ReadingProgress) error {
	if p == nil {
		return errors.New("missing progress")
	}
	if _, err := a.Store.GetChapter(p.BookID, p.Locator.ChapterIndex); err != nil {
		return err
	}
	if err := a.Store.SaveReadingProgress(p); err != nil {
		return err
	}
	a.events.emit(Event{Type: "progress:updated", BookID: p.BookID})
	return nil
}

func (a *App) RecordReadingSession(session *model.ReadingSession) error {
	return a.Store.SaveReadingSession(session)
}

func (a *App) GetStats() (*model.ReadingStats, error) { return a.Store.ComputeStats() }

func (a *App) CreateAnnotation(n *model.Annotation) error {
	if n == nil {
		return errors.New("missing annotation")
	}
	n.ID, n.CreatedAt = model.NewID(), 0
	if n.Kind == "" {
		n.Kind = model.AnnotationHighlight
		if n.NoteMarkdown != "" {
			n.Kind = model.AnnotationNote
		}
	}
	return a.saveAnnotation(n)
}

func (a *App) UpdateAnnotation(n *model.Annotation) error {
	if n == nil {
		return errors.New("missing annotation")
	}
	prev, err := a.Store.GetAnnotation(n.ID)
	if err != nil {
		return err
	}
	if prev.BookID != n.BookID {
		return errors.New("annotation belongs to a different book")
	}
	return a.saveAnnotation(n)
}

func (a *App) saveAnnotation(n *model.Annotation) error {
	if _, err := a.Store.GetChapter(n.BookID, n.Locator.ChapterIndex); err != nil {
		return err
	}
	if n.EndLocator != nil {
		if _, err := a.Store.GetChapter(n.BookID, n.EndLocator.ChapterIndex); err != nil {
			return err
		}
	}
	if err := a.Store.SaveAnnotation(n); err != nil {
		return err
	}
	a.annotationChanged(n)
	return nil
}

func (a *App) DeleteAnnotation(id string) error {
	n, err := a.Store.GetAnnotation(id)
	if err != nil {
		return err
	}
	if err = a.Store.DeleteAnnotation(id); err != nil {
		return err
	}
	a.annotationChanged(n)
	return nil
}

func (a *App) annotationChanged(n *model.Annotation) {
	a.events.emit(Event{Type: "annotation:changed", BookID: n.BookID, ID: n.ID})
	// A vault write can fail after the note has committed. Let subscribers
	// report that separately so a retry doesn't duplicate the annotation.
	if a.vault != nil {
		if _, err := a.SyncVault(n.BookID); err != nil {
			a.events.emit(Event{Type: "vault:error", BookID: n.BookID})
		}
	}
}

func (a *App) SendToWeRead(ctx context.Context, id string, client *weread.Client) (weread.ImportResult, error) {
	if client == nil {
		return weread.ImportResult{}, errors.New("missing WeRead client")
	}
	f, err := a.BookFile(id, "original")
	if err == nil && !weread.SupportedFormat(f.LocalPath) {
		if _, err = a.ConvertToEPUB(ctx, id); err == nil {
			f, err = a.BookFile(id, "epub")
		}
	}
	if err != nil {
		return weread.ImportResult{}, err
	}
	return client.ImportBook(ctx, f.LocalPath, nil)
}

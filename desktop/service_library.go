package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/heartleo/zlib/internal/ebookmeta"
	"github.com/heartleo/zlib/internal/metasource"
)

func (s *DesktopService) libraryRoots() []string {
	s.mu.RLock()
	dlDir := expandHome(s.settings.DownloadDir)
	extra := append([]string(nil), s.settings.LibraryDirs...)
	s.mu.RUnlock()

	var roots []string
	seen := make(map[string]struct{})
	add := func(dir string) {
		dir = strings.TrimSpace(expandHome(dir))
		if dir == "" {
			return
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = dir
		}
		if _, ok := seen[abs]; !ok {
			seen[abs] = struct{}{}
			roots = append(roots, abs)
		}
	}
	add(dlDir)
	for _, d := range extra {
		add(d)
	}
	return roots
}

func (s *DesktopService) registerLocalCoverPath(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	s.mu.Lock()
	s.allowedCovers[abs] = struct{}{}
	s.mu.Unlock()
}

func (s *DesktopService) isAllowedLocalPath(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	s.mu.RLock()
	_, ok := s.allowedCovers[abs]
	s.mu.RUnlock()
	if ok {
		return abs, true
	}
	for _, root := range s.libraryRoots() {
		rel, err := filepath.Rel(root, abs)
		if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return abs, true
		}
	}
	return "", false
}

// ScanLocalLibrary discovers e-books across configured folders and reads their metadata concurrently.
func (s *DesktopService) ScanLocalLibrary(ctx context.Context) ([]LocalBook, error) {
	roots := s.libraryRoots()
	type fileEntry struct {
		path    string
		size    int64
		modTime int64
	}
	var entries []fileEntry
	seenPath := make(map[string]struct{})

	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			continue
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				if strings.HasPrefix(name, ".") && p != root {
					return filepath.SkipDir
				}
				rel, _ := filepath.Rel(root, p)
				if rel != "." && strings.Count(rel, string(filepath.Separator)) >= 2 {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".part") {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(name))
			if !slices.Contains(ebookmeta.Extensions, ext) {
				return nil
			}
			fi, err := d.Info()
			if err != nil || !fi.Mode().IsRegular() {
				return nil
			}
			abs, err := filepath.Abs(p)
			if err != nil {
				abs = p
			}
			if _, ok := seenPath[abs]; ok {
				return nil
			}
			seenPath[abs] = struct{}{}
			entries = append(entries, fileEntry{
				path:    abs,
				size:    fi.Size(),
				modTime: fi.ModTime().Unix(),
			})
			return nil
		})
	}

	books := make([]LocalBook, len(entries))
	jobs := make(chan int, len(entries))
	for i := range entries {
		jobs <- i
	}
	close(jobs)

	workers := min(6, len(entries))
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				e := entries[idx]
				books[idx] = readLocalBook(e.path, e.size, e.modTime)
				s.registerLocalCoverPath(e.path)
			}
		}()
	}
	wg.Wait()

	sort.Slice(books, func(i, j int) bool {
		return books[i].ModTime > books[j].ModTime
	})
	return books, nil
}

func readLocalBook(path string, size, modTime int64) LocalBook {
	fileName := filepath.Base(path)
	ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(fileName), "."))
	b := LocalBook{
		Path:     path,
		FileName: fileName,
		Format:   ext,
		Size:     size,
		ModTime:  modTime,
		Title:    strings.TrimSuffix(fileName, filepath.Ext(fileName)),
	}

	m, format, err := ebookmeta.ReadFile(path)
	if err == nil && m != nil {
		if format != "" {
			b.Format = strings.ToUpper(string(format))
		}
		if strings.TrimSpace(m.Title) != "" {
			b.Title = m.Title
		}
		b.Authors = m.Authors
		b.Publisher = m.Publisher
		b.Published = m.Published
		b.Languages = m.Languages
		b.Tags = m.Tags
		b.Series = m.Series
		b.SeriesIndex = m.SeriesIndex
		b.ISBN = m.Identifier("isbn")
		b.ZlibID = m.Identifier(metasource.SchemeZlibID)
		b.Description = m.Description
		b.Rating = m.Rating
		b.HasCover = m.Cover != ""
	}
	if len(b.Authors) == 0 || strings.TrimSpace(b.Title) == "" {
		guess := metasource.GuessFromFileName(fileName)
		if b.Title == strings.TrimSuffix(fileName, filepath.Ext(fileName)) && guess.Title != "" {
			b.Title = guess.Title
		}
		if len(b.Authors) == 0 && len(guess.Authors) > 0 {
			b.Authors = guess.Authors
		}
	}
	return b
}

// ImportFilesToLibrary copies external e-books into DownloadDir safely without overwriting existing files.
func (s *DesktopService) ImportFilesToLibrary(ctx context.Context, paths []string) ([]LocalBook, error) {
	s.mu.RLock()
	destDir := expandHome(s.settings.DownloadDir)
	s.mu.RUnlock()
	if destDir == "" {
		destDir = defaultDownloadDir()
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}

	for _, srcPath := range paths {
		srcPath = strings.TrimSpace(srcPath)
		if srcPath == "" {
			continue
		}
		ext := strings.ToLower(filepath.Ext(srcPath))
		if !slices.Contains(ebookmeta.Extensions, ext) {
			return nil, fmt.Errorf("不支持的文件格式: %s", filepath.Base(srcPath))
		}
		target := uniqueDestPath(destDir, filepath.Base(srcPath))
		if err := copyFileAtomic(srcPath, target); err != nil {
			return nil, err
		}
	}
	return s.ScanLocalLibrary(ctx)
}

func uniqueDestPath(dir, name string) string {
	candidate := filepath.Join(dir, name)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); errors.Is(err, os.ErrNotExist) {
			return next
		}
	}
	return candidate
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dst), ".import-*.part")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	committed = true
	return nil
}

// LookupBookMetadata queries Douban, Open Library, Goodreads, Google Books, or WeRead for a local file.
func (s *DesktopService) LookupBookMetadata(ctx context.Context, path, customTitle, customAuthor, customISBN string, sources []string) (MetaLookupResponse, error) {
	curMeta, _, err := ebookmeta.ReadFile(path)
	if err != nil {
		curMeta = &ebookmeta.Metadata{}
	}
	snippets, _ := ebookmeta.ISBNSnippets(path)

	s.mu.RLock()
	settings := s.settings
	s.mu.RUnlock()

	layout, _ := metasource.ParseNameLayout(settings.NameLayout)
	ext := metasource.Extract(filepath.Base(path), curMeta, metasource.ISBNsFromSnippets(snippets), metasource.Hint{
		NameLayout: layout,
	})
	q := ext.Query
	if t := strings.TrimSpace(customTitle); t != "" {
		q.Title = t
		q.TitleGuessed = false
	}
	if a := strings.TrimSpace(customAuthor); a != "" {
		var authors []string
		for _, part := range strings.Split(a, "&") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				authors = append(authors, trimmed)
			}
		}
		if len(authors) > 0 {
			q.Authors = authors
		}
	}
	if rawISBN := strings.TrimSpace(customISBN); rawISBN != "" {
		if isbn := metasource.NormalizeISBN(rawISBN); isbn != "" {
			q.ISBNs = []string{isbn}
			q.Unconfirmed = nil
		}
	}
	if q.Empty() {
		return MetaLookupResponse{}, metasource.ErrNoQuery
	}

	srcNames := cleanSourceNames(sources)
	if len(srcNames) == 0 {
		srcNames = cleanSourceNames(settings.MetaSources)
	}
	if len(srcNames) == 0 {
		isChinese := metasource.ChineseBook(curMeta.Languages, q.Title, q.Authors)
		srcNames = metasource.DefaultSourceNamesFor(isChinese, strings.TrimSpace(settings.GoogleBooksKey) != "")
		if isChinese && !slices.Contains(srcNames, metasource.NameOpenLibrary) {
			srcNames = append(srcNames, metasource.NameOpenLibrary)
		}
	}

	srcCfg := metasource.SourceConfig{
		Transport:       s.newHTTPTransport(settings.ProxyURL),
		WeReadTransport: s.newHTTPTransport(settings.WeReadProxyURL),
		GoogleKey:       strings.TrimSpace(settings.GoogleBooksKey),
		WeReadKey:       strings.TrimSpace(settings.WeReadAPIKey),
		MaxResults:      12,
	}
	res, err := metasource.Lookup(ctx, metasource.NewSources(srcNames, srcCfg), q, metasource.Options{
		MaxResults: 12,
	})
	if err != nil && len(res.Candidates) == 0 {
		return MetaLookupResponse{
			Query:        q,
			TitleFrom:    ext.TitleFrom,
			AuthorsFrom:  ext.AuthorsFrom,
			AltTitle:     ext.AltTitle,
			UsedSources:  srcNames,
			SourceErrors: errStrings(res.Errors),
		}, err
	}

	cands := make([]MetaCandidateDTO, 0, len(res.Candidates))
	for idx, c := range res.Candidates {
		plan := metasource.Plan(curMeta, c)
		diffs := make([]MetaChangeDTO, 0, len(plan))
		for _, ch := range plan {
			diffs = append(diffs, MetaChangeDTO{
				Field:           string(ch.Field),
				Old:             ch.Old,
				New:             ch.New,
				Fill:            ch.Fill,
				DefaultSelected: ch.DefaultSelected(),
				Editable:        ch.Editable(),
				Note:            ch.Note,
				CoverURL:        ch.CoverURL(),
			})
		}
		cands = append(cands, MetaCandidateDTO{
			Index:       idx,
			Sources:     c.Sources,
			Match:       string(c.Match),
			Score:       c.Score,
			Title:       c.Title,
			Authors:     c.Authors,
			Publisher:   c.Publisher,
			Published:   c.Published,
			Languages:   c.Languages,
			Tags:        c.Tags,
			SeriesLabel: c.SeriesLabel(),
			ISBN:        c.ISBN(),
			Description: c.Description,
			CoverURL:    c.CoverURL,
			Diff:        diffs,
		})
	}

	return MetaLookupResponse{
		Query:        q,
		TitleFrom:    ext.TitleFrom,
		AuthorsFrom:  ext.AuthorsFrom,
		AltTitle:     ext.AltTitle,
		UsedSources:  srcNames,
		Candidates:   cands,
		SourceErrors: errStrings(res.Errors),
	}, nil
}

func cleanSourceNames(in []string) []string {
	var out []string
	for _, s := range in {
		n := strings.ToLower(strings.TrimSpace(s))
		if n != "" && slices.Contains(metasource.KnownSourceNames, n) && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func errStrings(errs []metasource.SourceError) []string {
	if len(errs) == 0 {
		return nil
	}
	out := make([]string, len(errs))
	for i, e := range errs {
		out[i] = e.Error()
	}
	return out
}

// ApplyBookMetadata writes selected/edited metadata fields, optionally embeds cover and renames file.
func (s *DesktopService) ApplyBookMetadata(ctx context.Context, req ApplyMetaRequest) (LocalBook, error) {
	curMeta, format, err := ebookmeta.ReadFile(req.Path)
	if err != nil {
		return LocalBook{}, err
	}

	var edited []metasource.Change
	for fieldName, val := range req.Fields {
		if fieldName == string(metasource.FieldCover) {
			continue
		}
		ch := metasource.Change{Field: metasource.Field(fieldName)}
		if !ch.Editable() {
			continue
		}
		nextCh, editErr := ch.Edit(val)
		if editErr != nil {
			return LocalBook{}, fmt.Errorf("字段 %s 无效: %w", fieldName, editErr)
		}
		edited = append(edited, nextCh)
	}

	changes := metasource.BuildChanges(edited, func(metasource.Change) bool { return true })
	if changes == nil {
		changes = &ebookmeta.Changes{}
	}

	s.mu.RLock()
	settings := s.settings
	s.mu.RUnlock()

	if coverURL := strings.TrimSpace(req.CoverURL); coverURL != "" {
		cover, coverErr := metasource.FetchCover(ctx, s.newHTTPTransport(settings.ProxyURL), coverURL)
		if coverErr != nil {
			return LocalBook{}, fmt.Errorf("下载封面失败: %w", coverErr)
		}
		changes.Cover = cover
	} else if customCover := strings.TrimSpace(req.CustomCoverPath); customCover != "" {
		data, readErr := os.ReadFile(customCover)
		if readErr != nil {
			return LocalBook{}, readErr
		}
		mt := ebookmeta.SniffImage(data)
		if mt == "" {
			return LocalBook{}, errors.New("封面图片必须是 JPEG、PNG、GIF 或 WebP 格式")
		}
		changes.Cover = &ebookmeta.Cover{Data: data, MediaType: mt}
	}

	ebookmeta.DropUnsupported(format, changes)
	if !changes.Empty() {
		if err := ebookmeta.WriteFile(req.Path, changes); err != nil {
			return LocalBook{}, err
		}
	}

	targetPath := req.Path
	if req.Rename {
		updatedMeta, _, readErr := ebookmeta.ReadFile(req.Path)
		if readErr == nil && updatedMeta != nil {
			curMeta = updatedMeta
		}
		layoutRaw := strings.TrimSpace(req.NameLayout)
		if layoutRaw == "" {
			layoutRaw = settings.NameLayout
		}
		layout, err := metasource.ParseNameLayout(layoutRaw)
		if err != nil {
			layout = metasource.DefaultNameLayout
		}
		newName := metasource.FileNameWith(layout, curMeta.Title, curMeta.Authors, filepath.Ext(req.Path))
		if newName != "" && newName != filepath.Base(req.Path) {
			candidate := filepath.Join(filepath.Dir(req.Path), newName)
			if _, statErr := os.Stat(candidate); errors.Is(statErr, os.ErrNotExist) {
				if err := os.Rename(req.Path, candidate); err == nil {
					targetPath = candidate
				}
			}
		}
	}

	s.registerLocalCoverPath(targetPath)
	fi, err := os.Stat(targetPath)
	if err != nil {
		return LocalBook{}, err
	}
	return readLocalBook(targetPath, fi.Size(), fi.ModTime().Unix()), nil
}

// RevealInFinder opens the containing folder with the file selected.
func (s *DesktopService) RevealInFinder(ctx context.Context, filePath string) error {
	abs, ok := s.isAllowedLocalPath(filePath)
	if !ok {
		return errors.New("只能定位书库目录中的文件")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", abs).Start()
	case "windows":
		return exec.Command("explorer", "/select,", abs).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(abs)).Start()
	}
}

// OpenBookFile launches the e-book with the OS default reader application.
func (s *DesktopService) OpenBookFile(ctx context.Context, filePath string) error {
	abs, ok := s.isAllowedLocalPath(filePath)
	if !ok {
		return errors.New("只能打开书库目录中的文件")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", abs).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", abs).Start()
	default:
		return exec.Command("xdg-open", abs).Start()
	}
}

// DeleteLocalBook deletes a local e-book file inside configured library folders.
func (s *DesktopService) DeleteLocalBook(ctx context.Context, filePath string) error {
	abs, ok := s.isAllowedLocalPath(filePath)
	if !ok {
		return errors.New("只能删除书库目录中的文件")
	}
	if err := os.Remove(abs); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.allowedCovers, abs)
	s.mu.Unlock()
	return nil
}

// FetchRemoteCoverBytes fetches a remote book cover (either Z-Library or metasource Douban/OL/Goodreads)
// through Go so Referer headers (Douban HTTP 418 protection) and disk caching work cleanly.
func (s *DesktopService) FetchRemoteCoverBytes(ctx context.Context, rawURL, mode string) ([]byte, string, error) {
	if mode == "meta" {
		s.mu.RLock()
		proxyURL := s.settings.ProxyURL
		s.mu.RUnlock()
		cover, err := metasource.FetchCover(ctx, s.newHTTPTransport(proxyURL), rawURL)
		if err != nil {
			return nil, "", err
		}
		return cover.Data, cover.MediaType, nil
	}

	client, _ := s.getClient()
	if client == nil {
		return nil, "", errors.New("zlib client unavailable")
	}
	img, err := client.FetchCover(ctx, rawURL)
	if err != nil {
		return nil, "", err
	}
	// Re-read raw cached bytes if present, otherwise encode PNG.
	return encodeCoverPNG(img)
}

// HandleDroppedFiles validates and imports OS-dropped files into the local library.
func (s *DesktopService) HandleDroppedFiles(paths []string) {
	var valid []string
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(p))
		if slices.Contains(ebookmeta.Extensions, ext) {
			valid = append(valid, p)
		}
	}
	if len(valid) == 0 {
		s.emit("filedrop:error", "请拖入 EPUB / PDF / MOBI / AZW3 / TXT 格式电子书")
		return
	}
	books, err := s.ImportFilesToLibrary(context.Background(), valid)
	if err != nil {
		s.emit("filedrop:error", err.Error())
		return
	}
	s.emit("filedrop:imported", DroppedBooksEvent{
		Count: len(valid),
		Books: books,
	})
}

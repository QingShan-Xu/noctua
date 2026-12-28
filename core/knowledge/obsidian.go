package knowledge

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/heartleo/zlib/core/model"
)

const (
	startMarker = "<!-- noctua:start -->"
	endMarker   = "<!-- noctua:end -->"
)

var tagSeparators = regexp.MustCompile(`[^\p{L}\p{N}_/-]+`)

func hashtags(tags []string) string {
	seen := map[string]bool{}
	var clean []string
	for _, tag := range tags {
		s := strings.Trim(tagSeparators.ReplaceAllString(strings.TrimSpace(strings.TrimLeft(tag, "#")), "-"), "-/")
		if s != "" && !seen[s] {
			if strings.Trim(s, "0123456789") == "" {
				s = "_" + s
			}
			clean = append(clean, "#"+s)
			seen[s] = true
		}
	}
	return strings.Join(clean, " ")
}

func wiki(s string) string {
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]|#^<>", r) || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if s == "" {
		return ""
	}
	return "[[" + s + "]]"
}

// Vault writes stable per-book files in an Obsidian vault or Logseq pages directory.
type Vault struct {
	Dir string
	mu  sync.Mutex
}

func managedSection(d Document) (string, error) {
	content, err := ExportMarkdown(d, `{{range .Chapters}}
## {{.Title}}
{{range .Notes}}{{if .SelectedText}}
{{quote .SelectedText}}
{{end}}{{if .NoteMarkdown}}
{{.NoteMarkdown}}
{{end}}{{if .Tags}}
{{tags .Tags}}
{{end}}{{end}}{{end}}`)
	if err != nil {
		return "", err
	}
	lines := []string{"# " + strings.Join(strings.Fields(d.Book.Title), " ")}
	for _, author := range d.Book.Authors {
		if link := wiki(author); link != "" {
			lines = append(lines, link)
		}
	}
	lines = append(lines, hashtags(d.Book.Tags), string(content))
	body := strings.Join(lines, "\n")
	body = strings.NewReplacer(startMarker, "&lt;!-- noctua:start -->", endMarker, "&lt;!-- noctua:end -->").Replace(body)
	return startMarker + "\n" + strings.TrimSpace(body) + "\n" + endMarker, nil
}

func splice(old, block string) (string, error) {
	n, m := strings.Count(old, startMarker), strings.Count(old, endMarker)
	if n == 0 && m == 0 {
		if old != "" {
			old += "\n\n"
		}
		return old + block + "\n", nil
	}
	i, j := strings.Index(old, startMarker), strings.Index(old, endMarker)
	if n != 1 || m != 1 || i >= j {
		return "", errors.New("repair ambiguous Noctua markers before syncing")
	}
	return old[:i] + block + old[j+len(endMarker):], nil
}

// Sync returns the path even when no update is necessary. A title change
// does not fork the book or orphan handwritten sections.
func (v *Vault) Sync(d Document) (string, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if d.Book.ID == "" || strings.ContainsAny(d.Book.ID, "/\\:\x00\r\n") || !filepath.IsLocal(d.Book.ID) {
		return "", fs.ErrInvalid
	}
	name := "Noctua-" + d.Book.ID + ".md"
	full := filepath.Join(v.Dir, name)
	if err := os.MkdirAll(v.Dir, 0700); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(v.Dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	mode := fs.FileMode(0600)
	if info, err := root.Lstat(name); err == nil {
		if !info.Mode().IsRegular() {
			return "", fs.ErrInvalid
		}
		mode = info.Mode().Perm()
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	old, err := root.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	block, err := managedSection(d)
	if err != nil {
		return "", err
	}
	next, err := splice(string(old), block)
	if err != nil {
		return "", err
	}
	if next == string(old) {
		return full, nil
	}
	tmp := ".noctua-" + model.NewID()
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return "", err
	}
	defer root.Remove(tmp)
	_, err = f.WriteString(next)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	current, err := root.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if !bytes.Equal(old, current) {
		return "", errors.New("vault file changed during sync")
	}
	if err = root.Rename(tmp, name); err != nil {
		return "", err
	}
	return full, nil
}

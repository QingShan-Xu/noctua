package noctuaplugins_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
	noctuaplugins "github.com/heartleo/zlib/plugins/noctua"
)

func installLoopbackChartPlugin(t *testing.T, dir string) (*plugin.Manager, string) {
	t.Helper()
	pkgDir := t.TempDir()
	mainBytes, err := os.ReadFile(filepath.Join(dir, "main.js"))
	if err != nil {
		t.Fatal(err)
	}
	manifestBytes, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	patchedManifest := strings.Replace(string(manifestBytes), `"network:https"`, `"network:http"`, 1)
	if err := os.WriteFile(filepath.Join(pkgDir, "main.js"), mainBytes, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "plugin.json"), []byte(patchedManifest), 0600); err != nil {
		t.Fatal(err)
	}

	m, err := plugin.NewManager(t.TempDir(), plugin.Options{AllowLoopbackForTests: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)

	info, err := m.InstallFromDir(pkgDir, "")
	if err != nil {
		t.Fatalf("InstallFromDir(%s): %v", dir, err)
	}
	return m, info.Manifest.ID
}

func TestBundledChartManifestsAndEmbeddedFiles(t *testing.T) {
	if len(noctuaplugins.Bundled) < 5 {
		t.Fatalf("expected 5 bundled plugins, got %d", len(noctuaplugins.Bundled))
	}
	for _, bp := range noctuaplugins.Bundled {
		manifest, err := reader.LoadPluginManifest(filepath.Join(bp.Dir, "plugin.json"))
		if err != nil {
			t.Fatalf("LoadPluginManifest(%s): %v", bp.Dir, err)
		}
		if manifest.ID != bp.ID {
			t.Fatalf("manifest ID mismatch for %s: got %q, want %q", bp.Dir, manifest.ID, bp.ID)
		}
		for _, f := range bp.Files {
			if raw, err := bp.FS.ReadFile(bp.Dir + "/" + f); err != nil || len(raw) == 0 {
				t.Fatalf("embedded %s/%s missing: %v", bp.Dir, f, err)
			}
		}
	}
}

func TestWeReadChartsPluginLiveCacheAndNoSearch(t *testing.T) {
	var hits atomic.Int32
	var failNext atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if failNext.Load() {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/web/bookListInCategory/rising"):
			_, _ = w.Write([]byte(`{"books":[{"readingCount":42000,"bookInfo":{"bookId":"wr1","title":"三体（全三册）","author":"刘慈欣","cover":"https://cdn.weread.qq.com/weread/cover/1/s_123.jpg","intro":"地球往事三部曲。","category":"精品小说-科幻小说","newRating":940,"publishTime":"2008-01-01 00:00:00","isbn":"9787536692930"}}]}`))
		case strings.HasPrefix(r.URL.Path, "/web/bookListInCategory/200000"):
			_, _ = w.Write([]byte(`{"books":[{"readingCount":18000,"bookInfo":{"bookId":"wr2","title":"长安的荔枝","author":"马伯庸","cover":"https://cdn.weread.qq.com/weread/cover/2/s_456.jpg","intro":"大唐天宝十四年。","category":"历史-历史小说","newRating":910,"publishTime":"2022-10-01 00:00:00"}}]}`))
		default:
			_, _ = w.Write([]byte(`{"books":[]}`))
		}
	}))
	defer srv.Close()

	m, id := installLoopbackChartPlugin(t, "weread-charts")
	if _, err := m.Call(t.Context(), id, "setBaseURL", srv.URL); err != nil {
		t.Fatalf("setBaseURL: %v", err)
	}
	prov, err := m.Provider(id)
	if err != nil {
		t.Fatal(err)
	}
	cp := prov.(source.ChartProvider)

	// Strategy A: chart-only plugin must return ErrNoSearch on Search.
	if _, err := prov.Search(t.Context(), "三体", 1); !errors.Is(err, source.ErrNoSearch) {
		t.Fatalf("expected source.ErrNoSearch, got %v", err)
	}

	books, err := cp.Chart(t.Context(), "popular", "", 1)
	if err != nil || len(books) != 1 {
		t.Fatalf("Chart(popular): %+v (%v)", books, err)
	}
	if books[0].Title != "三体（全三册）" || books[0].ISBN != "9787536692930" || !strings.Contains(books[0].CoverURL, "/t6_123.jpg") || books[0].LatestChapter != "9.4★" {
		t.Fatalf("unexpected mapped book: %+v", books[0])
	}

	// Second call must hit local /data cache without an extra HTTP call.
	before := hits.Load()
	books2, err := cp.Chart(t.Context(), "popular", "", 1)
	if err != nil || len(books2) != 1 || hits.Load() != before {
		t.Fatalf("expected cached response without HTTP hit: hits=%d->%d err=%v", before, hits.Load(), err)
	}

	// Category routing works.
	hist, err := cp.Chart(t.Context(), "popular", "历史", 1)
	if err != nil || len(hist) != 1 || hist[0].Title != "长安的荔枝" {
		t.Fatalf("Chart(历史): %+v (%v)", hist, err)
	}

	// getDetail serves cached entry.
	detail, err := prov.GetDetail(t.Context(), "weread:wr1")
	if err != nil || detail.Title != "三体（全三册）" {
		t.Fatalf("GetDetail: %+v (%v)", detail, err)
	}

	// Clear cache + trigger 503 returns clean public error.
	_, _ = m.Call(t.Context(), id, "clearCache")
	failNext.Store(true)
	if _, err := cp.Chart(t.Context(), "popular", "", 1); err == nil {
		t.Fatal("expected error on 503 with empty cache")
	}
}

func TestDoubanAppleAndOpenLibraryChartPlugins(t *testing.T) {
	t.Run("douban-charts", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.Header.Get("Referer"), "http://") {
				http.Error(w, "missing referer", http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"subject_collection_items":[{"id":"2567698","title":"三体","author":["[中] 刘慈欣"],"cover":{"url":"https://img1.doubanio.com/view/subject/l/public/s2768378.jpg"},"description":"文化大革命如火如荼进行的同时。","card_subtitle":"[中] 刘慈欣 / 重庆出版社 / 2008","year":"2008","rating":{"value":8.9,"count":500000},"tags":[{"name":"科幻"}]}]}`))
		}))
		defer srv.Close()

		m, id := installLoopbackChartPlugin(t, "douban-charts")
		_, err := m.Call(t.Context(), id, "setBaseURL", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		prov, err := m.Provider(id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := prov.Search(t.Context(), "三体", 1); !errors.Is(err, source.ErrNoSearch) {
			t.Fatalf("expected ErrNoSearch, got %v", err)
		}
		books, err := prov.(source.ChartProvider).Chart(t.Context(), "rating", "", 1)
		if err != nil || len(books) != 1 || books[0].Title != "三体" || books[0].LatestChapter != "8.9★" {
			t.Fatalf("douban chart: %+v (%v)", books, err)
		}
	})

	t.Run("apple-books-charts", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"feed":{"results":[{"id":"a1","name":"Project Hail Mary","artistName":"Andy Weir","releaseDate":"2021-05-04","artworkUrl100":"https://is1-ssl.mzstatic.com/image/thumb/x/100x150bb.png","genres":[{"name":"Sci-Fi & Fantasy"},{"name":"Books"}]}]}}`))
		}))
		defer srv.Close()

		m, id := installLoopbackChartPlugin(t, "apple-books-charts")
		_, err := m.Call(t.Context(), id, "setBaseURL", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		prov, err := m.Provider(id)
		if err != nil {
			t.Fatal(err)
		}
		books, err := prov.(source.ChartProvider).Chart(t.Context(), "popular", "科幻", 1)
		if err != nil || len(books) != 1 || books[0].Title != "Project Hail Mary" || !strings.Contains(books[0].CoverURL, "/600x900bb.") {
			t.Fatalf("apple books chart: %+v (%v)", books, err)
		}
	})

	t.Run("openlibrary-charts", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"works":[{"key":"/works/OL1W","title":"Dune","author_name":["Frank Herbert"],"first_publish_year":1965,"edition_count":142,"cover_i":999,"availability":{"isbn":"9780441172719"}}]}`))
		}))
		defer srv.Close()

		m, id := installLoopbackChartPlugin(t, "openlibrary-charts")
		_, err := m.Call(t.Context(), id, "setBaseURL", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		prov, err := m.Provider(id)
		if err != nil {
			t.Fatal(err)
		}
		books, err := prov.(source.ChartProvider).Chart(t.Context(), "popular", "", 1)
		if err != nil || len(books) != 1 || books[0].ISBN != "9780441172719" || !strings.Contains(books[0].CoverURL, "/b/id/999-L.jpg") {
			t.Fatalf("openlibrary chart: %+v (%v)", books, err)
		}
	})
}

package views

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/source"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	zlibraryPluginID    = "noctua.zlibrary"
	unifiedRankSourceID = "unified"
)

// magBook unifies local library editions, live Z-Library catalog books, and
// curated literary magazine entries for the scrollable editorial Home feed.
type magBook struct {
	Key          string
	Title        string
	Subtitle     string
	Author       string
	ISBN         string
	CoverQuery   string
	Channel      string // "publish" or "webnovel"
	Category     string
	Theme        string
	Motif        string
	Format       string
	Year         string
	Size         string
	ReadTime     string
	Score        string
	Badge        string
	Headline     string
	EditorNote   string
	Description  string
	PullQuote    string
	AmbientHex   string
	AccentHex    string
	CoverURL     string
	SearchQuery  string
	SourceName   string
	FusionScore  float64
	ChartSources []model.ChartRankSource
	Local        *model.Book
	Source       *model.SourceBook
	Alts         []model.SourceBook
}

func (m magBook) isLocal() bool  { return m.Local != nil }
func (m magBook) isRemote() bool { return m.Source != nil && m.Source.BookURL != "" }

func (m magBook) ambientColor() s.Color {
	if m.Local != nil {
		return design.Ambient(*m.Local)
	}
	if c, err := s.ParseHex(m.AmbientHex); err == nil {
		return c
	}
	return s.Hex("#244369")
}

func (m magBook) accentColor() s.Color {
	if c, err := s.ParseHex(m.AccentHex); err == nil {
		return c
	}
	return m.ambientColor()
}

func (m magBook) coverArt() design.CoverArt {
	return design.CoverArt{
		Title:    m.Title,
		Subtitle: m.Subtitle,
		Author:   m.Author,
		Motif:    m.Motif,
		Base:     m.ambientColor(),
		Accent:   m.accentColor(),
	}
}

func (v *View) zlibraryPlugin() (model.InstalledPlugin, bool) {
	for _, pl := range v.Plugins {
		if pl.Manifest.ID == zlibraryPluginID {
			return pl, true
		}
	}
	return model.InstalledPlugin{}, false
}

func (v *View) visibleHomeSources() []model.HomeSourceInfo {
	var out []model.HomeSourceInfo
	for _, src := range v.homeSources {
		if src.Enabled && src.ShowOnHome {
			out = append(out, src)
		}
	}
	return out
}

func (v *View) multiSourceActive() bool {
	return len(v.visibleHomeSources()) >= 2
}

func (v *View) findVisibleHomeSource(id string) (model.HomeSourceInfo, bool) {
	if id == "" {
		return model.HomeSourceInfo{}, false
	}
	for _, src := range v.visibleHomeSources() {
		if src.ID == id {
			return src, true
		}
	}
	return model.HomeSourceInfo{}, false
}

func (v *View) isUnifiedRankMode() bool {
	if !v.multiSourceActive() {
		return false
	}
	return v.rankSourceID == "" || v.rankSourceID == unifiedRankSourceID
}

func (v *View) activeRankSource() (model.HomeSourceInfo, bool) {
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		return model.HomeSourceInfo{}, false
	}
	if v.rankSourceID != "" && v.rankSourceID != unifiedRankSourceID {
		for _, src := range vis {
			if src.ID == v.rankSourceID {
				return src, true
			}
		}
	}
	return vis[0], true
}

func (v *View) canDownloadSource(sourceID string) bool {
	if sourceID == "" {
		return false
	}
	for _, src := range v.homeSources {
		if src.ID == sourceID {
			return !src.ChartOnly
		}
	}
	for _, pl := range v.Plugins {
		if pl.Manifest.ID == sourceID {
			if len(pl.Methods) == 0 {
				return true
			}
			return slices.Contains(pl.Methods, "download") || slices.Contains(pl.Methods, "getTOC") || slices.Contains(pl.Methods, "search")
		}
	}
	return true
}

func (v *View) downloadableAlts(m magBook) []model.SourceBook {
	var out []model.SourceBook
	seen := make(map[string]bool)
	add := func(sb model.SourceBook) {
		if sb.BookURL == "" || !v.canDownloadSource(sb.SourceID) {
			return
		}
		key := sb.SourceID + "\x00" + sb.BookURL
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, sb)
	}
	for _, alt := range m.Alts {
		add(alt)
	}
	if m.Source != nil {
		add(*m.Source)
	}
	if v.magRoutes != nil && v.magRoutesKey == magRouteKey(m) {
		for _, r := range v.magRoutes.Routes {
			add(r)
		}
	}
	return out
}

func (v *View) hasDownloadableSource(m magBook) bool {
	return len(v.downloadableAlts(m)) > 0
}

func magRouteKey(m magBook) string {
	return strings.TrimSpace(m.Title) + "|" + strings.TrimSpace(m.Author) + "|" + strings.TrimSpace(m.ISBN)
}

func defaultRankCharts() []model.SourceChart {
	return []model.SourceChart{
		{ID: "popular", Name: "热门"},
		{ID: "recommended", Name: "推荐"},
		{ID: "newest", Name: "新书"},
		{ID: "rating", Name: "口碑"},
	}
}

func (v *View) activeRankCharts() []model.SourceChart {
	if !v.multiSourceActive() || v.isUnifiedRankMode() {
		return defaultRankCharts()
	}
	src, ok := v.activeRankSource()
	if ok && len(src.Charts) > 0 {
		return src.Charts
	}
	return []model.SourceChart{{ID: "", Name: "最新"}}
}

func (v *View) effectiveRankChartID() string {
	charts := v.activeRankCharts()
	if len(charts) == 0 {
		return ""
	}
	for _, ch := range charts {
		if ch.ID == v.rankChartID {
			return ch.ID
		}
	}
	return charts[0].ID
}

func (v *View) isPluginSource(sourceID string) bool {
	if sourceID == "" || sourceID == zlibraryPluginID {
		return true
	}
	for _, src := range v.homeSources {
		if src.ID == sourceID {
			return src.Kind == model.SourceKindPlugin
		}
	}
	for _, pl := range v.Plugins {
		if pl.Manifest.ID == sourceID {
			return true
		}
	}
	return false
}

func (v *View) enabledExternalSourceCount() int {
	if len(v.homeSources) > 0 {
		n := 0
		for _, s := range v.homeSources {
			if s.Enabled && !s.ChartOnly {
				n++
			}
		}
		return n
	}
	n := 0
	for _, pl := range v.Plugins {
		if pl.Enabled && slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
			if len(pl.Methods) == 0 || slices.Contains(pl.Methods, "search") {
				n++
			}
		}
	}
	for _, src := range v.Sources {
		if src.Enabled {
			n++
		}
	}
	return n
}

func (v *View) shouldLoadHomeAggregate() bool {
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		return false
	}
	if len(vis) >= 2 {
		return true
	}
	return vis[0].ID != zlibraryPluginID
}

func (v *View) loadHomeSources() {
	if v.Client == nil || v.Context == nil {
		return
	}
	post := v.Context.Post
	v.jobs.Go(func() {
		sources, err := v.Client.ListHomeSources(v.ctx)
		if err != nil || v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.homeSources = sources
			vis := v.visibleHomeSources()
			if v.activeSourceID != "" {
				if _, ok := v.findVisibleHomeSource(v.activeSourceID); !ok {
					v.activeSourceID = ""
					v.activeNativeCat = ""
					v.sourceFeedBooks = nil
					v.sourceFeedKey = ""
				}
			}
			if len(vis) >= 2 {
				if v.rankSourceID == "" || v.rankSourceID == unifiedRankSourceID {
					v.rankSourceID = unifiedRankSourceID
					if v.rankChartID == "" {
						v.rankChartID = "popular"
					}
				} else if src, ok := v.findVisibleHomeSource(v.rankSourceID); !ok {
					v.rankSourceID = unifiedRankSourceID
					v.rankChartID = "popular"
				} else if v.rankChartID == "" && len(src.Charts) > 0 {
					v.rankChartID = src.Charts[0].ID
				}
			} else {
				v.activeSourceID = ""
				v.activeNativeCat = ""
				v.sourceFeedBooks = nil
				v.sourceFeedKey = ""
				v.rankChartBooks = nil
				v.rankUnifiedBooks = nil
				v.rankChartKey = ""
			}
			if !v.shouldLoadHomeAggregate() {
				v.homeAgg = source.AggregateResult{}
				v.homeAggKey = ""
			}
			v.changed()
			if v.shouldLoadHomeAggregate() {
				v.loadHomeAggregate(false)
			}
			if v.multiSourceActive() {
				v.loadRankChart(false)
			}
		})
	})
}

func (v *View) loadHomeAggregate(force bool) {
	if v.Client == nil || v.Context == nil {
		return
	}
	vis := v.visibleHomeSources()
	if len(vis) == 0 {
		v.homeAgg = source.AggregateResult{}
		v.homeAggKey = ""
		return
	}
	ids := make([]string, len(vis))
	for i, src := range vis {
		ids[i] = src.ID
	}
	cat := v.homeCategory
	key := strings.Join(ids, ",") + "|" + cat
	if !force && v.homeAggKey == key && (len(v.homeAgg.Merged) > 0 || len(v.homeAgg.Swimlanes) > 0) {
		return
	}
	v.homeAggKey = key
	post := v.Context.Post
	v.jobs.Go(func() {
		res, err := v.Client.DiscoverHomeAggregated(v.ctx, cat, 1)
		if err != nil || v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.homeAggKey != key {
				return
			}
			v.homeAgg = res
			v.changed()
		})
	})
}

func (v *View) loadRankChart(force bool) {
	if v.Client == nil || v.Context == nil || !v.multiSourceActive() {
		return
	}
	chartID := v.effectiveRankChartID()
	cat := v.homeCategory
	if v.isUnifiedRankMode() {
		key := unifiedRankSourceID + "|" + chartID + "|" + cat
		if !force && v.rankChartKey == key && len(v.rankUnifiedBooks) > 0 {
			return
		}
		v.rankChartKey = key
		v.rankChartBooks = nil
		v.rankUnifiedBooks = nil
		post := v.Context.Post
		v.jobs.Go(func() {
			res, err := v.Client.DiscoverUnifiedChart(v.ctx, chartID, cat, 1)
			if v.ctx.Err() != nil {
				return
			}
			post(func() {
				if v.ctx.Err() != nil || v.rankChartKey != key {
					return
				}
				if err == nil {
					v.rankUnifiedBooks = res.Merged
				}
				v.changed()
			})
		})
		return
	}
	src, ok := v.activeRankSource()
	if !ok {
		return
	}
	key := src.ID + "|" + chartID + "|" + cat
	if !force && v.rankChartKey == key && len(v.rankChartBooks) > 0 {
		return
	}
	v.rankChartKey = key
	v.rankChartBooks = nil
	v.rankUnifiedBooks = nil
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverSourceChart(v.ctx, src.ID, chartID, cat, 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.rankChartKey != key {
				return
			}
			if err == nil {
				v.rankChartBooks = books
			}
			v.changed()
		})
	})
}

func (v *View) loadActiveSourceFeed(force bool) {
	if v.Client == nil || v.Context == nil || v.activeSourceID == "" {
		return
	}
	srcID := v.activeSourceID
	cat := v.activeNativeCat
	if cat == "" {
		cat = v.homeCategory
	}
	key := srcID + "|" + cat
	if !force && v.sourceFeedKey == key && len(v.sourceFeedBooks) > 0 {
		return
	}
	v.sourceFeedKey = key
	v.sourceFeedBooks = nil
	isPlugin := v.isPluginSource(srcID)
	post := v.Context.Post
	v.jobs.Go(func() {
		var (
			books []model.SourceBook
			err   error
		)
		if isPlugin {
			books, err = v.Client.DiscoverPlugin(v.ctx, srcID, cat, 1)
		} else {
			books, err = v.Client.DiscoverSourceChart(v.ctx, srcID, "", cat, 1)
		}
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.sourceFeedKey != key {
				return
			}
			if err == nil {
				v.sourceFeedBooks = books
			}
			v.changed()
		})
	})
}

func (v *View) loadZLibraryStatus() {
	pl, ok := v.zlibraryPlugin()
	if !ok || !pl.Enabled {
		v.zlibLoaded = true
		v.zlibLoggedIn = false
		v.zlibRec = nil
		v.zlibPop = nil
		v.zlibCatBooks = nil
		v.zlibCatKey = ""
		return
	}
	v.ensurePluginAuthLoaded(pl, true)
}

func (v *View) refreshZLibraryFeeds() {
	pl, ok := v.zlibraryPlugin()
	if !ok || !pl.Enabled || !v.zlibLoggedIn {
		return
	}
	v.zlibLoading = true
	v.zlibStatusErr = ""
	v.zlibPage = 1
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		rec, errRec := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "recommended", 1)
		pop, errPop := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "popular", 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if errRec == nil && len(rec) > 0 {
				v.zlibRec = rec
			}
			if errPop == nil && len(pop) > 0 {
				v.zlibPop = pop
			}
			if errRec != nil && errPop != nil {
				v.zlibStatusErr = errRec.Error()
			}
			v.changed()
		})
	})
}

func (v *View) loadZLibraryCategory(cat string, page int) {
	if v.Client == nil || v.Context == nil || !v.zlibLoggedIn || cat == "" {
		return
	}
	queryMap := map[string]string{
		"文学":  "q:文学",
		"小说":  "q:小说",
		"科幻":  "q:科幻",
		"悬疑":  "q:悬疑",
		"历史":  "q:历史",
		"社科":  "q:社科",
		"哲学":  "q:哲学",
		"技术":  "q:编程",
		"设计":  "q:设计",
		"玄幻":  "q:玄幻",
		"仙侠":  "q:仙侠",
		"都市":  "q:都市",
		"轻小说": "q:轻小说",
	}
	key, ok := queryMap[cat]
	if !ok {
		return
	}
	if page <= 1 && v.zlibCatKey == cat && len(v.zlibCatBooks) > 0 {
		return
	}
	v.zlibCatKey = cat
	v.zlibPage = max(1, page)
	v.zlibLoading = true
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, key, max(1, page))
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if err == nil && v.zlibCatKey == cat {
				if page <= 1 {
					v.zlibCatBooks = books
				} else {
					v.zlibCatBooks = append(v.zlibCatBooks, books...)
				}
			}
			v.changed()
		})
	})
}

func (v *View) loadMoreZLibraryFeed() {
	if !v.zlibLoggedIn || v.zlibLoading {
		return
	}
	nextPage := max(2, v.zlibPage+1)
	if v.homeCategory != "" {
		v.loadZLibraryCategory(v.homeCategory, nextPage)
		return
	}
	v.zlibPage = nextPage
	v.zlibLoading = true
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		books, err := v.Client.DiscoverPlugin(v.ctx, zlibraryPluginID, "q:经典", nextPage)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibLoading = false
			if !v.fail(err) && len(books) > 0 {
				v.zlibRec = append(v.zlibRec, books...)
			}
			v.changed()
		})
	})
}

func acquireKey(sourceID, ref string) string {
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	return sourceID + "\x00" + ref
}

func (v *View) isAcquiring(sourceID, ref string) bool {
	if v.zlibAcquiring == "" || ref == "" {
		return false
	}
	return v.zlibAcquiring == ref || v.zlibAcquiring == acquireKey(sourceID, ref)
}

func (v *View) acquireZLibraryBook(ref, title string) {
	v.acquireFromSource(zlibraryPluginID, ref, title)
}

func (v *View) acquireSourceBook(sb model.SourceBook) {
	sourceID := sb.SourceID
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	ref := sb.BookURL
	if !v.isPluginSource(sourceID) && strings.TrimSpace(sb.DownloadURL) != "" {
		ref = strings.TrimSpace(sb.DownloadURL)
	}
	v.acquireFromSource(sourceID, ref, sb.Title)
}

func (v *View) acquireFromSource(sourceID, ref, title string) {
	if v.Client == nil || v.Context == nil || ref == "" || v.zlibAcquiring != "" {
		return
	}
	if sourceID == "" {
		sourceID = zlibraryPluginID
	}
	isPlugin := v.isPluginSource(sourceID)
	v.zlibAcquiring = acquireKey(sourceID, ref)
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		var (
			b   *model.Book
			err error
		)
		if isPlugin {
			b, err = v.Client.AcquireFromPlugin(v.ctx, sourceID, ref)
		} else {
			err = v.Client.Article(v.ctx, ref)
		}
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.zlibAcquiring = ""
			if !v.fail(err) {
				v.Refresh()
				if b != nil {
					v.Context.Toast("已下载入库：《" + b.Title + "》")
					v.magDetail = nil
					v.Open(*b, nil)
					return
				}
				v.Context.Toast("已下载入库：《" + title + "》")
				v.magDetail = nil
			}
			v.changed()
		})
	})
}

func (v *View) searchZLibraryForDetail(query string) {
	if !v.zlibLoggedIn || strings.TrimSpace(query) == "" {
		return
	}
	v.magSearching = true
	v.magSearchHits = nil
	v.changed()
	post := v.Context.Post
	v.jobs.Go(func() {
		hits, err := v.Client.SearchPlugin(v.ctx, zlibraryPluginID, query, 1)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			v.magSearching = false
			if !v.fail(err) {
				v.magSearchHits = hits
			}
			v.changed()
		})
	})
}

// magCoverSignal resolves a real photographic book cover via local disk cache,
// direct CoverURL (Z-Library / Open Library / Douban), or metasource ISBN/title lookup.
func (v *View) magCoverSignal(m magBook) *ui.Signal[*ui.Bitmap] {
	if m.Local != nil && m.Local.CoverHash != "" {
		return v.coverSignal(*m.Local)
	}
	cacheKey := m.Key
	if cacheKey == "" {
		cacheKey = m.CoverURL
	}
	if cacheKey == "" {
		return nil
	}
	if sig, ok := v.remoteCovers[cacheKey]; ok {
		return sig
	}
	sig := ui.NewSignal[*ui.Bitmap](nil)
	v.remoteCovers[cacheKey] = sig
	v.remoteOrder = append(v.remoteOrder, cacheKey)
	if len(v.remoteOrder) > 64 {
		delete(v.remoteCovers, v.remoteOrder[0])
		v.remoteOrder = v.remoteOrder[1:]
	}

	lookupTitle := m.CoverQuery
	if lookupTitle == "" {
		lookupTitle = m.Title
	}
	author, isbn, rawURL := m.Author, m.ISBN, m.CoverURL
	v.coversActive.Add(1)
	var img image.Image
	post := v.Context.Post
	v.jobs.Go(func() {
		defer v.coversActive.Add(-1)
		select {
		case v.coverSlots <- struct{}{}:
			defer func() { <-v.coverSlots }()
		case <-v.ctx.Done():
			return
		}
		raw, err := v.Client.ResolveBookCover(v.ctx, lookupTitle, author, isbn, rawURL)
		if err != nil || len(raw) == 0 || v.ctx.Err() != nil {
			return
		}
		cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32000000/cfg.Height {
			return
		}
		decoded, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return
		}
		if max(cfg.Width, cfg.Height) > 720 {
			ratio := 720 / float64(max(cfg.Width, cfg.Height))
			dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*ratio)), max(1, int(float64(cfg.Height)*ratio))))
			draw.ApproxBiLinear.Scale(dst, dst.Bounds(), decoded, decoded.Bounds(), draw.Src, nil)
			decoded = dst
		}
		img = decoded
		post(func() {
			if v.ctx.Err() == nil && img != nil {
				sig.Set(ui.NewBitmap(img))
			}
		})
	})
	return sig
}

func (v *View) CoversLoading() bool { return v.coversActive.Load() > 0 }

func localToMag(b model.Book, cols []model.Collection) magBook {
	bookCopy := b
	cat := "古典文学"
	for _, cid := range b.Collections {
		for _, c := range cols {
			if c.ID == cid {
				cat = c.Name
				break
			}
		}
	}
	size := "EPUB"
	if len(b.Files) > 0 && b.Files[0].FileSize > 0 {
		kb := float64(b.Files[0].FileSize) / 1024
		if kb >= 1024 {
			size = fmt.Sprintf("%.1f MB", kb/1024)
		} else {
			size = fmt.Sprintf("%.0f KB", kb)
		}
	}
	year := "未读"
	score := "本地"
	if b.Progress != nil && percent(b) > 0 {
		year = fmt.Sprintf("已读 %.0f%%", percent(b))
	}
	subtitle := b.SortTitle
	if subtitle == "" {
		subtitle = "LOCAL BOOK"
	}
	editorNote := "已存入本地书库，可直接打开阅读、划线和记笔记。"
	desc := b.Description
	pullQuote := b.Description
	headline := b.Title
	switch b.Title {
	case "逍遥游":
		desc = "《庄子·内篇》开篇之作。从北冥之鱼化鹏南徙九万里，到蜩与学鸠、斥鴳之笑，层层展开小大之辩，最终归于“乘天地之正，而御六气之辩，以游无穷”的精神自由。"
		pullQuote = "北冥有鱼，其名为鲲。鲲之大，不知其几千里也。化而为鸟，其名为鹏。"
		editorNote = "已存入本地书库，点击即可直接阅读、划线或记笔记。"
	case "赤壁赋":
		desc = "苏轼谪居黄州期间泛舟赤壁所作名篇。借江水与明月的变与不变，在主客问答间化解人生须臾之悲，写尽旷达超然的心境。"
		pullQuote = "惟江上之清风，与山间之明月，耳得之而为声，目遇之而成色，取之无禁，用之不竭。"
		editorNote = "已存入本地书库，点击即可继续阅读或添加笔记。"
	default:
		if desc == "" {
			desc = editorNote
		}
	}
	return magBook{
		Key:         "local:" + b.ID,
		Title:       b.Title,
		Subtitle:    subtitle,
		Author:      by(b),
		ISBN:        b.ISBN,
		Category:    cat,
		Theme:       "solitude",
		Format:      primaryFormat(b),
		Year:        year,
		Size:        size,
		ReadTime:    "约 15 分钟",
		Score:       score,
		Badge:       "本地",
		Headline:    headline,
		EditorNote:  editorNote,
		Description: desc,
		PullQuote:   pullQuote,
		AmbientHex:  b.AmbientColor,
		Local:       &bookCopy,
	}
}

func sourceBookDisplayName(sb model.SourceBook) string {
	if name := strings.TrimSpace(sb.SourceName); name != "" {
		return name
	}
	if sb.SourceID == "" || sb.SourceID == zlibraryPluginID {
		return "Z-Library"
	}
	return sb.SourceID
}

func sourceToMag(sb model.SourceBook, idx int) magBook {
	copySB := sb
	srcName := sourceBookDisplayName(sb)
	palettes := [][2]string{
		{"#13294B", "#38BDF8"},
		{"#78351A", "#F59E0B"},
		{"#16433B", "#34D399"},
		{"#3F2359", "#C084FC"},
		{"#6B1F2E", "#FB7185"},
		{"#15314B", "#60A5FA"},
	}
	pair := palettes[idx%len(palettes)]
	fmtStr := strings.ToUpper(strings.TrimSpace(sb.Format))
	if fmtStr == "" {
		if sb.DownloadURL == "" && sb.TOCURL == "" {
			fmtStr = "榜单"
		} else {
			fmtStr = "EPUB"
		}
	}
	author := strings.Join(sb.Authors, " · ")
	if author == "" {
		author = srcName
	}
	size := sb.WordCount
	if size == "" {
		size = fmtStr
	}
	score := sb.LatestChapter
	if score == "" {
		score = fmtStr
	}
	year := "推荐"
	cat := ""
	for _, t := range sb.Tags {
		if len(t) == 4 && t[0] >= '1' && t[0] <= '2' {
			year = t
		} else if cat == "" && !strings.Contains(t, "★") && !strings.Contains(t, "MB") && !strings.Contains(t, "KB") {
			cat = t
		}
	}
	if cat == "" {
		if sb.Channel == "webnovel" {
			cat = "网文"
		} else if srcName == "Z-Library" {
			cat = "Z-Library"
		} else {
			cat = "图书"
		}
	}
	desc := sb.Description
	if desc == "" {
		if srcName == "Z-Library" {
			desc = "来自 Z-Library 插件的实时推荐书目，支持一键下载入库并用原生 GPU 阅读器排版阅读。"
		} else if sb.Format == "" && sb.DownloadURL == "" && sb.TOCURL == "" {
			desc = fmt.Sprintf("来自 %s 的实时榜单书目，点开后将自动匹配已安装的可用下载线路。", srcName)
		} else {
			desc = fmt.Sprintf("来自 %s 的实时书目，支持下载或导入阅读。", srcName)
		}
	}
	badge := srcName
	subtitle := strings.ToUpper(srcName)
	if srcName == "Z-Library" {
		badge = "Z-Library 推荐"
		subtitle = "Z-LIBRARY EDITION"
	}
	keyPrefix := sb.SourceID
	if keyPrefix == "" {
		keyPrefix = "zlib"
	}
	return magBook{
		Key:         keyPrefix + ":" + sb.BookURL,
		Title:       sb.Title,
		Subtitle:    subtitle,
		Author:      author,
		ISBN:        sb.ISBN,
		Channel:     sb.Channel,
		Category:    cat,
		Format:      fmtStr,
		Year:        year,
		Size:        size,
		ReadTime:    year,
		Score:       score,
		Badge:       badge,
		Headline:    sb.Title,
		EditorNote:  desc,
		Description: desc,
		PullQuote:   desc,
		AmbientHex:  pair[0],
		AccentHex:   pair[1],
		CoverURL:    sb.CoverURL,
		SearchQuery: sb.Title,
		SourceName:  srcName,
		Source:      &copySB,
		Alts:        []model.SourceBook{copySB},
	}
}

func mergedToMag(mb model.MergedBook, idx int) magBook {
	m := sourceToMag(mb.Primary, idx)
	if len(mb.Sources) > 0 {
		m.Alts = slices.Clone(mb.Sources)
	}
	m.FusionScore = mb.FusionScore
	if len(mb.ChartSources) > 0 {
		m.ChartSources = slices.Clone(mb.ChartSources)
	}
	m.SourceName = sourceBookDisplayName(mb.Primary)
	if mb.Key != "" {
		m.Key = "merged:" + mb.Key
	}
	if len(mb.ChartSources) > 1 {
		m.Badge = fmt.Sprintf("%d 榜融合", len(mb.ChartSources))
	} else if len(m.Alts) > 1 {
		m.Badge = fmt.Sprintf("%s · %d 源", m.SourceName, len(m.Alts))
	}
	return m
}

// magCover renders a real photographic book cover (fetched via metasource / Z-Library /
// local EPUB cover) with instant procedural fallback while loading or offline.
func (v *View) magCover(m magBook, w, h, radius float32, interactive bool, fn func()) {
	sig := v.magCoverSignal(m)
	if sig != nil {
		ui.Dynamic(func() { v.drawMagJacket(m, w, h, radius, sig.Get(), interactive, fn) })
		return
	}
	v.drawMagJacket(m, w, h, radius, nil, interactive, fn)
}

func (v *View) drawMagJacket(m magBook, w, h, radius float32, bm *ui.Bitmap, interactive bool, fn func()) {
	rim := v.pal.Line
	var el ui.Element
	if interactive && fn != nil {
		el = action(m.Title, fn).Style(
			s.Width(w), s.Height(h), s.Radius(radius), s.NoShrink(true),
			s.BorderWidth(1), s.BorderColor(rim),
			s.Shadow(
				s.BoxShadow{Y: 8, Blur: 22, Spread: -4, Color: s.RGBA(0, 0, 0, .36)},
				s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, .16)},
			),
			s.Hover(
				s.Y(-3),
				s.Shadow(
					s.BoxShadow{Y: 14, Blur: 28, Spread: -4, Color: s.RGBA(0, 0, 0, .44)},
					s.BoxShadow{Y: 4, Blur: 10, Color: s.RGBA(0, 0, 0, .20)},
				),
			),
			s.Pressed(s.Y(-1), s.Scale(0.99)),
			coverLiftTr,
		)
	} else {
		el = ui.Box().Style(
			s.Width(w), s.Height(h), s.Radius(radius), s.NoShrink(true),
			s.BorderWidth(1), s.BorderColor(rim),
			s.Shadow(
				s.BoxShadow{Y: 6, Blur: 16, Spread: -3, Color: s.RGBA(0, 0, 0, .28)},
				s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(0, 0, 0, .12)},
			),
		)
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		design.DrawEditorialJacket(p, r, m.coverArt(), bm, radius)
	})
}

func (v *View) loadBookRoutes(m magBook) {
	if v.Client == nil || v.Context == nil {
		return
	}
	key := magRouteKey(m)
	if strings.TrimSpace(m.Title) == "" && strings.TrimSpace(m.ISBN) == "" {
		return
	}
	v.magRoutes = nil
	v.magRoutesKey = key
	v.magRoutesLoading = true
	v.changed()
	post := v.Context.Post
	title, author, isbn := m.Title, m.Author, m.ISBN
	v.jobs.Go(func() {
		res, err := v.Client.ResolveBookRoutes(v.ctx, title, author, isbn)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil || v.magRoutesKey != key {
				return
			}
			v.magRoutesLoading = false
			if err == nil {
				v.magRoutes = &res
			}
			v.changed()
		})
	})
}

func (v *View) openMagBook(m magBook) {
	if m.Local != nil {
		b := *m.Local
		v.detail = &b
		v.changed()
		return
	}
	copyM := m
	v.magDetail = &copyM
	v.magSearchHits = nil
	v.magSearching = false
	v.magRoutes = nil
	v.magRoutesKey = ""
	v.magRoutesLoading = false
	v.changed()
	if !v.hasDownloadableSource(copyM) {
		v.loadBookRoutes(copyM)
	}
}

func (v *View) magDetails(initial magBook) {
	v.sheet(460, func() {
		ui.Dynamic(func() {
			v.dirty.Get()
			v.syncLayoutAndPal()
			m := initial
			if v.magDetail != nil {
				m = *v.magDetail
			}
			p := v.pal
			ui.Column().Style(wide, s.Gap(18)).Children(func() {
				ui.Row().Style(wide, middle).Children(func() {
					kicker("书籍详情", p.Muted)
					ui.Spacer()
					v.iconButton("关闭", "x", v.Back)
				})
				ui.Row().Style(wide, middle, s.Gap(16)).Children(func() {
					v.magCover(m, 96, 140, 4, false, nil)
					ui.Column().Style(grow, s.Gap(6)).Children(func() {
						kicker(m.Badge+"  ·  "+m.Category, p.AccentInk)
						txt(m.Title, 22, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
						txt(m.Author, 13.5, p.Muted).Style(wide)
						metaParts := make([]string, 0, 3)
						if m.Score != "" && m.Score != m.Format {
							metaParts = append(metaParts, m.Score)
						}
						if m.Size != "" && m.Size != m.Format {
							metaParts = append(metaParts, m.Size)
						}
						if m.ISBN != "" {
							metaParts = append(metaParts, "ISBN "+m.ISBN)
						} else if m.Format != "" && v.hasDownloadableSource(m) {
							metaParts = append(metaParts, m.Format)
						}
						if len(metaParts) > 0 {
							txt(strings.Join(metaParts, "  ·  "), 12, p.Muted)
						}
					})
				})

				if len(m.ChartSources) > 0 {
					ui.Column().Style(wide, s.Gap(6)).Children(func() {
						kicker("上榜来源 · 权重融合", p.Muted)
						ui.Row().Style(wide, middle, s.Gap(6), s.Wrap(true)).Children(func() {
							for _, cs := range m.ChartSources {
								label := fmt.Sprintf("%s #%d · %.2gx", cs.SourceName, cs.Rank, cs.Weight)
								pillBadge(label, 11, 24, 9, p.Layer, p.Ink, s.BorderWidth(1), s.BorderColor(p.Line))
							}
						})
					})
				}

				if m.PullQuote != "" && m.PullQuote != m.Description {
					barCol := m.ambientColor().Alpha(.80)
					if p.Dark {
						barCol = m.accentColor().Alpha(.88)
					}
					ui.Row().Style(wide, s.Padding(6, 0), s.Gap(12), s.Align(s.Stretch)).Children(func() {
						ui.Box().Style(s.Width(2.5), s.Height(s.Fill), s.Radius(2), s.Background(barCol), s.NoShrink(true))
						ui.Text("“"+m.PullQuote+"”").Style(grow, s.Font(design.Serif), s.FontSize(14.5), s.TextColor(p.Ink), s.LineHeight(1.6))
					})
				}
				if m.Description != "" {
					ui.Text(m.Description).Style(wide, s.FontSize(13.5), s.TextColor(p.Muted), s.LineHeight(1.68))
				}

				dlRoutes := v.downloadableAlts(m)
				hasLocal := v.magRoutes != nil && v.magRoutesKey == magRouteKey(m) && v.magRoutes.Local != nil
				var authHints []model.RouteSourceHint
				if v.magRoutes != nil && v.magRoutesKey == magRouteKey(m) {
					authHints = v.magRoutes.AuthNeeded
				}

				if hasLocal {
					lb := *v.magRoutes.Local
					v.button("已在本地书库 · 开始阅读", "book-open", true, func() {
						v.magDetail = nil
						v.Open(lb, nil)
					})
				}

				if len(dlRoutes) >= 1 {
					sb := dlRoutes[0]
					busy := v.isAcquiring(sb.SourceID, sb.BookURL)
					label := "下载"
					if busy {
						label = "下载中…"
					}
					if !hasLocal {
						v.button(label, "download", true, func() {
							if !busy {
								v.acquireSourceBook(sb)
							}
						})
					}
					line(p)
					ui.Row().Style(wide, middle).Children(func() {
						kicker(fmt.Sprintf("可用书源 (%d)", len(dlRoutes)), p.Muted)
						ui.Spacer()
						if v.magRoutes == nil && !v.magRoutesLoading {
							v.compactButton("匹配更多线路", "compass", false, func() {
								v.loadBookRoutes(m)
							})
						}
					})
					ui.Column().Style(wide, s.Gap(8)).Children(func() {
						for _, alt := range dlRoutes {
							a := alt
							busy := v.isAcquiring(a.SourceID, a.BookURL)
							btnLabel := "下载"
							if busy {
								btnLabel = "下载中…"
							}
							metaParts := make([]string, 0, 3)
							if f := strings.ToUpper(strings.TrimSpace(a.Format)); f != "" {
								metaParts = append(metaParts, f)
							}
							if w := strings.TrimSpace(a.WordCount); w != "" {
								metaParts = append(metaParts, w)
							}
							if ch := strings.TrimSpace(a.LatestChapter); ch != "" {
								metaParts = append(metaParts, ch)
							}
							ui.Row().Style(
								wide, s.Padding(10, 12), s.Radius(10), middle, s.Gap(10),
								s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
							).Children(func() {
								ui.Column().Style(grow, s.Gap(2)).Children(func() {
									txt(sourceBookDisplayName(a), 13.5, p.Ink).Style(wide, s.FontWeight(s.Semibold))
									if len(metaParts) > 0 {
										txt(strings.Join(metaParts, "  ·  "), 11.5, p.Muted).Style(wide)
									}
								})
								v.compactButton(btnLabel, "download", true, func() {
									if !busy {
										v.acquireSourceBook(a)
									}
								})
							})
						}
					})
					if len(authHints) > 0 {
						ui.Column().Style(wide, s.Gap(8)).Children(func() {
							for _, hint := range authHints {
								if !hint.NeedsAuth {
									continue
								}
								h := hint
								ui.Row().Style(
									wide, s.Padding(8, 12), s.Radius(10), middle, s.Gap(10),
									s.Background(p.Layer.Alpha(.65)), s.BorderWidth(1), s.BorderColor(p.Line),
								).Children(func() {
									ui.Column().Style(grow, s.Gap(2)).Children(func() {
										txt(h.SourceName+" · 需登录解锁此线路", 12, p.Muted).Style(wide)
									})
									v.compactButton("前往登录", "arrow-right", false, func() {
										v.magDetail = nil
										v.OpenSettings(0)
									})
								})
							}
						})
					}
				} else {
					line(p)
					ui.Row().Style(wide, middle).Children(func() {
						kicker("可用线路", p.Muted)
						ui.Spacer()
						if !v.magRoutesLoading {
							v.compactButton("重新匹配", "sync", false, func() { v.loadBookRoutes(m) })
						}
					})
					if v.magRoutesLoading {
						txt("正在从已安装书源匹配可用线路…", 12.5, p.Muted)
					} else if len(authHints) > 0 {
						ui.Column().Style(wide, s.Gap(8)).Children(func() {
							for _, hint := range authHints {
								h := hint
								ui.Row().Style(
									wide, s.Padding(10, 12), s.Radius(10), middle, s.Gap(10),
									s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
								).Children(func() {
									ui.Column().Style(grow, s.Gap(2)).Children(func() {
										txt(h.SourceName, 13.5, p.Ink).Style(wide, s.FontWeight(s.Semibold))
										sub := "登录后即可在此获取此书的下载线路"
										if !h.NeedsAuth && h.Error != "" {
											sub = "该线路暂时不可用"
										}
										txt(sub, 11.5, p.Muted).Style(wide)
									})
									if h.NeedsAuth {
										v.compactButton("前往登录", "arrow-right", true, func() {
											v.magDetail = nil
											v.OpenSettings(0)
										})
									}
								})
							}
						})
					} else if v.magRoutes != nil && v.magRoutes.SearchableCount > 0 {
						txt(fmt.Sprintf("已搜索 %d 个书源线路，暂未匹配到此书的直接版本。", v.magRoutes.SearchableCount), 12.5, p.Muted).Style(wide)
					} else {
						ui.Column().Style(wide, s.Gap(10)).Children(func() {
							ui.Text("当前仅启用了排行榜发现源。安装或登录可下载书源插件（如 Z-Library、OPDS）后，点开任意榜单书籍都会自动匹配可用线路。").Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.55))
							v.button("前往设置配置书源线路", "plus", true, func() {
								v.magDetail = nil
								v.OpenSettings(0)
							})
						})
					}
				}
			})
		})
	})
}

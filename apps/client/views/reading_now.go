package views

import (
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
)

type homeCategoryDef struct {
	id, label, channel string
}

var publishCategories = []homeCategoryDef{
	{"文学", "文学", "publish"},
	{"小说", "小说", "publish"},
	{"科幻", "科幻", "publish"},
	{"悬疑", "悬疑", "publish"},
	{"历史", "历史", "publish"},
	{"社科", "社科", "publish"},
	{"哲学", "哲学", "publish"},
	{"技术", "技术", "publish"},
	{"设计", "设计", "publish"},
}

var webnovelCategories = []homeCategoryDef{
	{"玄幻", "玄幻", "webnovel"},
	{"仙侠", "仙侠", "webnovel"},
	{"都市", "都市", "webnovel"},
	{"轻小说", "轻小说", "webnovel"},
}

func (m magBook) channelName() string {
	if m.Channel != "" {
		return m.Channel
	}
	for _, c := range webnovelCategories {
		if m.Category == c.id {
			return "webnovel"
		}
	}
	return "publish"
}

func (v *View) selectHomeCategory(cat, channel string) {
	v.homeCategory = cat
	v.activeNativeCat = ""
	if channel != "" {
		v.homeChannel = channel
	}
	v.heroIndex = 0
	v.featuredPage = 0
	v.categoryPickerOpen = false
	if cat != "" && v.zlibLoggedIn {
		v.loadZLibraryCategory(cat, 1)
	}
	if v.shouldLoadHomeAggregate() {
		v.loadHomeAggregate(false)
	}
	if v.multiSourceActive() {
		v.loadRankChart(false)
	}
	if v.activeSourceID != "" {
		v.loadActiveSourceFeed(false)
	}
	v.changed()
}

func (v *View) selectHomeChannel(ch string) {
	v.homeChannel = ch
	if ch != "" && v.homeCategory != "" {
		// Clear category if it belongs to a different channel.
		catCh := "publish"
		for _, c := range webnovelCategories {
			if c.id == v.homeCategory {
				catCh = "webnovel"
				break
			}
		}
		if catCh != ch {
			v.homeCategory = ""
		}
	}
	if ch == "" {
		v.homeCategory = ""
		v.activeSourceID = ""
		v.activeNativeCat = ""
		v.sourceFeedBooks = nil
		v.sourceFeedKey = ""
	}
	v.heroIndex = 0
	v.featuredPage = 0
	v.categoryPickerOpen = false
	if v.shouldLoadHomeAggregate() {
		v.loadHomeAggregate(false)
	}
	if v.multiSourceActive() {
		v.loadRankChart(false)
	}
	v.changed()
}

func nativeCategoriesForSource(src model.HomeSourceInfo) []model.SourceCategory {
	var out []model.SourceCategory
	for _, c := range src.Categories {
		if strings.EqualFold(c.Kind, "chart") {
			continue
		}
		if strings.TrimSpace(c.Name) == "" {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (v *View) selectHomeSource(sourceID string) {
	if sourceID == "" || v.activeSourceID == sourceID {
		v.activeSourceID = ""
		v.activeNativeCat = ""
		v.sourceFeedBooks = nil
		v.sourceFeedKey = ""
		v.heroIndex = 0
		v.featuredPage = 0
		v.categoryPickerOpen = false
		v.changed()
		return
	}
	v.activeSourceID = sourceID
	v.activeNativeCat = ""
	v.sourceFeedBooks = nil
	v.sourceFeedKey = ""
	v.heroIndex = 0
	v.featuredPage = 0
	if src, ok := v.findVisibleHomeSource(sourceID); !ok || len(nativeCategoriesForSource(src)) == 0 {
		v.categoryPickerOpen = false
	}
	v.loadActiveSourceFeed(false)
	v.changed()
}

func (v *View) selectNativeCategory(sourceID, nativeURL string) {
	v.activeSourceID = sourceID
	v.activeNativeCat = nativeURL
	v.sourceFeedBooks = nil
	v.sourceFeedKey = ""
	v.heroIndex = 0
	v.featuredPage = 0
	v.categoryPickerOpen = false
	v.loadActiveSourceFeed(false)
	v.changed()
}

func (v *View) syncRankTabFromChartID(chartID string) {
	switch strings.ToLower(strings.TrimSpace(chartID)) {
	case "popular", "trending":
		v.rankTab = 0
	case "recommended":
		v.rankTab = 1
	case "newest":
		v.rankTab = 2
	case "rating":
		v.rankTab = 3
	default:
		v.rankTab = 0
	}
}

func (v *View) selectRankSource(sourceID string) {
	if sourceID == "" || sourceID == unifiedRankSourceID {
		v.rankSourceID = unifiedRankSourceID
		if v.rankChartID != "popular" && v.rankChartID != "recommended" && v.rankChartID != "newest" && v.rankChartID != "rating" {
			v.rankChartID = "popular"
		}
	} else {
		v.rankSourceID = sourceID
		if src, ok := v.findVisibleHomeSource(sourceID); ok && len(src.Charts) > 0 {
			v.rankChartID = src.Charts[0].ID
		} else {
			v.rankChartID = ""
		}
	}
	v.syncRankTabFromChartID(v.rankChartID)
	v.loadRankChart(false)
	v.changed()
}

func (v *View) selectRankChart(chartID string) {
	v.rankChartID = chartID
	v.syncRankTabFromChartID(chartID)
	v.loadRankChart(false)
	v.changed()
}

func (v *View) magForSwimlaneBook(sb model.SourceBook, idx int) magBook {
	for _, mb := range v.homeAgg.Merged {
		if mb.Primary.SourceID == sb.SourceID && mb.Primary.BookURL == sb.BookURL {
			return mergedToMag(mb, idx)
		}
		for _, alt := range mb.Sources {
			if alt.SourceID == sb.SourceID && alt.BookURL == sb.BookURL {
				return mergedToMag(mb, idx)
			}
		}
	}
	return sourceToMag(sb, idx)
}

func (v *View) sortedLocalBooks() []model.Book {
	books := slices.Clone(v.Books)
	slices.SortStableFunc(books, func(a, b model.Book) int {
		rank := func(x model.Book) int64 {
			if x.Status == model.BookStatusFinished {
				return -1
			}
			if x.Progress != nil {
				return x.Progress.UpdatedAt
			}
			return 0
		}
		if rb, ra := rank(b), rank(a); rb != ra {
			if rb > ra {
				return 1
			}
			return -1
		}
		return 0
	})
	return books
}

func (v *View) buildHomeLists() (hero, spread, table, stream, ranked []magBook) {
	localRaw := v.sortedLocalBooks()
	localMag := make([]magBook, 0, len(localRaw))
	for _, b := range localRaw {
		localMag = append(localMag, localToMag(b, v.Collections))
	}

	var remoteRec, remotePop, remoteCat []magBook
	for i, sb := range v.zlibRec {
		remoteRec = append(remoteRec, sourceToMag(sb, i))
	}
	for i, sb := range v.zlibPop {
		remotePop = append(remotePop, sourceToMag(sb, i+2))
	}
	if v.homeCategory != "" && v.zlibCatKey == v.homeCategory {
		for i, sb := range v.zlibCatBooks {
			remoteCat = append(remoteCat, sourceToMag(sb, i+1))
		}
	}

	var aggMag []magBook
	for i, mb := range v.homeAgg.Merged {
		aggMag = append(aggMag, mergedToMag(mb, i))
	}

	var activeSourceMag []magBook
	if v.activeSourceID != "" {
		if len(v.sourceFeedBooks) > 0 {
			for i, sb := range v.sourceFeedBooks {
				activeSourceMag = append(activeSourceMag, v.magForSwimlaneBook(sb, i))
			}
		} else {
			for _, lane := range v.homeAgg.Swimlanes {
				if lane.SourceID == v.activeSourceID {
					for i, sb := range lane.Books {
						activeSourceMag = append(activeSourceMag, v.magForSwimlaneBook(sb, i))
					}
					break
				}
			}
			if len(activeSourceMag) == 0 && v.activeSourceID == zlibraryPluginID && len(remoteRec) > 0 {
				activeSourceMag = remoteRec
			}
		}
	}

	var external []magBook
	switch {
	case v.activeSourceID != "" && len(activeSourceMag) > 0:
		external = activeSourceMag
	case len(aggMag) > 0:
		external = aggMag
	case len(remoteRec) > 0:
		external = remoteRec
	}

	aggCategoryMatched := v.homeCategory != "" && v.homeAgg.Category == v.homeCategory && len(aggMag) > 0

	matchFilter := func(m magBook) bool {
		if v.homeChannel != "" && m.channelName() != v.homeChannel {
			return false
		}
		if v.homeCategory == "" {
			return true
		}
		if strings.Contains(m.Category, v.homeCategory) {
			return true
		}
		if v.homeCategory == "文学" && (m.Category == "古典散文" || m.Category == "古典文学") {
			return true
		}
		return false
	}

	switch {
	case v.activeSourceID != "" && len(activeSourceMag) > 0:
		hero = append(hero, activeSourceMag...)
	case v.homeChannel != "" || v.homeCategory != "":
		if aggCategoryMatched {
			hero = append(hero, aggMag...)
		} else if len(remoteCat) > 0 {
			hero = append(hero, remoteCat...)
		} else {
			for _, item := range external {
				if matchFilter(item) {
					hero = append(hero, item)
				}
			}
		}
	case v.homeSource == "local":
		hero = append(hero, localMag...)
	case v.homeSource == "zlib":
		hero = append(hero, remoteRec...)
	default:
		hero = append(hero, localMag...)
		for _, item := range external {
			if len(hero) >= 5 {
				break
			}
			hero = append(hero, item)
		}
	}
	if len(hero) == 0 {
		hero = append(hero, external...)
	}
	if len(hero) > 5 {
		hero = hero[:5]
	}

	var pool []magBook
	skipFilter := false
	switch {
	case v.activeSourceID != "" && len(activeSourceMag) > 0:
		pool = activeSourceMag
		skipFilter = v.activeNativeCat != ""
	case v.homeSource == "local":
		pool = localMag
	case v.homeSource == "zlib":
		if len(remoteCat) > 0 {
			pool = remoteCat
			skipFilter = true
		} else {
			pool = remoteRec
		}
	default:
		if aggCategoryMatched {
			pool = append(pool, aggMag...)
			skipFilter = true
		} else if len(remoteCat) > 0 && !v.multiSourceActive() {
			pool = append(pool, remoteCat...)
			skipFilter = true
		} else {
			pool = append(pool, external...)
		}
	}

	var filtered []magBook
	for _, m := range pool {
		if skipFilter || matchFilter(m) {
			filtered = append(filtered, m)
		}
	}
	if len(filtered) == 0 {
		filtered = pool
	}

	spread = filtered[:min(12, len(filtered))]
	if len(filtered) > 3 {
		table = filtered[3:min(8, len(filtered))]
		stream = append(stream, filtered[3:]...)
	} else {
		table = filtered
		stream = filtered
	}

	// Ranking always shows public catalog / source charts (never local books),
	// synced with the active channel/category and active chart source.
	var rankPool []magBook
	chartLive := false
	switch {
	case v.isUnifiedRankMode() && len(v.rankUnifiedBooks) > 0:
		chartLive = true
		for i, mb := range v.rankUnifiedBooks {
			rankPool = append(rankPool, mergedToMag(mb, i))
		}
	case len(v.rankChartBooks) > 0:
		chartLive = true
		for i, sb := range v.rankChartBooks {
			rankPool = append(rankPool, v.magForSwimlaneBook(sb, i))
		}
	case v.multiSourceActive():
		if !v.isUnifiedRankMode() {
			if src, ok := v.activeRankSource(); ok {
				for _, lane := range v.homeAgg.Swimlanes {
					if lane.SourceID == src.ID && len(lane.Books) > 0 {
						for i, sb := range lane.Books {
							rankPool = append(rankPool, v.magForSwimlaneBook(sb, i))
						}
						break
					}
				}
			}
		}
		if len(rankPool) == 0 && len(aggMag) > 0 {
			for _, m := range aggMag {
				if matchFilter(m) {
					rankPool = append(rankPool, m)
				}
			}
			if len(rankPool) == 0 {
				rankPool = append(rankPool, aggMag...)
			}
		}
	case len(remoteCat) > 0:
		rankPool = append(rankPool, remoteCat...)
	case len(remotePop) > 0:
		src := remotePop
		if v.rankTab == 1 && len(remoteRec) > 0 {
			src = remoteRec
		}
		for _, m := range src {
			if matchFilter(m) {
				rankPool = append(rankPool, m)
			}
		}
		if len(rankPool) == 0 && v.homeChannel == "" && v.homeCategory == "" {
			rankPool = append(rankPool, src...)
		}
	case len(remoteRec) > 0:
		for _, m := range remoteRec {
			if matchFilter(m) {
				rankPool = append(rankPool, m)
			}
		}
		if len(rankPool) == 0 && v.homeChannel == "" && v.homeCategory == "" {
			rankPool = append(rankPool, remoteRec...)
		}
	case len(aggMag) > 0:
		for _, m := range aggMag {
			if matchFilter(m) {
				rankPool = append(rankPool, m)
			}
		}
		if len(rankPool) == 0 && v.homeChannel == "" && v.homeCategory == "" {
			rankPool = append(rankPool, aggMag...)
		}
	}

	ranked = slices.Clone(rankPool)
	if !chartLive {
		padYear := func(y string) string {
			if len(y) >= 4 {
				return y
			}
			return strings.Repeat("0", 4-len(y)) + y
		}
		parseRating := func(sc string) float64 {
			var val float64
			_, _ = fmt.Sscanf(strings.TrimSpace(sc), "%f", &val)
			return val
		}
		switch v.rankTab {
		case 1: // 推荐: interleave / prioritize recommended badges & diverse picks
			slices.SortStableFunc(ranked, func(a, b magBook) int {
				pri := func(x magBook) int {
					switch x.Badge {
					case "推荐":
						return 3
					case "热门", "畅销":
						return 2
					default:
						return 1
					}
				}
				if pb, pa := pri(b), pri(a); pb != pa {
					return pb - pa
				}
				return 0
			})
		case 2: // 新书: newest publication year first
			slices.SortStableFunc(ranked, func(a, b magBook) int {
				return strings.Compare(padYear(b.Year), padYear(a.Year))
			})
		case 3: // 口碑: highest rating score first
			slices.SortStableFunc(ranked, func(a, b magBook) int {
				rb, ra := parseRating(b.Score), parseRating(a.Score)
				switch {
				case rb > ra:
					return 1
				case rb < ra:
					return -1
				default:
					return 0
				}
			})
		}
	}
	return
}

func (v *View) magPrimaryCTA(m magBook) (label, ic string, fn func()) {
	fn = func() { v.openMagBook(m) }
	label = "阅读"
	ic = "book-open"
	if m.Local != nil {
		b := *m.Local
		fn = func() { v.Open(b, nil) }
		if b.Progress != nil {
			label = "继续阅读"
		} else {
			label = "开始阅读"
		}
	} else if m.isRemote() {
		if dl := v.downloadableAlts(m); len(dl) > 0 {
			sb := dl[0]
			fn = func() { v.acquireSourceBook(sb) }
			ic = "download"
			if v.isAcquiring(sb.SourceID, sb.BookURL) {
				label = "下载中…"
			} else {
				label = "下载"
			}
		} else {
			label = "查找线路"
			ic = "compass"
			fn = func() { v.openMagBook(m) }
		}
	}
	return
}

// homeQuote represents a standalone literary excerpt shown in the independent
// "书摘" block on Home (never coupled to the left showcase book).
type homeQuote struct {
	BookTitle  string
	Author     string
	Quote      string
	Note       string
	AmbientHex string
	AccentHex  string
	Book       *magBook
	Annotation *model.Annotation
}

// buildHomeShowcase builds four strictly independent pools for the one-screen Home:
//   - hero: left portrait showcase books (controlled solely by heroIndex)
//   - quotes: standalone literary excerpts (controlled solely by quoteIndex)
//   - featured: fixed curated picks (controlled solely by featuredPage)
//   - reading: fixed horizontal-scroll shelf (controlled solely by readingScroll)
//
// Interacting with any block never mutates the membership or order of any other block.
func (v *View) buildHomeShowcase() (hero []magBook, quotes []homeQuote, featured, reading []magBook) {
	localRaw := v.sortedLocalBooks()
	for _, b := range localRaw {
		hero = append(hero, localToMag(b, v.Collections))
	}

	var external []magBook
	for i, mb := range v.homeAgg.Merged {
		external = append(external, mergedToMag(mb, i))
	}
	if len(external) == 0 {
		for i, sb := range v.zlibRec {
			external = append(external, sourceToMag(sb, i))
		}
	}

	for _, item := range external {
		if len(hero) >= 5 {
			break
		}
		hero = append(hero, item)
	}
	if len(hero) == 0 {
		hero = append(hero, external...)
	}
	if len(hero) > 5 {
		hero = hero[:5]
	}

	// Independent "书摘" pool: user's saved notes first, then real excerpts from connected sources.
	for i := range v.Notes {
		n := v.Notes[i]
		if strings.TrimSpace(n.SelectedText) == "" {
			continue
		}
		noteCopy := n
		quotes = append(quotes, homeQuote{
			BookTitle:  n.BookTitle,
			Quote:      strings.TrimSpace(n.SelectedText),
			Note:       strings.TrimSpace(n.NoteMarkdown),
			AmbientHex: "#31537A",
			AccentHex:  "#58B2FF",
			Annotation: &noteCopy,
		})
	}
	for i := range external {
		m := external[i]
		excerpt := strings.TrimSpace(m.PullQuote)
		if excerpt == "" {
			excerpt = strings.TrimSpace(m.Description)
		}
		if excerpt == "" {
			continue
		}
		bookCopy := m
		quotes = append(quotes, homeQuote{
			BookTitle:  m.Title,
			Author:     m.Author,
			Quote:      excerpt,
			Note:       m.EditorNote,
			AmbientHex: m.AmbientHex,
			AccentHex:  m.AccentHex,
			Book:       &bookCopy,
		})
		if len(quotes) >= 10 {
			break
		}
	}

	// Independent "精选推荐" fixed pool (first 12 picks from real external sources, paginated 4 per page).
	featured = append(featured, external[:min(12, len(external))]...)

	// Independent "大家在读" fixed pool (up to 12 trending picks from real external sources,
	// preferring items disjoint from featured).
	featuredSet := map[string]bool{}
	for _, m := range featured {
		featuredSet[m.Title] = true
	}
	seenReading := map[string]bool{}
	appendReading := func(list []magBook, disjointOnly bool) {
		for _, m := range list {
			if len(reading) >= 12 {
				return
			}
			if disjointOnly && featuredSet[m.Title] {
				continue
			}
			if !seenReading[m.Title] {
				seenReading[m.Title] = true
				reading = append(reading, m)
			}
		}
	}
	var popMag []magBook
	for i, sb := range v.zlibPop {
		popMag = append(popMag, sourceToMag(sb, i+2))
	}
	appendReading(popMag, true)
	appendReading(external, true)
	if len(reading) == 0 {
		if len(popMag) > 0 {
			appendReading(popMag, false)
		} else if len(external) > 4 {
			appendReading(external[4:], false)
		} else {
			appendReading(external, false)
		}
	}
	return
}

func (v *View) setHeroIndex(idx int) {
	v.heroIndex = idx
	if v.narrow {
		v.changed()
		return
	}
	if v.heroSig != nil {
		v.heroSig.Set(v.heroSig.Peek() + 1)
	}
}

func (v *View) setQuoteIndex(idx int) {
	v.quoteIndex = idx
	if v.quoteSig != nil {
		v.quoteSig.Set(v.quoteSig.Peek() + 1)
	}
}

func (v *View) setFeaturedPage(pg int) {
	v.featuredPage = pg
	if v.narrow {
		v.changed()
		return
	}
	if v.featuredSig != nil {
		v.featuredSig.Set(v.featuredSig.Peek() + 1)
	}
}

// home renders the serene, strictly one-screen macOS Home made of 4 completely
// independent reactive blocks:
//  1. Left Portrait Book Showcase (heroIndex / heroSig + Oklab atmospheric crossfade)
//  2. Top-right Quote Excerpt (quoteIndex / quoteSig + soft text crossfade)
//  3. Mid-right Paginated Featured Picks (featuredPage / featuredSig)
//  4. Bottom-right Horizontally Scrollable Reading Shelf (readingScroll)
func (v *View) home() {
	p := v.pal
	hero, quotes, featuredPool, readingPool := v.buildHomeShowcase()

	if len(hero) == 0 {
		hasSource := len(v.Plugins) > 0 || len(v.Sources) > 0
		title := "书库为空"
		sub := "拖入 EPUB / TXT / PDF 本地文件，或在设置中安装书源插件。"
		secLabel := "安装书源插件"
		if hasSource {
			sub = "拖入本地电子书开始阅读，或在设置中登录已安装的书源插件。"
			secLabel = "前往书源设置"
		}
		ui.Column().Style(
			wide, grow, middle, s.Justify(s.Center),
			s.Background(p.Base),
		).Children(func() {
			v.emptyState(wireHome, 180, 118, title, sub, func() {
				v.button("导入图书", "plus", true, v.Pick)
				v.button(secLabel, "", false, func() { v.OpenSettings(0) })
			})
		})
		return
	}

	total := len(hero)
	clampIdx := func(i, n int) int {
		if n <= 0 {
			return 0
		}
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}

	initHeroIdx := clampIdx(v.heroIndex, total)
	if v.narrow {
		v.homeNarrow(hero, initHeroIdx, featuredPool, readingPool, nil)
		return
	}

	// Align left tower width and cover width so kicker, cover left edge, title & CTAs
	// share one razor-straight optical left margin.
	towerW := float32(396)
	towerPadX := float32(44)
	covW := float32(308)
	covH := float32(448)
	if v.contentW < 1140 {
		towerW = 324
		towerPadX = 34
		covW = 256
		covH = 374
	}

	// Initialize Oklab atmospheric color tracks from the current showcase book (without subscribing renderMain).
	initAmb := hero[initHeroIdx].ambientColor()
	initAcc := hero[initHeroIdx].accentColor()
	if v.heroAmbAnim == nil {
		v.heroAmbAnim = ui.NewAnimatedColor(initAmb, washAnim)
		v.heroAccAnim = ui.NewAnimatedColor(initAcc, washAnim)
	} else {
		v.heroAmbAnim.Set(initAmb)
		v.heroAccAnim.Set(initAcc)
	}

	heroIdxNow := func() int {
		if v.heroSig != nil {
			v.heroSig.Get()
		}
		return clampIdx(v.heroIndex, total)
	}

	quoteTotal := len(quotes)
	quoteIdxNow := func() int {
		if v.quoteSig != nil {
			v.quoteSig.Get()
		}
		return clampIdx(v.quoteIndex, quoteTotal)
	}

	const gridPageSize = 4
	gridPages := max(1, (len(featuredPool)+gridPageSize-1)/gridPageSize)
	gridPageNow := func() int {
		if v.featuredSig != nil {
			v.featuredSig.Get()
		}
		return clampIdx(v.featuredPage, gridPages)
	}

	scrollStep := float32(390)
	scrollAnim := ui.Animation{Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0}}

	renderOneScreen := func() {
		ui.Row().Style(wide, grow, s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			// BLOCK 1: LEFT FULL-HEIGHT PORTRAIT BOOK SHOWCASE (高 >> 宽)
			tower := ui.Column().Style(
				s.Width(towerW), s.Height(s.Fill), s.NoShrink(true),
				s.Padding(22, towerPadX, 24, towerPadX), s.Justify(s.SpaceBetween), s.Gap(10),
			)
			ui.Watch(v.heroAmbAnim.Get, func(_, _ s.Color) { tower.Repaint() })
			ui.Watch(v.heroAccAnim.Get, func(_, _ s.Color) { tower.Repaint() })
			tower.Draw(func(pa *ui.Painter, r ui.Rect) {
				v.drawBookTowerWash(pa, r, v.heroAmbAnim.Peek(), v.heroAccAnim.Peek())
			}).Children(func() {
				// Top kicker + rolling numeric counter (flush with giant cover edges)
				ui.Row().Style(wide, middle).Children(func() {
					ui.Dynamic(func() {
						featured := hero[heroIdxNow()]
						heroBadgeBg, heroBadgeFg := v.magPillColors(featured)
						pillBadge(featured.Category+" · "+featured.Badge, 11, 23, 10, heroBadgeBg, heroBadgeFg)
					})
					ui.Spacer()
					if total > 1 {
						ui.Text(func() string {
							return fmt.Sprintf("%02d / %02d", heroIdxNow()+1, total)
						}).Style(
							s.Font(design.Roman), s.FontSize(11.5), s.TextColor(p.Subtle), s.SingleLine(true),
						).ContentTransition(numericRoll)
					}
				})

				// Monumental portrait hardcover + gliding dot pager
				ui.Dynamic(func() {
					idx := heroIdxNow()
					featured := hero[idx]
					_, _, ctaFn := v.magPrimaryCTA(featured)
					v.heroAmbAnim.Set(featured.ambientColor())
					v.heroAccAnim.Set(featured.accentColor())
					ui.Column().Style(wide, middle, s.Gap(13)).Children(func() {
						v.magCover(featured, covW, covH, 9, true, ctaFn)
						if total > 1 {
							v.heroCarouselPager(total, idx)
						}
					})
				})

				// Exhibition book placard (fixed synopsis height keeps CTA row rock-steady across slides)
				ui.Dynamic(func() {
					featured := hero[heroIdxNow()]
					ctaLabel, ctaIcon, ctaFn := v.magPrimaryCTA(featured)
					ui.Column().Style(wide, s.Gap(6)).Children(func() {
						action(featured.Title, ctaFn).Style(wide, s.Justify(s.Start)).Children(func() {
							ui.Text(featured.Title).Style(
								wide, s.Font(design.Serif), s.FontSize(29), s.FontWeight(s.Semibold),
								s.TextColor(p.Ink), s.LineHeight(1.16), s.MaxLines(1),
							)
						})
						meta := featured.Author
						if featured.ReadTime != "" {
							meta += "  ·  " + featured.ReadTime
						}
						if featured.Score != "" {
							meta += "  ·  " + featured.Score
						}
						txt(meta, 12.5, p.Muted).Style(wide)
						ui.Box().Style(wide, s.Height(62), s.Overflow(s.Clip)).Children(func() {
							if featured.Description != "" {
								ui.Text(featured.Description).Style(
									wide, s.FontSize(12.5), s.TextColor(p.Muted),
									s.LineHeight(1.62), s.MaxLines(3),
								)
							}
						})
						gap(4)
						ui.Row().Style(wide, middle, s.Gap(10)).Children(func() {
							v.button(ctaLabel, ctaIcon, true, ctaFn)
							v.button("详情", "", false, func() { v.openMagBook(featured) })
						})
					})
				})
			})

			// Crisp 1px vertical hairline separating Left Showcase from Right Independent Blocks
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Line), s.NoShrink(true))

			// RIGHT COLUMN: 3 INDEPENDENT HORIZONTAL BLOCKS (书摘 / 精选推荐 / 大家在读)
			ui.Column().Style(
				grow, s.Height(s.Fill), s.MinWidth(0),
				s.Padding(22, 34, 20, 34), s.Justify(s.SpaceBetween), s.Gap(14),
			).Children(func() {
				// BLOCK 2: INDEPENDENT "书摘" EXCERPT BLOCK (fixed height + soft crossfade + rolling counter)
				if quoteTotal > 0 {
					quoteColorFor := func(q homeQuote) s.Color {
						barCol := p.AccentInk.Alpha(.82)
						if col, err := s.ParseHex(q.AmbientHex); err == nil {
							barCol = col.Alpha(.82)
						}
						if p.Dark {
							if col, err := s.ParseHex(q.AccentHex); err == nil {
								barCol = col.Alpha(.88)
							}
						}
						return barCol
					}
					openCurrentQuote := func() {
						q := quotes[clampIdx(v.quoteIndex, quoteTotal)]
						if q.Annotation != nil {
							if b, ok := v.find(q.Annotation.BookID); ok {
								v.Open(b, &q.Annotation.Locator)
								return
							}
						}
						if q.Book != nil {
							v.openMagBook(*q.Book)
						}
					}

					ui.Column().Style(wide, s.Gap(8)).Children(func() {
						ui.Row().Style(wide, middle, s.Gap(10)).Children(func() {
							txt("书摘", 16, p.Ink).Style(s.FontWeight(s.Semibold))
							ui.Text(func() string {
								q := quotes[quoteIdxNow()]
								if q.Author != "" {
									return "·  " + q.BookTitle + " · " + q.Author
								}
								return "·  " + q.BookTitle
							}).Style(grow, s.FontSize(12), s.TextColor(p.Muted), s.SingleLine(true)).ContentTransition(softCrossfade)
							if quoteTotal > 1 {
								ui.Row().Style(middle, s.Gap(4)).Children(func() {
									v.iconButton("上一条书摘", "chevron-left", func() {
										cur := clampIdx(v.quoteIndex, quoteTotal)
										v.setQuoteIndex((cur - 1 + quoteTotal) % quoteTotal)
									})
									ui.Text(func() string {
										return fmt.Sprintf("%d / %d", quoteIdxNow()+1, quoteTotal)
									}).Style(
										s.Font(design.Roman), s.FontSize(11.5), s.TextColor(p.Subtle), s.SingleLine(true),
									).ContentTransition(numericRoll)
									v.iconButton("下一条书摘", "chevron-right", func() {
										cur := clampIdx(v.quoteIndex, quoteTotal)
										v.setQuoteIndex((cur + 1) % quoteTotal)
									})
								})
							}
						})
						ui.Row().Style(
							wide, s.Height(68), s.Gap(14), s.Padding(6, 8, 6, 0), s.Radius(8), middle,
							s.Cursor(s.CursorPointer), s.Hover(s.Background(p.Layer.Alpha(.55))), microTr,
						).OnClick(openCurrentQuote).Children(func() {
							ui.Box().Style(
								s.Width(3), s.Height(52), s.Radius(2), s.NoShrink(true),
								s.Dynamic(func() s.Attr {
									return s.Background(quoteColorFor(quotes[quoteIdxNow()]))
								}),
								ui.Animate(&ui.Transition{Animation: washAnim, Colors: true}),
							)
							ui.Column().Style(grow, s.MinWidth(0), s.Justify(s.Center), s.Gap(4)).Children(func() {
								ui.Text(func() string {
									return "“" + quotes[quoteIdxNow()].Quote + "”"
								}).Style(
									wide, s.Font(design.Serif), s.FontSize(17),
									s.TextColor(p.Ink), s.LineHeight(1.48), s.MaxLines(2),
								).ContentTransition(softCrossfade)
								ui.Text(func() string {
									q := quotes[quoteIdxNow()]
									if q.Note != "" && q.Note != q.Quote {
										return q.Note
									}
									return ""
								}).Style(
									wide, s.FontSize(12), s.TextColor(p.Muted), s.LineHeight(1.42), s.MaxLines(1),
								).ContentTransition(softCrossfade)
							})
						})
					})
					line(p)
				} else {
					ui.Column().Style(wide, s.Gap(8)).Children(func() {
						txt("书摘", 16, p.Ink).Style(s.FontWeight(s.Semibold))
						ui.Row().Style(wide, s.Height(68), s.Gap(14), middle).Children(func() {
							ui.Box().Style(s.Width(3), s.Height(40), s.Radius(2), s.Background(p.LineStrong), s.NoShrink(true))
							txt("暂无书摘 · 在阅读中划线或写下想法后会自动呈现于此。", 13, p.Subtle)
						})
					})
					line(p)
				}

				// BLOCK 3: INDEPENDENT PAGINATED "精选推荐" (2×2 + rolling counter)
				if len(featuredPool) > 0 {
					ui.Column().Style(wide, s.Gap(12)).Children(func() {
						ui.Row().Style(wide, middle).Children(func() {
							txt("精选推荐", 16, p.Ink).Style(s.FontWeight(s.Semibold))
							ui.Spacer()
							if gridPages > 1 {
								ui.Row().Style(middle, s.Gap(4)).Children(func() {
									v.iconButton("上一组推荐", "chevron-left", func() {
										cur := clampIdx(v.featuredPage, gridPages)
										v.setFeaturedPage((cur - 1 + gridPages) % gridPages)
									})
									ui.Text(func() string {
										return fmt.Sprintf("%d / %d", gridPageNow()+1, gridPages)
									}).Style(
										s.Font(design.Roman), s.FontSize(11.5), s.TextColor(p.Subtle), s.SingleLine(true),
									).ContentTransition(numericRoll)
									v.iconButton("下一组推荐", "chevron-right", func() {
										cur := clampIdx(v.featuredPage, gridPages)
										v.setFeaturedPage((cur + 1) % gridPages)
									})
								})
							}
						})

						ui.Dynamic(func() {
							page := gridPageNow()
							gridStart := page * gridPageSize
							visibleGrid := featuredPool[gridStart:min(len(featuredPool), gridStart+gridPageSize)]
							ui.Column().Style(wide, s.Gap(12)).Children(func() {
								for row := 0; row < len(visibleGrid); row += 2 {
									if row > 0 {
										line(p)
									}
									left := visibleGrid[row]
									hasRight := row+1 < len(visibleGrid)
									var right magBook
									if hasRight {
										right = visibleGrid[row+1]
									}
									ui.Row().Style(wide, s.Gap(26), s.Align(s.Start)).Children(func() {
										cell := func(m magBook) {
											tagBg, tagFg := v.magPillColors(m)
											ui.Row().Style(
												grow, s.Padding(6, 6, 6, 0), s.Radius(10), s.Gap(15), s.Align(s.Start),
												s.Cursor(s.CursorPointer),
												s.Hover(s.Background(p.Layer.Alpha(.72))), microTr,
											).OnClick(func() { v.openMagBook(m) }).Children(func() {
												v.magCover(m, 78, 114, 5, true, nil)
												ui.Column().Style(grow, s.MinWidth(0), s.Gap(5)).Children(func() {
													ui.Row().Style(middle, s.Gap(8)).Children(func() {
														pillBadge(m.Category, 10.5, 20, 8, tagBg, tagFg)
														txt(m.Score, 11, p.Subtle).Style(s.Font(design.Roman), s.FontWeight(s.Medium))
													})
													ui.Text(m.Title).Style(
														wide, s.Font(design.Serif), s.FontSize(16.5), s.FontWeight(s.Semibold),
														s.TextColor(p.Ink), s.LineHeight(1.26), s.MaxLines(1),
													)
													txt(m.Author+" · "+m.ReadTime, 11.5, p.Muted).Style(wide)
													if m.Description != "" {
														ui.Text(m.Description).Style(
															wide, s.FontSize(12.5), s.TextColor(p.Subtle),
															s.LineHeight(1.56), s.MaxLines(2),
														)
													}
												})
											})
										}
										cell(left)
										if hasRight {
											cell(right)
										} else {
											ui.Box().Style(grow)
										}
									})
								}
							})
						})
					})
				}

				// BLOCK 4: INDEPENDENT HORIZONTALLY SCROLLABLE "大家在读" SHELF
				if len(readingPool) > 0 {
					line(p)
					ui.Column().Style(wide, s.Gap(12)).Children(func() {
						ui.Row().Style(wide, middle, s.Gap(6)).Children(func() {
							txt("大家在读", 16, p.Ink).Style(s.FontWeight(s.Semibold))
							ui.Spacer()
							v.iconButton("向左滑动大家在读", "chevron-left", func() {
								if v.readingScroll != nil {
									target := max(float32(0), v.readingScroll.X()-scrollStep)
									v.readingScroll.ScrollTo(target, 0, scrollAnim)
								}
							})
							v.iconButton("向右滑动大家在读", "chevron-right", func() {
								if v.readingScroll != nil {
									target := min(v.readingScroll.MaxX(), v.readingScroll.X()+scrollStep)
									v.readingScroll.ScrollTo(target, 0, scrollAnim)
								}
							})
							action("前往书库", func() { v.Navigate(Store) }).Style(
								s.Height(26), s.PaddingX(10), s.Radius(13), middle, s.Gap(4),
								s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
							).Children(func() {
								txt("逛书库", 11.5, p.Muted).Style(s.FontWeight(s.Medium))
								v.icon("arrow-right", 12, p.Muted)
							})
						})

						shelfCovW := float32(114)
						shelfCovH := float32(166)
						if v.contentW < 1140 {
							shelfCovW = 100
							shelfCovH = 146
						}
						// Stack horizontal scroll track with a whisper-soft right-edge fade mask
						ui.Box().Style(wide).Children(func() {
							ui.Row().Style(
								wide, s.Overflow(s.ScrollX), s.Gap(22), s.Padding(4, 36, 4, 0), s.Align(s.Start),
							).ScrollbarAxes(false, false).TrackScroll(v.readingScroll).Children(func() {
								for _, item := range readingPool {
									m := item
									ui.Column().Style(
										s.Width(shelfCovW), s.NoShrink(true), s.Gap(8), s.Cursor(s.CursorPointer),
									).OnClick(func() { v.openMagBook(m) }).Children(func() {
										v.magCover(m, shelfCovW, shelfCovH, 6, true, func() { v.openMagBook(m) })
										ui.Column().Style(wide, s.Gap(2)).Children(func() {
											txt(m.Title, 13.5, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
											txt(m.Author, 11.5, p.Muted).Style(wide)
										})
									})
								}
							})
							// Subtle non-interactive right-edge fade signaling horizontal scrollability
							ui.Box().IgnoreInput(true).Style(
								s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(42),
							).Draw(func(pa *ui.Painter, r ui.Rect) {
								pa.FillGradient(r, ui.LinearGradient{
									From:  p.Base.Alpha(0),
									To:    p.Base.Alpha(.92),
									Angle: 90,
								}, 0)
							})
						})
					})
				}
				// When user has local books but no connected external catalog yet, show a minimalist schematic prompt.
				if len(featuredPool) == 0 && len(readingPool) == 0 {
					hasSource := len(v.Plugins) > 0 || len(v.Sources) > 0
					title := "未连接外部书源"
					caption := "安装书源插件或添加 OPDS / RSS 源，同步推荐与在读书单。"
					btnText := "安装书源插件"
					if hasSource {
						title = "书源尚未同步"
						caption = "在设置中登录已安装的书源插件或刷新同步后自动展示。"
						btnText = "前往书源设置"
					}
					ui.Column().Style(wide, grow, middle, s.Justify(s.Center)).Children(func() {
						v.emptyState(wireSource, 184, 112, title, caption, func() {
							v.compactButton(btnText, "plus", true, func() { v.OpenSettings(0) })
						})
					})
				}
			})
		})
	}

	// On standard desktop heights (>= 740px), Home locks cleanly into a single zero-scroll screen.
	if v.h >= 740 {
		ui.Box().Style(wide, grow, s.MinHeight(0), s.Background(p.Base), s.Overflow(s.Clip)).Children(renderOneScreen)
		return
	}
	ui.ScrollView().Style(wide, grow, s.MinHeight(0), s.Background(p.Base)).Children(renderOneScreen)
}

// store renders the dedicated "书库" (Bookstore / Catalog) space:
//   - Left: Channel & grouped category browsing, bare-cover book wall, multi-source swimlanes,
//     and hairline book directory.
//   - Right: Flush companion Ranking rail synced live with the active channel/category/source.
func (v *View) store() {
	p := v.pal
	_, spread, table, stream, ranked := v.buildHomeLists()

	if v.narrow {
		ui.ScrollView().Style(wide, grow, s.MinHeight(0), s.Background(p.Base)).Children(func() {
			ui.Column().Style(wide, s.Padding(12, 18, 36, 18), s.Gap(20)).Children(func() {
				v.homeFilterStrip()
				line(p)
				v.storeCoverGrid(spread, 3)
				v.homeSourceSwimlanes()
				line(p)
				v.homeReadingStream(stream)
				line(p)
				v.homeRankingRail(ranked, p.Base, false)
			})
		})
		return
	}

	showRank := !v.sidebarCollapsed
	railW := float32(314)
	if v.contentW < 1160 {
		railW = 296
	}
	railBg := s.Hex("#FAF9F6")
	if p.Dark {
		railBg = s.Hex("#131317")
	}

	// Combine spread + table cleanly for a rich 10-book cover showcase grid
	var wall []magBook
	seen := map[string]bool{}
	for _, list := range [][]magBook{spread, table, stream} {
		for _, m := range list {
			if len(wall) >= 10 {
				break
			}
			if !seen[m.Title] {
				seen[m.Title] = true
				wall = append(wall, m)
			}
		}
	}

	ui.Row().Style(wide, grow, s.MinHeight(0)).Children(func() {
		// Left discovery, category browsing, and multi-source book catalog
		ui.Column().Style(
			grow, s.Height(s.Fill), s.MinHeight(0),
			s.Background(p.Base), s.Overflow(s.Clip),
		).Children(func() {
			if len(wall) == 0 && len(stream) == 0 && len(v.homeAgg.Swimlanes) == 0 {
				ui.Column().Style(wide, s.Padding(12, 28, 12, 28), s.NoShrink(true)).Children(func() {
					v.homeFilterStrip()
				})
				line(p)
				hasSource := len(v.Plugins) > 0 || len(v.Sources) > 0
				title := "书库暂无内容"
				desc := "安装书源插件或添加 OPDS / RSS / Legado 源以接入分类书库。"
				btnText := "安装书源插件"
				if hasSource {
					title = "书源尚未登录"
					desc = "在设置中登录已安装的书源插件或检查配置后自动同步。"
					btnText = "前往书源设置"
				}
				ui.Column().Style(wide, grow, middle, s.Justify(s.Center), s.Padding(0, 24, 36, 24)).Children(func() {
					v.emptyState(wireSource, 184, 112, title, desc, func() {
						v.button(btnText, "plus", true, func() { v.OpenSettings(0) })
					})
				})
				return
			}
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
				ui.Column().Style(wide, s.Padding(0, 0, 56, 0), s.Gap(0)).Children(func() {
					ui.Column().Style(wide, s.Padding(12, 28, 12, 28)).Children(func() {
						v.homeFilterStrip()
					})
					line(p)

					ui.Column().Style(wide, s.Padding(22, 28, 0, 28), s.Gap(28)).Children(func() {
						v.storeCoverGrid(wall, 5)
						v.homeSourceSwimlanes()
						if len(stream) > 0 {
							line(p)
							v.homeReadingStream(stream)
						}
						v.homeFeedFooter()
					})
				})
			})
		})

		if showRank {
			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Line), s.NoShrink(true))
			ui.Column().Style(
				s.Width(railW), s.Height(s.Fill), s.NoShrink(true), s.MinHeight(0),
				s.Background(railBg), s.Overflow(s.Clip),
			).Children(func() {
				v.homeRankingRail(ranked, railBg, true)
			})
		}
	})
}

// storeCoverGrid renders a clean borderless multi-row bare-cover gallery in 书库
// that updates live when the user switches channels, categories, or book sources.
func (v *View) storeCoverGrid(items []magBook, cols int) {
	p := v.pal
	if len(items) == 0 {
		return
	}
	heading := "精选书单"
	if v.activeSourceID != "" {
		if src, ok := v.findVisibleHomeSource(v.activeSourceID); ok {
			heading = src.Name
		}
	} else if v.homeCategory != "" {
		heading = v.homeCategory + " · 精选书目"
	} else if v.homeChannel == "publish" {
		heading = "出版图书"
	} else if v.homeChannel == "webnovel" {
		heading = "网络小说"
	}

	covW := float32(130)
	covH := float32(190)
	if v.contentW < 1160 {
		covW = 110
		covH = 160
	}

	ui.Column().Style(wide, s.Gap(16)).Children(func() {
		ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
			txt(heading, 17, p.Ink).Style(s.FontWeight(s.Semibold))
			txt(fmt.Sprintf("%d 本", len(items)), 12, p.Subtle)
			ui.Spacer()
			if v.homeCategory != "" || v.homeChannel != "" || v.activeSourceID != "" {
				action("重置筛选", func() { v.selectHomeChannel("") }).Style(
					s.Height(26), s.PaddingX(10), s.Radius(13), middle,
					s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					txt("查看全部", 11.5, p.AccentInk).Style(s.FontWeight(s.Medium))
				})
			}
		})

		for rowStart := 0; rowStart < len(items); rowStart += cols {
			rowItems := items[rowStart:min(len(items), rowStart+cols)]
			ui.Row().Style(wide, s.Gap(22), s.Align(s.Start)).Children(func() {
				for _, item := range rowItems {
					m := item
					tagBg, tagFg := v.magPillColors(m)
					ui.Column().Style(grow, s.MinWidth(0), s.Gap(8), s.Cursor(s.CursorPointer)).OnClick(func() { v.openMagBook(m) }).Children(func() {
						v.magCover(m, covW, covH, 6.5, true, func() { v.openMagBook(m) })
						ui.Column().Style(wide, s.Gap(3)).Children(func() {
							ui.Row().Style(middle, s.Gap(6)).Children(func() {
								pillBadge(m.Category, 10, 19, 7, tagBg, tagFg)
								txt(m.Score, 10.5, p.Subtle).Style(s.Font(design.Roman))
							})
							txt(m.Title, 13.5, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
							txt(m.Author, 11.5, p.Muted).Style(wide)
						})
					})
				}
				for pad := len(rowItems); pad < cols; pad++ {
					ui.Box().Style(grow)
				}
			})
		}
	})
}

// drawBookTowerWash paints a soft vertical book-color atmospheric wash behind
// the full-height left Book Tower, dissolving cleanly into p.Base without any hard box edge.
func (v *View) drawBookTowerWash(pa *ui.Painter, r ui.Rect, amb, acc s.Color) {
	p := v.pal
	topTint := amb.Alpha(.08)
	glowA := float32(.20)
	midA := float32(.08)
	if p.Dark {
		topTint = amb.Alpha(.15)
		glowA = .30
		midA = .12
	}
	pa.FillGradient(r, ui.LinearGradient{
		From:  topTint,
		To:    s.Transparent,
		Angle: 180,
	}, 0)
	pa.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: .50, Y: .34},
		Radius: min(r.W*.90, r.H*.58),
		Stops: []ui.GradientStop{
			{Color: amb.Alpha(glowA), At: 0},
			{Color: acc.Alpha(midA), At: .48},
			{Color: s.Transparent, At: 1},
		},
	}, 0)
}

func (v *View) homeNarrow(hero []magBook, heroIdx int, spread, stream, ranked []magBook) {
	p := v.pal
	featured := hero[heroIdx]
	ctaLabel, ctaIcon, ctaFn := v.magPrimaryCTA(featured)

	ui.Column().Style(
		wide, grow, s.MinHeight(0), s.Background(p.Base), s.Overflow(s.Clip),
	).Children(func() {
		ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
			ui.Column().Style(wide, s.Padding(0, 0, 36, 0), s.Gap(0)).Children(func() {
				ui.Column().Style(wide, middle, s.Gap(14), s.Padding(16, 18, 22, 18)).Draw(func(pa *ui.Painter, r ui.Rect) {
					v.drawHeroTopWash(pa, r, featured)
				}).Children(func() {
					v.homeFilterStrip()
					v.magCover(featured, 168, 246, 7, true, ctaFn)
					ui.Column().Style(wide, middle, s.Gap(6)).Children(func() {
						txt(featured.Category+" · "+featured.Badge, 11.5, p.AccentInk).Style(s.FontWeight(s.Semibold))
						ui.Text(featured.Title).Style(wide, s.Font(design.Serif), s.FontSize(24), s.FontWeight(s.Semibold), s.TextColor(p.Ink), s.TextAlign(s.Center), s.MaxLines(2))
						txt(featured.Author+" · "+featured.Format+" · "+featured.Size, 12, p.Muted)
					})
					if featured.Description != "" {
						ui.Text(featured.Description).Style(wide, s.FontSize(13), s.TextColor(p.Muted), s.LineHeight(1.64), s.MaxLines(4))
					}
					ui.Row().Style(middle, s.Gap(10)).Children(func() {
						v.button(ctaLabel, ctaIcon, true, ctaFn)
						v.button("详情", "", false, func() { v.openMagBook(featured) })
					})
					v.heroCarouselPager(len(hero), heroIdx)
				})

				ui.Column().Style(wide, s.Padding(0, 18, 0, 18), s.Gap(20)).Children(func() {
					line(p)
					v.homeReviewColumns(spread, 1)
					v.homeSourceSwimlanes()
					line(p)
					v.homeReadingStream(stream)
					line(p)
					v.homeRankingRail(ranked, p.Base, false)
				})
			})
		})
	})
}

// drawHeroTopWash paints a whisper-soft full-bleed atmospheric gradient derived from
// the active book's cover color, smoothly dissolving to transparent before the content below.
func (v *View) drawHeroTopWash(pa *ui.Painter, r ui.Rect, m magBook) {
	p := v.pal
	amb := m.ambientColor()
	acc := m.accentColor()
	topTint := amb.Alpha(.095)
	glowA := float32(.16)
	accentA := float32(.07)
	if p.Dark {
		topTint = amb.Alpha(.16)
		glowA = .24
		accentA = .10
	}
	pa.FillGradient(r, ui.LinearGradient{
		From:  topTint,
		To:    s.Transparent,
		Angle: 180,
	}, 0)
	// Soft radial book-color halo blooming right behind the portrait cover
	pa.FillRadialGradient(r, ui.RadialGradient{
		Center: ui.Point{X: .50, Y: .56},
		Radius: min(r.W*.40, r.H*.70),
		Stops: []ui.GradientStop{
			{Color: amb.Alpha(glowA), At: 0},
			{Color: acc.Alpha(accentA), At: .48},
			{Color: s.Transparent, At: 1},
		},
	}, 0)
}

// homeFilterStrip renders the airy unboxed navigation bar:
//   - Left: Channel underline tabs (全部 | 出版 | 网文) + Grouped Category Popover
//     trigger (全部分类 ▾) + active source chip (multi-source) + 4 quick-pick tags.
//   - Right: Whisper-light hairline command search (⌘K).
func (v *View) homeFilterStrip() {
	p := v.pal

	var quickCats []homeCategoryDef
	switch v.homeChannel {
	case "publish":
		quickCats = publishCategories[:4] // 文学、小说、科幻、悬疑
	case "webnovel":
		quickCats = webnovelCategories // 玄幻、仙侠、都市、轻小说
	default:
		quickCats = []homeCategoryDef{
			{"科幻", "科幻", "publish"},
			{"悬疑", "悬疑", "publish"},
			{"玄幻", "玄幻", "webnovel"},
			{"历史", "历史", "publish"},
		}
	}

	ui.Row().DragWindow().Style(wide, middle, s.Gap(12), s.Wrap(true)).Children(func() {
		// Channel underline tabs with gliding accent-blue indicator
		ui.Row().Style(middle, s.Gap(14)).Children(func() {
			for _, ch := range []struct{ id, label string }{{"", "全部"}, {"publish", "出版"}, {"webnovel", "网文"}} {
				c := ch
				active := v.homeChannel == c.id
				fg := p.Muted
				w := s.Regular
				if active {
					fg = p.Ink
					w = s.Semibold
				}
				action(c.label, func() { v.selectHomeChannel(c.id) }).Style(
					s.Direction(s.Vertical), s.Align(s.Center), s.Padding(4, 2, 0, 2), s.Gap(5),
				).Children(func() {
					txt(c.label, 13.5, fg).Style(s.FontWeight(w))
					ui.Box().Style(s.Width(18), s.Height(2)).Children(func() {
						if active {
							ui.Box().Style(
								s.Width(18), s.Height(2), s.Radius(1), s.Background(p.AccentInk),
								ui.Animate(&ui.Transition{Animation: glideSpring, Match: storeChannelBarMatch{}}),
							)
						}
					})
				})
			}
		})

		ui.Box().Style(s.Width(1), s.Height(14), s.Background(p.Line))

		// Grouped Category Popover trigger (全部分类 ▾ or active tinted category badge)
		catLabel := "全部分类"
		catBg := s.Transparent
		catFg := p.Muted
		if v.homeCategory != "" {
			catLabel = v.homeCategory
			catBg = p.Accent.Alpha(.12)
			catFg = p.AccentInk
		} else if v.categoryPickerOpen {
			catBg = p.Layer
			catFg = p.Ink
		}
		action("打开分类", func() {
			v.categoryPickerOpen = !v.categoryPickerOpen
			v.changed()
		}).Style(
			s.Height(28), s.PaddingX(9), s.Radius(7), middle, s.Gap(5),
			s.Background(catBg),
			s.Hover(s.Background(p.Layer)),
		).Children(func() {
			v.icon("layout-grid", 13, catFg)
			txt(catLabel, 12.5, catFg).Style(s.FontWeight(s.Medium))
			v.icon("chevron-down", 12, catFg)
		})

		// Removable active source chip (progressive disclosure: only when multi-source & filtering one source)
		if v.multiSourceActive() && v.activeSourceID != "" {
			if src, ok := v.findVisibleHomeSource(v.activeSourceID); ok {
				chipLabel := src.Name
				if v.activeNativeCat != "" {
					for _, nc := range nativeCategoriesForSource(src) {
						if nc.URL == v.activeNativeCat {
							chipLabel = src.Name + " · " + nc.Name
							break
						}
					}
				}
				action("清除书源筛选 "+chipLabel, func() { v.selectHomeSource("") }).Style(
					s.Height(28), s.PaddingX(10), s.Radius(14), middle, s.Gap(5),
					s.Background(p.Accent.Alpha(.12)),
					s.Hover(s.Background(p.Accent.Alpha(.20))),
				).Children(func() {
					txt(chipLabel, 12, p.AccentInk).Style(s.FontWeight(s.Semibold))
					v.icon("x", 11, p.AccentInk)
				})
			}
		}

		// 4 contextual quick-pick text chips
		if !v.narrow {
			ui.Row().Style(middle, s.Gap(4)).Children(func() {
				for _, cat := range quickCats {
					c := cat
					active := v.homeCategory == c.id
					fg := p.Subtle
					bg := s.Transparent
					w := s.Regular
					if active {
						fg = p.AccentInk
						bg = p.Accent.Alpha(.11)
						w = s.Semibold
					}
					action(c.label, func() {
						if active {
							v.selectHomeCategory("", "")
						} else {
							v.selectHomeCategory(c.id, c.channel)
						}
					}).Style(
						s.Height(26), s.PaddingX(9), s.Radius(7), middle,
						s.Background(bg), s.Hover(s.Background(p.Layer)),
					).Children(func() {
						txt(c.label, 12, fg).Style(s.FontWeight(w))
					})
				}
			})
		}

		ui.Spacer()
	})
}

// homeCategoryPopover displays a crisp grouped category chooser (出版图书 + 网络小说)
// floating cleanly below the filter strip so 13+ genres never clutter the main bar.
func (v *View) homeCategoryPopover() {
	p := v.pal
	leftOff := float32(28)
	popW := min(float32(436), v.w-leftOff-20)
	popShadow := s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, .14)}
	if p.Dark {
		popShadow = s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, .48)}
	}

	// Transparent click-outside catcher
	ui.Box().Style(
		s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, .06)),
		s.Enter(s.Opacity(0)), modalBackdropTr,
	).OnClick(func() {
		v.categoryPickerOpen = false
		v.changed()
	})

	ui.Column().Style(
		s.Position(s.Absolute), s.Top(96), s.Left(leftOff), s.Width(popW),
		s.Padding(16, 18), s.Radius(16), s.Gap(14),
		s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.Shadow(popShadow),
		s.Enter(s.Y(-6), s.Scale(0.985), s.Opacity(0)),
		s.Exit(s.Y(-4), s.Opacity(0)),
		modalTr,
	).Children(func() {
		ui.Dynamic(func() {
			v.dirty.Get()
			p := v.pal
			ui.Column().Style(wide, s.Gap(14)).Children(func() {
				ui.Row().Style(wide, middle).Children(func() {
					txt("全部分类", 14, p.Ink).Style(s.FontWeight(s.Semibold))
					ui.Spacer()
					v.chip("全部", v.homeCategory == "" && v.homeChannel == "", func() {
						v.selectHomeChannel("")
					})
					v.iconButton("关闭分类", "x", func() {
						v.categoryPickerOpen = false
						v.changed()
					})
				})

				renderGroup := func(title, channel string, cats []homeCategoryDef) {
					ui.Column().Style(wide, s.Gap(8)).Children(func() {
						ui.Row().Style(wide, middle).Children(func() {
							txt(title, 11.5, p.Subtle).Style(s.FontWeight(s.Semibold))
							ui.Spacer()
							action("全部"+title, func() { v.selectHomeChannel(channel) }).Children(func() {
								txt("看全部 →", 11, p.AccentInk).Style(s.FontWeight(s.Medium))
							})
						})
						ui.Row().Style(wide, s.Gap(7), s.Wrap(true)).Children(func() {
							for _, cat := range cats {
								c := cat
								active := v.homeCategory == c.id
								fg := p.Ink
								bg := p.Layer
								border := p.Line
								w := s.Medium
								if active {
									fg = p.Base
									bg = p.Ink
									border = s.Transparent
									w = s.Semibold
								}
								action(c.label, func() { v.selectHomeCategory(c.id, c.channel) }).Style(
									s.Height(30), s.PaddingX(13), s.Radius(10), middle,
									s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
									s.Hover(s.BorderColor(p.LineStrong)),
								).Children(func() {
									txt(c.label, 12.5, fg).Style(s.FontWeight(w))
								})
							}
						})
					})
				}

				renderGroup("出版图书", "publish", publishCategories)
				line(p)
				renderGroup("网络小说", "webnovel", webnovelCategories)

				if v.multiSourceActive() {
					visSources := v.visibleHomeSources()
					line(p)
					ui.Column().Style(wide, s.Gap(8)).Children(func() {
						ui.Row().Style(wide, middle).Children(func() {
							txt("按书源浏览", 11.5, p.Subtle).Style(s.FontWeight(s.Semibold))
							ui.Spacer()
							if v.activeSourceID != "" {
								action("全部书源", func() { v.selectHomeSource("") }).Children(func() {
									txt("全部书源", 11, p.AccentInk).Style(s.FontWeight(s.Medium))
								})
							}
						})
						ui.Row().Style(wide, s.Gap(7), s.Wrap(true)).Children(func() {
							for _, item := range visSources {
								src := item
								active := v.activeSourceID == src.ID
								fg := p.Ink
								bg := p.Layer
								border := p.Line
								w := s.Medium
								if active {
									fg = p.Base
									bg = p.Ink
									border = s.Transparent
									w = s.Semibold
								}
								action("书源 "+src.Name, func() { v.selectHomeSource(src.ID) }).Style(
									s.Height(30), s.PaddingX(13), s.Radius(10), middle,
									s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
									s.Hover(s.BorderColor(p.LineStrong)),
								).Children(func() {
									txt(src.Name, 12.5, fg).Style(s.FontWeight(w))
								})
							}
						})

						if v.activeSourceID != "" {
							if activeSrc, ok := v.findVisibleHomeSource(v.activeSourceID); ok {
								nativeCats := nativeCategoriesForSource(activeSrc)
								if len(nativeCats) > 0 {
									ui.Column().Style(wide, s.Gap(6), s.Padding(4, 0, 0, 0)).Children(func() {
										txt(activeSrc.Name+" 原生分类", 11, p.Subtle).Style(s.FontWeight(s.Medium))
										ui.Row().Style(wide, s.Gap(6), s.Wrap(true)).Children(func() {
											allActive := v.activeNativeCat == ""
											allFg, allBg := p.Muted, p.Layer
											if allActive {
												allFg, allBg = p.AccentInk, p.Accent.Alpha(.13)
											}
											action("全部 "+activeSrc.Name, func() { v.selectNativeCategory(activeSrc.ID, "") }).Style(
												s.Height(26), s.PaddingX(10), s.Radius(8), middle,
												s.Background(allBg), s.BorderWidth(1), s.BorderColor(p.Line),
											).Children(func() {
												txt("全部", 11.5, allFg).Style(s.FontWeight(s.Medium))
											})
											for _, nc := range nativeCats[:min(12, len(nativeCats))] {
												c := nc
												active := v.activeNativeCat == c.URL
												fg := p.Ink
												bg := p.Layer
												border := p.Line
												if active {
													fg = p.AccentInk
													bg = p.Accent.Alpha(.13)
													border = p.Accent.Alpha(.28)
												}
												action(c.Name, func() { v.selectNativeCategory(activeSrc.ID, c.URL) }).Style(
													s.Height(26), s.PaddingX(10), s.Radius(8), middle,
													s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
													s.Hover(s.BorderColor(p.LineStrong)),
												).Children(func() {
													txt(c.Name, 11.5, fg).Style(s.FontWeight(s.Medium))
												})
											}
										})
									})
								}
							}
						}
					})
				}
			})
		})
	})
}

// homePortraitHero frames the tall, uncropped vertical portrait book cover directly on
// the open atmospheric canvas with zero card boxes or outer borders.
func (v *View) homePortraitHero(hero []magBook, idx int) {
	p := v.pal
	featured := hero[idx]
	total := len(hero)
	ctaLabel, ctaIcon, ctaFn := v.magPrimaryCTA(featured)

	coverW := float32(208)
	coverH := float32(304)
	if v.contentW < 1040 {
		coverW = 182
		coverH = 266
	}

	badgeBg, badgeFg := v.magPillColors(featured)

	ui.Row().Style(wide, s.Padding(6, 0, 2, 0), s.Gap(28), s.Align(s.Stretch)).Children(func() {
		// LEFT WRAP COLUMN: Soft book-tinted kicker pill, Serif title & subtitle, synopsis & CTAs
		ui.Column().Style(s.Grow(1.12), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
			ui.Column().Style(wide, s.Gap(10)).Children(func() {
				ui.Row().Style(middle, s.Gap(6)).Children(func() {
					pillBadge(featured.Category+" · "+featured.Badge, 11, 22, 9, badgeBg, badgeFg)
				})

				action(featured.Title, ctaFn).Style(wide, s.Justify(s.Start)).Children(func() {
					ui.Text(featured.Title).Style(
						wide, s.Font(design.Serif), s.FontSize(30), s.FontWeight(s.Semibold),
						s.TextColor(p.Ink), s.LineHeight(1.2), s.MaxLines(2),
					)
				})

				if subline := strings.TrimPrefix(featured.Headline, featured.Title+"："); subline != "" && subline != featured.Title {
					ui.Text(subline).Style(
						wide, s.Font(design.Serif), s.FontSize(14.5),
						s.TextColor(p.Ink.Alpha(.78)), s.LineHeight(1.42), s.MaxLines(1),
					)
				}

				meta := featured.Author
				if featured.Year != "" {
					meta += "  ·  " + featured.Year
				}
				if featured.ReadTime != "" {
					meta += "  ·  " + featured.ReadTime
				}
				txt(meta, 12.5, p.Muted).Style(wide)

				if featured.Description != "" {
					ui.Text(featured.Description).Style(
						wide, s.FontSize(13.5), s.TextColor(p.Muted),
						s.LineHeight(1.72), s.MaxLines(4),
					)
				}
			})

			ui.Column().Style(wide, s.Gap(10)).Children(func() {
				spec := featured.Format
				if featured.Size != "" && featured.Size != featured.Format {
					spec += "  ·  " + featured.Size
				}
				if featured.Score != "" {
					spec += "  ·  " + featured.Score
				}
				txt(spec, 11.5, p.Subtle).Style(wide)

				ui.Row().Style(middle, s.Gap(10)).Children(func() {
					v.button(ctaLabel, ctaIcon, true, ctaFn)
					v.button("详情", "", false, func() { v.openMagBook(featured) })
				})
			})
		})

		// CENTER STAGE: Uncropped vertical portrait book cover resting directly in ambient light
		ui.Column().Style(s.Width(coverW+8), s.NoShrink(true), middle, s.Gap(14)).Children(func() {
			v.magCover(featured, coverW, coverH, 7, true, ctaFn)
			if total > 1 {
				v.heroCarouselPager(total, idx)
			}
		})

		// RIGHT WRAP COLUMN: Unboxed pull quote + borderless hover-only Today queue
		ui.Column().Style(s.Grow(0.96), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Gap(16)).Children(func() {
			// Pure editorial pull-quote (ZERO card background, ZERO border)
			ui.Column().Style(wide, s.Gap(8), s.Padding(2, 0)).Children(func() {
				txt("书摘", 11, p.Subtle).Style(s.FontWeight(s.Semibold), s.LetterSpacing(.6))
				quote := featured.PullQuote
				if quote == "" {
					quote = featured.EditorNote
				}
				if quote != "" {
					ui.Row().Style(wide, s.Gap(12), s.Align(s.Stretch)).Children(func() {
						barCol := featured.ambientColor().Alpha(.78)
						if p.Dark {
							barCol = featured.accentColor().Alpha(.88)
						}
						ui.Box().Style(s.Width(2.5), s.Height(s.Fill), s.Radius(2), s.Background(barCol), s.NoShrink(true))
						ui.Text("“"+quote+"”").Style(
							grow, s.Font(design.Serif), s.FontSize(14),
							s.TextColor(p.Ink), s.LineHeight(1.62), s.MaxLines(3),
						)
					})
				}
				if featured.EditorNote != "" && featured.EditorNote != quote {
					ui.Text(featured.EditorNote).Style(
						wide, s.FontSize(12), s.TextColor(p.Muted),
						s.LineHeight(1.58), s.MaxLines(2),
					)
				}
			})

			// Unboxed "今日推荐" switcher (transparent at rest, soft wash on hover)
			if total > 1 {
				ui.Column().Style(wide, s.Gap(2)).Children(func() {
					ui.Row().Style(wide, middle, s.Padding(0, 4, 6, 4)).Children(func() {
						txt("今日推荐", 11, p.Subtle).Style(s.FontWeight(s.Semibold), s.LetterSpacing(.5))
						ui.Spacer()
						txt(fmt.Sprintf("%02d / %02d", idx+1, total), 11, p.Subtle).Style(s.Font(design.Roman))
					})

					shown := 0
					for offset := 1; offset < total && shown < 3; offset++ {
						slideIdx := (idx + offset) % total
						slide := hero[slideIdx]
						targetIdx := slideIdx
						if shown > 0 {
							line(p)
						}
						shown++
						action("切换到 "+slide.Title, func() {
							v.heroIndex = targetIdx
							v.changed()
						}).Style(
							wide, s.Height(54), s.Padding(4, 6), s.Radius(8), s.Gap(11),
							middle, s.Justify(s.Start),
							s.Background(s.Transparent),
							s.Hover(s.Background(p.Layer.Alpha(.85))),
						).Children(func() {
							v.magCover(slide, 29, 42, 3, false, nil)
							ui.Column().Style(grow, s.Gap(2)).Children(func() {
								txt(slide.Title, 13, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
								txt(slide.Author+" · "+slide.Category, 11, p.Muted).Style(wide)
							})
							v.icon("chevron-right", 13, p.Subtle)
						})
					}
				})
			}
		})
	})
}

func (v *View) heroCarouselPager(total, idx int) {
	p := v.pal
	if total <= 1 {
		return
	}
	ui.Row().Style(middle, s.Gap(8)).Children(func() {
		navBtn := func(tip, ic string, step int) {
			action(tip, func() {
				v.setHeroIndex((idx + step + total) % total)
			}).Tooltip(tip).Style(
				s.Size(22), s.Radius(6), middle, s.Justify(s.Center),
				s.Hover(s.Background(p.Layer)),
				s.Pressed(s.Scale(0.92)),
			).Children(func() {
				v.icon(ic, 12, p.Subtle)
			})
		}
		navBtn("上一本封面", "chevron-left", -1)
		ui.Row().Style(middle, s.Gap(5)).Children(func() {
			for i := range total {
				slideIdx := i
				active := slideIdx == idx
				action(fmt.Sprintf("封面 %d", slideIdx+1), func() {
					v.setHeroIndex(slideIdx)
				}).Style(s.Padding(4, 1), middle).Children(func() {
					if active {
						ui.Box().Style(
							s.Width(16), s.Height(4), s.Radius(2), s.Background(p.AccentInk),
							ui.Animate(&ui.Transition{Animation: glideSpring, Match: heroDotMatch{}}),
						)
					} else {
						ui.Box().Style(s.Width(5), s.Height(4), s.Radius(2), s.Background(p.Ink.Alpha(.18)))
					}
				})
			}
		})
		navBtn("下一本封面", "chevron-right", 1)
	})
}

// homeReviewColumns renders 3 open borderless editorial book columns with jewel-like book-tinted category tags.
func (v *View) homeReviewColumns(items []magBook, cols int) {
	p := v.pal
	if len(items) == 0 {
		return
	}
	totalPages := max(1, (len(items)+cols-1)/cols)
	page := v.featuredPage % totalPages
	if page < 0 {
		page = 0
	}
	start := page * cols
	visible := items[start:min(len(items), start+cols)]

	ui.Column().Style(wide, s.Gap(18)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			txt("精选推荐", 16, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			if totalPages > 1 {
				ui.Row().Style(middle, s.Gap(4)).Children(func() {
					v.iconButton("上一组推荐", "chevron-left", func() {
						v.featuredPage = (page - 1 + totalPages) % totalPages
						v.changed()
					})
					txt(fmt.Sprintf("%d / %d", page+1, totalPages), 11.5, p.Subtle).Style(s.Font(design.Roman))
					v.iconButton("下一组推荐", "chevron-right", func() {
						v.featuredPage = (page + 1) % totalPages
						v.changed()
					})
				})
			}
		})

		ui.Row().Style(wide, s.Gap(26), s.Align(s.Start)).Children(func() {
			for _, item := range visible {
				m := item
				tagBg, tagFg := v.magPillColors(m)
				ui.Column().Style(
					grow, s.Gap(11), s.Padding(6, 4), s.Radius(10),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(p.Layer.Alpha(.72))), microTr,
				).OnClick(func() { v.openMagBook(m) }).Children(func() {
					ui.Row().Style(wide, s.Gap(14), s.Align(s.Start)).Children(func() {
						v.magCover(m, 78, 114, 5, true, nil)
						ui.Column().Style(grow, s.Gap(5)).Children(func() {
							ui.Row().Style(middle).Children(func() {
								pillBadge(m.Category, 10.5, 20, 8, tagBg, tagFg)
							})
							ui.Text(m.Title).Style(
								wide, s.Font(design.Serif), s.FontSize(16), s.FontWeight(s.Semibold),
								s.TextColor(p.Ink), s.LineHeight(1.28), s.MaxLines(2),
							)
							txt(m.Author, 12, p.Muted).Style(wide)
							txt(m.Score+" · "+m.ReadTime, 11, p.Subtle).Style(wide)
						})
					})
					if m.Description != "" {
						ui.Text(m.Description).Style(
							wide, s.FontSize(12.5), s.TextColor(p.Muted),
							s.LineHeight(1.66), s.MaxLines(3),
						)
					}
				})
			}
		})
	})
}

// homeBookTable displays 5 floating portrait covers with tactile lift on hover.
func (v *View) homeBookTable(items []magBook, maxCols int) {
	p := v.pal
	if len(items) == 0 {
		return
	}
	count := min(maxCols, len(items))
	coverW := float32(116)
	coverH := float32(170)
	if v.contentW < 1040 {
		coverW = 98
		coverH = 144
	}

	ui.Column().Style(wide, s.Gap(16), s.Padding(6, 0, 0, 0)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			txt("大家在读", 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			action("全部书架", func() { v.Navigate(Shelf) }).Style(
				s.Height(28), s.PaddingX(10), s.Radius(14), middle, s.Gap(4),
				s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
			).Children(func() {
				txt("前往书架", 12, p.Muted).Style(s.FontWeight(s.Medium))
				v.icon("arrow-right", 12.5, p.Muted)
			})
		})

		ui.Row().Style(wide, s.Gap(18), s.Align(s.Start)).Children(func() {
			for _, item := range items[:count] {
				m := item
				ui.Column().Style(grow, s.Gap(9), s.Cursor(s.CursorPointer)).OnClick(func() { v.openMagBook(m) }).Children(func() {
					v.magCover(m, coverW, coverH, 6.5, true, func() { v.openMagBook(m) })
					ui.Column().Style(wide, s.Gap(2)).Children(func() {
						txt(m.Title, 13.5, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
						txt(m.Author, 11.5, p.Muted).Style(wide)
						txt(m.Category+" · "+m.Score, 11, p.Subtle).Style(wide)
					})
				})
			}
		})
	})
}

// homeSourceSwimlanes renders per-source horizontal book shelves ONLY when
// multiple home-visible sources are active and no single source filter is applied.
func (v *View) homeSourceSwimlanes() {
	if !v.multiSourceActive() || v.activeSourceID != "" || len(v.homeAgg.Swimlanes) == 0 {
		return
	}
	p := v.pal
	coverW := float32(114)
	coverH := float32(166)
	if v.contentW < 1040 {
		coverW = 96
		coverH = 140
	}

	ui.Column().Style(wide, s.Gap(20), s.Padding(4, 0, 0, 0)).Children(func() {
		for _, item := range v.homeAgg.Swimlanes {
			lane := item
			if len(lane.Books) == 0 && !lane.NeedsAuth && lane.Error == "" {
				continue
			}
			ui.Column().Style(wide, s.Gap(12)).Children(func() {
				ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
					txt(lane.SourceName, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
					if lane.NeedsAuth {
						action("需登录", func() { v.OpenSettings(0) }).Style(
							s.Height(22), s.PaddingX(8), s.Radius(11), middle,
							s.Background(p.Accent.Alpha(.12)),
						).Children(func() {
							txt("需登录", 11, p.AccentInk).Style(s.FontWeight(s.Semibold))
						})
					} else if lane.Error != "" {
						pillBadge("暂时不可用", 11, 22, 8, p.Layer, p.Muted, s.BorderWidth(1), s.BorderColor(p.Line))
					}
					ui.Spacer()
					if len(lane.Books) > 0 {
						action("查看全部 "+lane.SourceName, func() { v.selectHomeSource(lane.SourceID) }).Style(
							s.Height(26), s.PaddingX(9), s.Radius(13), middle, s.Gap(4),
							s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
						).Children(func() {
							txt("浏览此源", 11.5, p.Muted).Style(s.FontWeight(s.Medium))
							v.icon("arrow-right", 12, p.Muted)
						})
					}
				})

				if len(lane.Books) > 0 {
					count := min(5, len(lane.Books))
					ui.Row().Style(wide, s.Gap(16), s.Align(s.Start)).Children(func() {
						for i, sb := range lane.Books[:count] {
							m := v.magForSwimlaneBook(sb, i)
							colStyle := s.Of(s.Width(coverW), s.NoShrink(true), s.Gap(8), s.Cursor(s.CursorPointer))
							if count >= 5 {
								colStyle = s.Of(grow, s.Gap(8), s.Cursor(s.CursorPointer))
							}
							ui.Column().Style(colStyle).OnClick(func() { v.openMagBook(m) }).Children(func() {
								v.magCover(m, coverW, coverH, 6, true, func() { v.openMagBook(m) })
								ui.Column().Style(wide, s.Gap(2)).Children(func() {
									txt(m.Title, 13, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
									txt(m.Author, 11, p.Muted).Style(wide)
								})
							})
						}
					})
				} else if lane.NeedsAuth {
					ui.Row().Style(
						wide, s.Padding(8, 4), middle, s.Gap(10),
					).Children(func() {
						txt("登录后自动同步此书源内容，不影响其他书源展示。", 12, p.Muted).Style(grow)
						v.compactButton("前往登录", "arrow-right", false, func() { v.OpenSettings(0) })
					})
				} else if lane.Error != "" {
					ui.Row().Style(
						wide, s.Padding(8, 4), middle, s.Gap(10),
					).Children(func() {
						txt("此书源暂时不可用，其他书源内容已正常展示。", 12, p.Muted).Style(grow)
					})
				}
			})
		}
	})
}

// homeReadingStream renders the continuous hairline-divided book directory ("更多推荐").
func (v *View) homeReadingStream(items []magBook) {
	p := v.pal
	if len(items) == 0 {
		return
	}
	visible := items[:min(len(items), 12)]
	ui.Column().Style(wide, s.Gap(6)).Children(func() {
		ui.Row().Style(wide, middle, s.Padding(0, 0, 8, 0)).Children(func() {
			txt("更多推荐", 16, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			txt(fmt.Sprintf("共 %d 本", len(visible)), 11.5, p.Subtle)
		})

		ui.Column().Style(wide).Children(func() {
			for i, item := range visible {
				m := item
				quickLabel, quickIcon, quickFn := v.magPrimaryCTA(m)
				if i > 0 {
					line(p)
				}
				tagBg, tagFg := v.magPillColors(m)
				ui.Row().Style(
					wide, s.Padding(14, 8), s.Radius(10), s.Gap(18), s.Align(s.Start),
					s.Background(s.Transparent),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(p.Layer.Alpha(.72))), microTr,
				).OnClick(func() { v.openMagBook(m) }).Children(func() {
					v.magCover(m, 68, 100, 4.5, true, func() { v.openMagBook(m) })
					ui.Column().Style(grow, s.MinWidth(0), s.Gap(4)).Children(func() {
						ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
							pillBadge(m.Category+" · "+m.Badge, 10.5, 20, 8, tagBg, tagFg)
							txt(m.Author, 11.5, p.Muted)
							if m.Year != "" {
								txt("·  "+m.Year, 11.5, p.Subtle)
							}
							ui.Spacer()
							txt(m.Score, 12, p.Ink).Style(s.Font(design.Roman), s.FontWeight(s.Semibold))
						})
						titleLine := m.Title
						if m.Headline != "" && m.Headline != m.Title {
							titleLine = m.Title + " — " + m.Headline
						}
						ui.Text(titleLine).Style(
							wide, s.Font(design.Serif), s.FontSize(16), s.FontWeight(s.Semibold),
							s.TextColor(p.Ink), s.LineHeight(1.34), s.MaxLines(1),
						)
						if m.Description != "" {
							ui.Text(m.Description).Style(
								wide, s.FontSize(12.5), s.TextColor(p.Muted),
								s.LineHeight(1.62), s.MaxLines(2),
							)
						}
						ui.Row().Style(wide, middle, s.Gap(12), s.Padding(3, 0, 0, 0)).Children(func() {
							txt(m.Format+"  "+m.Size, 11, p.Subtle).Style(s.Font(design.Roman))
							ui.Spacer()
							v.compactButton(quickLabel, quickIcon, false, quickFn)
						})
					})
				})
			}
		})
	})
}

func (v *View) homeFeedFooter() {
	p := v.pal
	if v.zlibLoggedIn {
		label := "加载更多 Z-Library 书目"
		if v.zlibLoading {
			label = "正在加载下一批书目…"
		}
		ui.Row().Style(wide, s.Justify(s.Center), s.Padding(12, 0)).Children(func() {
			v.compactButton(label, "sync", false, v.loadMoreZLibraryFeed)
		})
		return
	}
	line(p)
	if _, hasZlib := v.zlibraryPlugin(); hasZlib {
		ui.Row().Style(wide, s.Padding(14, 4), middle, s.Gap(14)).Children(func() {
			v.icon("globe", 20, p.AccentInk)
			ui.Column().Style(grow, s.Gap(2)).Children(func() {
				txt("连接 Z-Library 插件，同步实时推荐流与全站一键下载", 13, p.Ink).Style(s.FontWeight(s.Semibold))
				txt("登录后书库与首页将自动刷新实时书单与排行榜。", 11.5, p.Muted).Style(wide)
			})
			v.compactButton("登录 Z-Library", "arrow-right", true, func() { v.OpenSettings(0) })
		})
		return
	}
	if len(v.Plugins) == 0 && len(v.Sources) == 0 {
		ui.Row().Style(wide, s.Padding(14, 4), middle, s.Gap(14)).Children(func() {
			v.icon("globe", 20, p.AccentInk)
			ui.Column().Style(grow, s.Gap(2)).Children(func() {
				txt("安装书源插件，拓展在线发现、排行榜与一键下载", 13, p.Ink).Style(s.FontWeight(s.Semibold))
				txt("在「设置 → 书源与净化」中选择本地插件目录或 .zip 即可加载外部书源。", 11.5, p.Muted).Style(wide)
			})
			v.compactButton("安装书源插件", "plus", true, func() { v.OpenSettings(0) })
		})
	}
}

// homeRankingRail renders the flush borderless companion right Ranking panel with
// accent-blue underline tabs, subtle Top-3 rank tints, and hairline rows.
// In single-source mode (<= 1 visible home source), it shows the 4 tabs 热门/推荐/新书/口碑.
// In multi-source mode (>= 2 visible home sources), it adds a lightweight source selector
// and dynamically renders the active source's declared chart tabs.
func (v *View) homeRankingRail(ranked []magBook, railBg s.Color, scrollable bool) {
	p := v.pal
	pl, hasZlib := v.zlibraryPlugin()
	multi := v.multiSourceActive()
	unifiedMode := v.isUnifiedRankMode()
	visSources := v.visibleHomeSources()
	activeSrc, hasActiveSrc := v.activeRankSource()

	rankTitle := "排行榜"
	if v.homeCategory != "" {
		rankTitle = v.homeCategory + " · 排行榜"
	} else if v.homeChannel == "publish" {
		rankTitle = "出版 · 排行榜"
	} else if v.homeChannel == "webnovel" {
		rankTitle = "网文 · 排行榜"
	} else if unifiedMode {
		rankTitle = "综合排行榜"
	}

	hoverBg := p.Base.Alpha(.85)
	if p.Dark {
		hoverBg = p.Elevated.Alpha(.65)
	}

	ui.Column().Style(wide, grow, s.MinHeight(0), s.Background(railBg)).Children(func() {
		// Header Row 1: Title + optional 总榜 / refresh
		ui.Row().DragWindow().Style(wide, s.Padding(18, 18, 10, 18), middle, s.Gap(6)).Children(func() {
			txt(rankTitle, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			if v.homeCategory != "" || v.homeChannel != "" {
				action("全部总榜", func() { v.selectHomeChannel("") }).Style(
					s.Height(24), s.PaddingX(8), s.Radius(12), middle,
					s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					txt("总榜", 11, p.AccentInk).Style(s.FontWeight(s.Medium))
				})
			}
			if multi {
				v.iconButton("刷新榜单", "sync", func() {
					v.loadHomeAggregate(true)
					v.loadRankChart(true)
				})
			} else if v.zlibLoggedIn {
				v.iconButton("刷新榜单", "sync", v.refreshZLibraryFeeds)
			}
		})

		// Multi-source 1-click source switcher: 综合 (Weighted Fusion) + individual sources
		if multi {
			ui.Row().Style(wide, s.Padding(0, 18, 8, 18), middle, s.Gap(6), s.Wrap(true)).Children(func() {
				uFg, uBg := p.Muted, s.Transparent
				uW := s.Medium
				if unifiedMode {
					uFg = p.AccentInk
					uBg = p.Accent.Alpha(.12)
					uW = s.Semibold
				}
				action("榜单书源 综合", func() { v.selectRankSource(unifiedRankSourceID) }).Style(
					s.Height(24), s.PaddingX(9), s.Radius(12), middle,
					s.Background(uBg),
					s.Hover(s.Background(hoverBg)),
				).Children(func() {
					txt("综合", 11.5, uFg).Style(s.FontWeight(uW))
				})

				for _, item := range visSources {
					src := item
					active := !unifiedMode && hasActiveSrc && activeSrc.ID == src.ID
					fg, bg := p.Muted, s.Transparent
					w := s.Medium
					if active {
						fg = p.AccentInk
						bg = p.Accent.Alpha(.12)
						w = s.Semibold
					}
					action("榜单书源 "+src.Name, func() { v.selectRankSource(src.ID) }).Style(
						s.Height(24), s.PaddingX(9), s.Radius(12), middle,
						s.Background(bg),
						s.Hover(s.Background(hoverBg)),
					).Children(func() {
						txt(src.Name, 11.5, fg).Style(s.FontWeight(w))
					})
				}
			})
		}

		// Header Row 2: Clean underline chart tabs with gliding accent-blue active bar
		if multi {
			charts := v.activeRankCharts()
			activeChartID := v.effectiveRankChartID()
			if len(charts) > 1 {
				ui.Row().Style(wide, s.Padding(0, 18, 0, 18), s.Gap(18)).Children(func() {
					for _, item := range charts[:min(5, len(charts))] {
						ch := item
						active := activeChartID == ch.ID
						fg := p.Muted
						w := s.Regular
						if active {
							fg = p.Ink
							w = s.Semibold
						}
						action(ch.Name, func() { v.selectRankChart(ch.ID) }).Style(
							s.Direction(s.Vertical), s.Align(s.Center), s.Gap(7),
						).Children(func() {
							txt(ch.Name, 12.5, fg).Style(s.FontWeight(w))
							ui.Box().Style(s.Width(20), s.Height(2)).Children(func() {
								if active {
									ui.Box().Style(
										s.Width(20), s.Height(2), s.Radius(1), s.Background(p.AccentInk),
										ui.Animate(&ui.Transition{Animation: glideSpring, Match: rankTabBarMatch{}}),
									)
								}
							})
						})
					}
				})
			} else if len(charts) == 1 {
				ui.Row().Style(wide, s.Padding(0, 18, 8, 18), middle, s.Gap(6)).Children(func() {
					txt(charts[0].Name, 11.5, p.Subtle).Style(s.FontWeight(s.Semibold))
					if hasActiveSrc {
						txt("·  "+activeSrc.Name, 11, p.Subtle)
					}
				})
			}
		} else {
			ui.Row().Style(wide, s.Padding(0, 18, 0, 18), s.Gap(20)).Children(func() {
				for idx, label := range []string{"热门", "推荐", "新书", "口碑"} {
					i := idx
					active := v.rankTab == i
					fg := p.Muted
					w := s.Regular
					if active {
						fg = p.Ink
						w = s.Semibold
					}
					action(label, func() { v.rankTab = i; v.changed() }).Style(
						s.Direction(s.Vertical), s.Align(s.Center), s.Gap(7),
					).Children(func() {
						txt(label, 12.5, fg).Style(s.FontWeight(w))
						ui.Box().Style(s.Width(20), s.Height(2)).Children(func() {
							if active {
								ui.Box().Style(
									s.Width(20), s.Height(2), s.Radius(1), s.Background(p.AccentInk),
									ui.Animate(&ui.Transition{Animation: glideSpring, Match: rankTabBarMatch{}}),
								)
							}
						})
					})
				}
			})
		}
		line(p)

		// Quiet 1-line Z-Library companion link (no heavy box)
		showZlibChip := hasZlib && (!multi || (!unifiedMode && hasActiveSrc && activeSrc.ID == zlibraryPluginID))
		if showZlibChip {
			statusText := "Z-Library 插件已安装 · 登录同步热榜"
			btnText := "登录"
			dotCol := p.Accent
			if !pl.Enabled {
				statusText = "Z-Library 插件已停用"
				btnText = "启用"
				dotCol = p.Subtle
			} else if v.zlibLoggedIn {
				dotCol = p.Green
				statusText = fmt.Sprintf("Z-Library 实时榜单 · %d 本", max(len(v.zlibPop), len(v.zlibRec)))
				btnText = "设置"
			}
			action(statusText, func() { v.OpenSettings(0) }).Style(
				wide, s.Padding(9, 18), middle, s.Gap(7),
				s.Hover(s.Background(hoverBg)),
			).Children(func() {
				ui.Box().Style(s.Size(6), s.Radius(3), s.Background(dotCol))
				txt(statusText, 11, p.Muted).Style(grow)
				txt(btnText, 11, p.AccentInk).Style(s.FontWeight(s.Semibold))
			})
			line(p)
		}

		renderRows := func() {
			if len(ranked) == 0 {
				ui.Column().Style(wide, grow, s.Padding(0, 20, 36, 20), middle, s.Justify(s.Center), s.Gap(8)).Children(func() {
					v.wireframeSchematic(wireRanking, 136, 84)
					gap(2)
					txt("暂无榜单数据", 13, p.Muted).Style(s.FontWeight(s.Medium))
					txt("安装并登录书源后自动同步", 11.5, p.Subtle)
				})
				return
			}
			ui.Column().Style(wide, s.Padding(6, 10, 28, 10), s.Gap(1)).Children(func() {
				for i, item := range ranked[:min(len(ranked), 15)] {
					m := item
					rankCol := p.Subtle
					rankBg := s.Transparent
					rankW := s.Regular
					switch i {
					case 0:
						rankCol = p.Gold
						rankBg = p.Gold.Alpha(.14)
						rankW = s.Semibold
					case 1, 2:
						rankCol = p.AccentInk
						rankBg = p.Accent.Alpha(.11)
						rankW = s.Semibold
					}

					if i > 0 {
						ui.Box().Style(wide, s.Padding(0, 8)).Children(func() { line(p) })
					}
					action(m.Title, func() { v.openMagBook(m) }).Style(
						wide, s.Height(60), s.PaddingX(8), s.Radius(8), s.Gap(10),
						middle, s.Justify(s.Start),
						s.Hover(s.Background(hoverBg)),
					).Children(func() {
						ui.Row().Style(
							s.Size(22), s.Radius(6), middle, s.Justify(s.Center),
							s.Background(rankBg), s.NoShrink(true),
						).Children(func() {
							txt(fmt.Sprintf("%02d", i+1), 11, rankCol).Style(s.Font(design.Roman), s.FontWeight(rankW))
						})
						v.magCover(m, 31, 45, 3.5, false, nil)
						ui.Column().Style(grow, s.MinWidth(0), s.Gap(2)).Children(func() {
							txt(m.Title, 13, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
							txt(m.Author+" · "+m.Category, 10.5, p.Muted).Style(wide)
						})
						ui.Column().Style(s.Align(s.End), s.Gap(2), s.NoShrink(true)).Children(func() {
							txt(m.Score, 11.5, p.Ink).Style(s.Font(design.Roman), s.FontWeight(s.Semibold))
							subRight := m.Format
							subCol := p.Subtle
							if len(m.ChartSources) >= 2 {
								subRight = fmt.Sprintf("%d 榜融合", len(m.ChartSources))
								subCol = p.AccentInk
							} else if unifiedMode && m.SourceName != "" {
								subRight = m.SourceName
							}
							txt(subRight, 10, subCol).Style(s.Font(design.Roman))
						})
					})
				}
			})
		}

		if scrollable {
			if len(ranked) == 0 {
				renderRows()
			} else {
				ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderRows)
			}
		} else {
			renderRows()
		}
	})
}

func (v *View) bookCardGrid(books []model.Book, availW float32) {
	cols := max(2, int((availW+24)/190))
	gutter := float32(24)
	cardW := (availW - float32(cols-1)*gutter) / float32(cols)

	ui.Row().Style(wide, s.Gap(gutter-.1), s.Wrap(true), s.Align(s.Start)).Children(func() {
		for _, b := range books {
			v.shelfBookCard(b, cardW)
		}
	})
}

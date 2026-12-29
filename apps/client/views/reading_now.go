package views

import (
	"fmt"
	"slices"
	"strings"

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
	v.rankSourceID = sourceID
	if src, ok := v.findVisibleHomeSource(sourceID); ok && len(src.Charts) > 0 {
		v.rankChartID = src.Charts[0].ID
	} else {
		v.rankChartID = ""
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
	default:
		external = editorialShowcase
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
		if len(remoteRec) > 0 {
			hero = append(hero, remoteRec...)
		} else {
			hero = append(hero, editorialShowcase...)
		}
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
		} else if len(remoteRec) > 0 {
			pool = remoteRec
		} else {
			pool = editorialShowcase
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
	case len(v.rankChartBooks) > 0:
		chartLive = true
		for i, sb := range v.rankChartBooks {
			rankPool = append(rankPool, v.magForSwimlaneBook(sb, i))
		}
	case v.multiSourceActive():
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
		if len(rankPool) == 0 {
			for _, m := range editorialShowcase {
				if matchFilter(m) {
					rankPool = append(rankPool, m)
				}
			}
			if len(rankPool) == 0 {
				rankPool = append(rankPool, editorialShowcase...)
			}
		}
	case len(remoteCat) > 0:
		rankPool = append(rankPool, remoteCat...)
	case len(remotePop) > 0:
		if v.rankTab == 1 && len(remoteRec) > 0 {
			rankPool = append(rankPool, remoteRec...)
		} else {
			rankPool = append(rankPool, remotePop...)
		}
	case len(aggMag) > 0:
		for _, m := range aggMag {
			if matchFilter(m) {
				rankPool = append(rankPool, m)
			}
		}
		if len(rankPool) == 0 {
			rankPool = append(rankPool, aggMag...)
		}
	default:
		for _, m := range editorialShowcase {
			if matchFilter(m) {
				rankPool = append(rankPool, m)
			}
		}
		if len(rankPool) == 0 {
			rankPool = append(rankPool, editorialShowcase...)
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
		sb := *m.Source
		fn = func() { v.acquireSourceBook(sb) }
		ic = "download"
		if v.isAcquiring(sb.SourceID, sb.BookURL) {
			label = "下载中…"
		} else {
			label = "下载"
		}
	}
	return
}

// home renders the fluid, floating-sheet macOS reading Home:
//   - Left floating rounded canvas with a book-aura Portrait Cover Hero, airy
//     pill filters, 3 open-breathing editorial bays, book table, and stream.
//   - Right floating companion Ranking panel separated by open space instead
//     of hard grid rules.
func (v *View) home() {
	p := v.pal
	hero, spread, table, stream, ranked := v.buildHomeLists()

	sheetShadow := s.BoxShadow{Y: 2, Blur: 14, Color: s.RGBA(0, 0, 0, .05)}
	if p.Dark {
		sheetShadow = s.BoxShadow{Y: 4, Blur: 22, Color: s.RGBA(0, 0, 0, .30)}
	}

	if len(hero) == 0 {
		ui.Column().Style(
			wide, grow, middle, s.Justify(s.Center), s.Gap(16),
			s.Radius(16), s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Line),
		).Children(func() {
			v.icon("book-open", 40, p.AccentInk)
			txt("书库还没有书", 22, p.Ink).Style(s.Font(design.Serif), s.FontWeight(s.Semibold))
			txt("拖入 EPUB / TXT / PDF 文件，或登录 Z-Library 插件开启书单推荐。", 13.5, p.Muted)
			gap(6)
			ui.Row().Style(s.Gap(10)).Children(func() {
				v.button("导入图书", "plus", true, v.Pick)
				v.button("配置 Z-Library", "globe", false, func() { v.OpenSettings(0) })
			})
		})
		return
	}

	heroIdx := v.heroIndex % len(hero)
	if heroIdx < 0 {
		heroIdx = 0
	}

	if v.narrow {
		v.homeNarrow(hero, heroIdx, spread, stream, ranked)
		return
	}

	railW := float32(304)
	if v.contentW >= 1140 {
		railW = 316
	}

	ui.Row().Style(wide, grow, s.MinHeight(0), s.Gap(10)).Children(func() {
		// Left Floating Editorial Reading Sheet
		ui.Column().Style(
			grow, s.Height(s.Fill), s.MinHeight(0),
			s.Radius(16), s.Overflow(s.Clip),
			s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Line),
			s.Shadow(sheetShadow),
		).Children(func() {
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
				ui.Column().Style(wide, s.Padding(18, 24, 52, 24), s.Gap(24)).Children(func() {
					v.homeFilterStrip()
					v.homePortraitHero(hero, heroIdx)
					v.homeReviewColumns(spread, 3)
					v.homeBookTable(table, 5)
					v.homeSourceSwimlanes()
					v.homeReadingStream(stream)
					v.homeFeedFooter()
				})
			})
		})

		// Right Floating Companion Ranking Panel
		ui.Column().Style(
			s.Width(railW), s.Height(s.Fill), s.NoShrink(true), s.MinHeight(0),
			s.Radius(16), s.Overflow(s.Clip),
			s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Line),
			s.Shadow(sheetShadow),
		).Children(func() {
			v.homeRankingRail(ranked, true)
		})
	})
}

func (v *View) homeNarrow(hero []magBook, heroIdx int, spread, stream, ranked []magBook) {
	p := v.pal
	featured := hero[heroIdx]
	ctaLabel, ctaIcon, ctaFn := v.magPrimaryCTA(featured)

	ui.Column().Style(
		wide, grow, s.MinHeight(0), s.Radius(16), s.Overflow(s.Clip),
		s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.Line),
	).Children(func() {
		ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
			ui.Column().Style(wide, s.Padding(16, 18, 36, 18), s.Gap(20)).Children(func() {
				v.homeFilterStrip()

				ui.Column().Style(
					wide, middle, s.Gap(14), s.Padding(18), s.Radius(18),
					s.BorderWidth(1), s.BorderColor(p.Line),
				).Draw(func(pa *ui.Painter, r ui.Rect) {
					v.drawHeroAura(pa, r, featured, 18)
				}).Children(func() {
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

				v.homeReviewColumns(spread, 1)
				v.homeSourceSwimlanes()
				v.homeReadingStream(stream)
				v.homeRankingRail(ranked, false)
			})
		})
	})
}

// drawHeroAura paints a whisper-soft dynamic ambient atmosphere derived from
// the active book's own cover color so switching books softly shifts the mood.
func (v *View) drawHeroAura(pa *ui.Painter, r ui.Rect, m magBook, radius float32) {
	p := v.pal
	amb := m.ambientColor()
	acc := m.accentColor()
	pa.Clip(r, radius, func() {
		baseWash := p.Layer
		if p.Dark {
			baseWash = s.Hex("#1A1A20")
		}
		pa.Fill(r, baseWash, radius)

		// Soft primary aura centered directly behind the tall portrait book cover
		topAlpha := float32(.16)
		midAlpha := float32(.07)
		if p.Dark {
			topAlpha = .26
			midAlpha = .11
		}
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .50, Y: .48},
			Radius: max(r.W, r.H) * .56,
			Stops: []ui.GradientStop{
				{Color: amb.Alpha(topAlpha), At: 0},
				{Color: acc.Alpha(midAlpha), At: .48},
				{Color: s.Transparent, At: 1},
			},
		}, 0)

		// Subtle corner glow for organic depth
		cornerAlpha := float32(.09)
		if p.Dark {
			cornerAlpha = .14
		}
		pa.FillRadialGradient(r, ui.RadialGradient{
			Center: ui.Point{X: .16, Y: .18},
			Radius: max(r.W, r.H) * .42,
			Stops: []ui.GradientStop{
				{Color: acc.Alpha(cornerAlpha), At: 0},
				{Color: s.Transparent, At: 1},
			},
		}, 0)
	})
}

// homeFilterStrip renders the unified in-sheet navigation bar:
//   - Left: Channel segmented pill (全部 | 出版 | 网文) + Grouped Category Popover
//     trigger (分类 ▾) + 4 contextual quick-pick pills for instant 1-click access.
//   - Right: Inline command search capsule (⌘K).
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

	ui.Row().DragWindow().Style(wide, middle, s.Gap(8), s.Wrap(true)).Children(func() {
		// Channel segmented capsule: 全部 | 出版 | 网文
		ui.Row().Style(
			s.Height(30), s.Padding(3), s.Radius(15), middle, s.Gap(2),
			s.Background(p.Layer),
		).Children(func() {
			for _, ch := range []struct{ id, label string }{{"", "全部"}, {"publish", "出版"}, {"webnovel", "网文"}} {
				c := ch
				active := v.homeChannel == c.id
				bg := s.Transparent
				fg := p.Muted
				w := s.Regular
				if active {
					bg = p.Base
					if p.Dark {
						bg = p.Elevated
					}
					fg = p.Ink
					w = s.Semibold
				}
				action(c.label, func() { v.selectHomeChannel(c.id) }).Style(
					s.Height(24), s.PaddingX(11), s.Radius(12), middle,
					s.Background(bg),
				).Children(func() {
					txt(c.label, 12, fg).Style(s.FontWeight(w))
				})
			}
		})

		// Grouped Category Popover trigger (分类 ▾ or active category badge)
		catLabel := "分类"
		catBg := p.Layer
		catFg := p.Ink
		catBorder := p.Line
		if v.homeCategory != "" {
			catLabel = v.homeCategory
			catBg = p.Accent.Alpha(.13)
			catFg = p.AccentInk
			catBorder = p.Accent.Alpha(.28)
		} else if v.categoryPickerOpen {
			catBg = p.Elevated
			catBorder = p.LineStrong
		}
		action("打开分类", func() {
			v.categoryPickerOpen = !v.categoryPickerOpen
			v.changed()
		}).Style(
			s.Height(30), s.PaddingX(11), s.Radius(15), middle, s.Gap(5),
			s.Background(catBg), s.BorderWidth(1), s.BorderColor(catBorder),
			s.Hover(s.BorderColor(p.LineStrong)),
		).Children(func() {
			v.icon("layout-grid", 13, catFg)
			txt(catLabel, 12, catFg).Style(s.FontWeight(s.Semibold))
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
					s.Height(30), s.PaddingX(10), s.Radius(15), middle, s.Gap(5),
					s.Background(p.Accent.Alpha(.13)), s.BorderWidth(1), s.BorderColor(p.Accent.Alpha(.28)),
					s.Hover(s.Background(p.Accent.Alpha(.20))),
				).Children(func() {
					txt(chipLabel, 12, p.AccentInk).Style(s.FontWeight(s.Semibold))
					v.icon("x", 11, p.AccentInk)
				})
			}
		}

		// 4 contextual quick-pick chips for zero-friction browsing
		if !v.narrow {
			ui.Row().Style(middle, s.Gap(4)).Children(func() {
				for _, cat := range quickCats {
					c := cat
					active := v.homeCategory == c.id
					fg := p.Muted
					bg := s.Transparent
					w := s.Regular
					if active {
						fg = p.Base
						bg = p.Ink
						w = s.Semibold
					}
					action(c.label, func() {
						if active {
							v.selectHomeCategory("", "")
						} else {
							v.selectHomeCategory(c.id, c.channel)
						}
					}).Style(
						s.Height(28), s.PaddingX(10), s.Radius(14), middle,
						s.Background(bg), s.Hover(s.Background(p.Layer)),
					).Children(func() {
						txt(c.label, 12, fg).Style(s.FontWeight(w))
					})
				}
			})
		}

		ui.Spacer()

		// Inline capsule command search living directly inside the main sheet
		searchW := min(float32(256), max(float32(170), v.contentW*.22))
		searchBg := p.Layer
		if p.Dark {
			searchBg = p.Elevated
		}
		searchHint := "搜索书名、正文、Z-Library"
		if v.multiSourceActive() {
			searchHint = "搜索书名、正文、全部书源"
		}
		action("全局搜索", v.Commands).Style(
			s.Width(searchW), s.Height(30), s.Radius(15), s.PaddingX(12), s.Gap(7), middle,
			s.Background(searchBg), s.BorderWidth(1), s.BorderColor(p.Line),
			s.Hover(s.BorderColor(p.LineStrong)),
		).Children(func() {
			v.icon("search", 13.5, p.Muted)
			txt(searchHint, 11.5, p.Subtle).Style(grow)
			ui.Box().Style(s.Padding(1, 5), s.Radius(5), s.Background(p.Base)).Children(func() {
				txt("⌘K", 10, p.Subtle).Style(s.Font(design.Roman), s.FontWeight(s.Medium))
			})
		})
	})
}

// homeCategoryPopover displays a crisp grouped category chooser (出版图书 + 网络小说)
// floating cleanly below the header so 13+ genres never clutter the main bar.
func (v *View) homeCategoryPopover() {
	p := v.pal
	leftOff := v.sidebarWidth() + 26
	if v.sidebarWidth() == 0 {
		leftOff = 24
	}
	popW := min(float32(436), v.w-leftOff-20)
	popShadow := s.BoxShadow{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, .14)}
	if p.Dark {
		popShadow = s.BoxShadow{Y: 14, Blur: 36, Color: s.RGBA(0, 0, 0, .48)}
	}

	// Transparent click-outside catcher
	ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, .06))).OnClick(func() {
		v.categoryPickerOpen = false
		v.changed()
	})

	ui.Column().Style(
		s.Position(s.Absolute), s.Top(60), s.Left(leftOff), s.Width(popW),
		s.Padding(16, 18), s.Radius(16), s.Gap(14),
		s.Background(p.Base), s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.Shadow(popShadow),
	).Children(func() {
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
}

// homePortraitHero frames the tall, uncropped vertical portrait book cover inside
// a soft book-tinted ambient stage surrounded by wrapped editorial text & queue.
func (v *View) homePortraitHero(hero []magBook, idx int) {
	p := v.pal
	featured := hero[idx]
	total := len(hero)
	ctaLabel, ctaIcon, ctaFn := v.magPrimaryCTA(featured)

	coverW := float32(204)
	coverH := float32(298)
	if v.contentW < 1040 {
		coverW = 180
		coverH = 264
	}

	badgeBg := featured.ambientColor().Alpha(.12)
	badgeFg := p.AccentInk
	if p.Dark {
		badgeBg = featured.accentColor().Alpha(.18)
	}

	quoteBg := p.Base.Alpha(.72)
	rowBg := p.Base.Alpha(.54)
	rowHover := p.Base
	if p.Dark {
		quoteBg = p.Elevated.Alpha(.62)
		rowBg = p.Elevated.Alpha(.42)
		rowHover = p.Elevated
	}

	ui.Row().Style(
		wide, s.Padding(22, 24), s.Radius(18), s.Gap(22), s.Align(s.Stretch),
		s.BorderWidth(1), s.BorderColor(p.Line),
	).Draw(func(pa *ui.Painter, r ui.Rect) {
		v.drawHeroAura(pa, r, featured, 18)
	}).Children(func() {
		// LEFT WRAP COLUMN: Soft pill kicker, Serif title & subtitle, synopsis & tactile CTAs
		ui.Column().Style(s.Grow(1.12), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Gap(14)).Children(func() {
			ui.Column().Style(wide, s.Gap(10)).Children(func() {
				ui.Row().Style(middle, s.Gap(6)).Children(func() {
					ui.Box().Style(
						s.Height(23), s.PaddingX(10), s.Radius(12), middle,
						s.Background(badgeBg),
					).Children(func() {
						txt(featured.Category+" · "+featured.Badge, 11, badgeFg).Style(s.FontWeight(s.Semibold))
					})
				})

				action(featured.Title, ctaFn).Style(wide, s.Justify(s.Start)).Children(func() {
					ui.Text(featured.Title).Style(
						wide, s.Font(design.Serif), s.FontSize(28), s.FontWeight(s.Semibold),
						s.TextColor(p.Ink), s.LineHeight(1.22), s.MaxLines(2),
					)
				})

				if subline := strings.TrimPrefix(featured.Headline, featured.Title+"："); subline != "" && subline != featured.Title {
					ui.Text(subline).Style(
						wide, s.Font(design.Serif), s.FontSize(14),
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
						s.LineHeight(1.68), s.MaxLines(4),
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

		// CENTER STAGE: Uncropped Vertical Portrait Book Cover floating over its own ambient aura
		ui.Column().Style(s.Width(coverW+8), s.NoShrink(true), middle, s.Gap(12)).Children(func() {
			v.magCover(featured, coverW, coverH, 8, true, ctaFn)
			if total > 1 {
				v.heroCarouselPager(total, idx)
			}
		})

		// RIGHT WRAP COLUMN: Soft Quote Card + Tactile Vertical-Cover Carousel Queue
		ui.Column().Style(s.Grow(0.96), s.MinWidth(0), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
			// Upper floating soft quote surface
			ui.Column().Style(
				wide, s.Padding(12, 14), s.Radius(13), s.Gap(8),
				s.Background(quoteBg), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				txt("书摘", 10.5, p.Subtle).Style(s.FontWeight(s.Semibold), s.LetterSpacing(.5))
				quote := featured.PullQuote
				if quote == "" {
					quote = featured.EditorNote
				}
				if quote != "" {
					ui.Row().Style(wide, s.Gap(10), s.Align(s.Stretch)).Children(func() {
						barCol := featured.ambientColor().Alpha(.72)
						if p.Dark {
							barCol = featured.accentColor().Alpha(.82)
						}
						ui.Box().Style(s.Width(3), s.Height(s.Fill), s.Radius(2), s.Background(barCol), s.NoShrink(true))
						ui.Text("“"+quote+"”").Style(
							grow, s.Font(design.Serif), s.FontSize(13.5),
							s.TextColor(p.Ink), s.LineHeight(1.58), s.MaxLines(3),
						)
					})
				}
				if featured.EditorNote != "" && featured.EditorNote != quote {
					ui.Text(featured.EditorNote).Style(
						wide, s.FontSize(11.5), s.TextColor(p.Muted),
						s.LineHeight(1.54), s.MaxLines(2),
					)
				}
			})

			// Lower interactive portrait-cover queue
			if total > 1 {
				ui.Column().Style(wide, s.Gap(6)).Children(func() {
					ui.Row().Style(wide, middle, s.PaddingX(4)).Children(func() {
						txt("今日推荐", 11, p.Subtle).Style(s.FontWeight(s.Semibold), s.LetterSpacing(.4))
						ui.Spacer()
						txt(fmt.Sprintf("%02d / %02d", idx+1, total), 11, p.Subtle).Style(s.Font(design.Roman))
					})

					shown := 0
					for offset := 1; offset < total && shown < 3; offset++ {
						slideIdx := (idx + offset) % total
						slide := hero[slideIdx]
						targetIdx := slideIdx
						shown++
						action("切换到 "+slide.Title, func() {
							v.heroIndex = targetIdx
							v.changed()
						}).Style(
							wide, s.Height(52), s.Padding(4, 8), s.Radius(11), s.Gap(10),
							middle, s.Justify(s.Start),
							s.Background(rowBg), s.BorderWidth(1), s.BorderColor(p.Line),
							s.Hover(s.Background(rowHover), s.Translate(0, -1)),
						).Children(func() {
							v.magCover(slide, 30, 42, 3.5, false, nil)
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
	pillBg := p.Base.Alpha(.86)
	if p.Dark {
		pillBg = p.Elevated.Alpha(.86)
	}
	ui.Row().Style(
		middle, s.Gap(8), s.Padding(3, 6), s.Radius(16),
		s.Background(pillBg), s.BorderWidth(1), s.BorderColor(p.Line),
	).Children(func() {
		navBtn := func(tip, ic string, step int) {
			action(tip, func() {
				v.heroIndex = (idx + step + total) % total
				v.changed()
			}).Tooltip(tip).Style(
				s.Size(22), s.Radius(11), middle, s.Justify(s.Center),
				s.Hover(s.Background(p.Layer)),
			).Children(func() {
				v.icon(ic, 12, p.Muted)
			})
		}
		navBtn("上一本封面", "chevron-left", -1)
		ui.Row().Style(middle, s.Gap(5)).Children(func() {
			for i := range total {
				slideIdx := i
				active := slideIdx == idx
				w := float32(5)
				col := p.Ink.Alpha(.20)
				if active {
					w = 15
					col = p.Ink
				}
				action(fmt.Sprintf("封面 %d", slideIdx+1), func() {
					v.heroIndex = slideIdx
					v.changed()
				}).Style(s.Padding(4, 1), middle).Children(func() {
					ui.Box().Style(s.Width(w), s.Height(5), s.Radius(3), s.Background(col))
				})
			}
		})
		navBtn("下一本封面", "chevron-right", 1)
	})
}

// homeReviewColumns renders 3 soft-breathing rounded editorial bays (no stiff ruler grid).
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

	ui.Column().Style(wide, s.Gap(14)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			txt("精选推荐", 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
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

		ui.Row().Style(wide, s.Gap(14), s.Align(s.Stretch)).Children(func() {
			for _, item := range visible {
				m := item
				bayBg := p.Layer.Alpha(.72)
				if p.Dark {
					bayBg = p.Layer.Alpha(.78)
				}
				ui.Column().Style(
					grow, s.Gap(10), s.Padding(14), s.Radius(14),
					s.Background(bayBg), s.BorderWidth(1), s.BorderColor(p.Line),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(p.Layer), s.BorderColor(p.LineStrong), s.Translate(0, -2)),
				).OnClick(func() { v.openMagBook(m) }).Children(func() {
					ui.Row().Style(wide, s.Gap(12), s.Align(s.Start)).Children(func() {
						v.magCover(m, 76, 112, 5, false, nil)
						ui.Column().Style(grow, s.Gap(5)).Children(func() {
							ui.Row().Style(middle).Children(func() {
								ui.Box().Style(
									s.Height(20), s.PaddingX(8), s.Radius(10), middle,
									s.Background(m.ambientColor().Alpha(.12)),
								).Children(func() {
									txt(m.Category, 10.5, p.AccentInk).Style(s.FontWeight(s.Semibold))
								})
							})
							ui.Text(m.Title).Style(
								wide, s.Font(design.Serif), s.FontSize(16), s.FontWeight(s.Semibold),
								s.TextColor(p.Ink), s.LineHeight(1.26), s.MaxLines(2),
							)
							txt(m.Author, 11.5, p.Muted).Style(wide)
							txt(m.Score+" · "+m.ReadTime, 11, p.Subtle).Style(wide)
						})
					})
					if m.Description != "" {
						ui.Text(m.Description).Style(
							wide, s.FontSize(12.5), s.TextColor(p.Muted),
							s.LineHeight(1.62), s.MaxLines(3),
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
						ui.Box().Style(
							s.Height(22), s.PaddingX(8), s.Radius(11), middle,
							s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
						).Children(func() {
							txt("暂时不可用", 11, p.Muted).Style(s.FontWeight(s.Medium))
						})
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
						wide, s.Padding(10, 14), s.Radius(12), middle, s.Gap(10),
						s.Background(p.Layer.Alpha(.65)), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						txt("登录后自动同步此书源内容，不影响其他书源展示。", 12, p.Muted).Style(grow)
						v.compactButton("前往登录", "arrow-right", false, func() { v.OpenSettings(0) })
					})
				} else if lane.Error != "" {
					ui.Row().Style(
						wide, s.Padding(10, 14), s.Radius(12), middle, s.Gap(10),
						s.Background(p.Layer.Alpha(.50)), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						txt("此书源暂时不可用，其他书源内容已正常展示。", 12, p.Muted).Style(grow)
					})
				}
			})
		}
	})
}

// homeReadingStream renders the continuous scrollable discovery list ("更多推荐").
func (v *View) homeReadingStream(items []magBook) {
	p := v.pal
	if len(items) == 0 {
		return
	}
	visible := items[:min(len(items), 12)]
	ui.Column().Style(wide, s.Gap(12), s.Padding(6, 0, 0, 0)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			txt("更多推荐", 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			txt(fmt.Sprintf("共 %d 本", len(visible)), 11.5, p.Subtle)
		})

		ui.Column().Style(wide, s.Gap(8)).Children(func() {
			for _, item := range visible {
				m := item
				quickLabel, quickIcon, quickFn := v.magPrimaryCTA(m)
				ui.Row().Style(
					wide, s.Padding(14, 14), s.Radius(14), s.Gap(18), s.Align(s.Start),
					s.Background(p.Layer.Alpha(.55)), s.BorderWidth(1), s.BorderColor(p.Line),
					s.Cursor(s.CursorPointer),
					s.Hover(s.Background(p.Layer), s.BorderColor(p.LineStrong)),
				).OnClick(func() { v.openMagBook(m) }).Children(func() {
					v.magCover(m, 80, 118, 5.5, true, func() { v.openMagBook(m) })
					ui.Column().Style(grow, s.Gap(5)).Children(func() {
						ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
							ui.Box().Style(
								s.Height(20), s.PaddingX(8), s.Radius(10), middle,
								s.Background(m.ambientColor().Alpha(.12)),
							).Children(func() {
								txt(m.Category+" · "+m.Badge, 10.5, p.AccentInk).Style(s.FontWeight(s.Semibold))
							})
							ui.Spacer()
							txt(m.Score, 11.5, p.Ink).Style(s.FontWeight(s.Semibold))
						})
						titleLine := m.Title
						if m.Headline != "" && m.Headline != m.Title {
							titleLine = m.Title + " — " + m.Headline
						}
						ui.Text(titleLine).Style(
							wide, s.Font(design.Serif), s.FontSize(16.5), s.FontWeight(s.Semibold),
							s.TextColor(p.Ink), s.LineHeight(1.34), s.MaxLines(2),
						)
						txt(m.Author+"  ·  "+m.Year+"  ·  "+m.Format+"  "+m.Size, 11.5, p.Subtle).Style(wide)
						if m.Description != "" {
							ui.Text(m.Description).Style(
								wide, s.FontSize(13), s.TextColor(p.Muted),
								s.LineHeight(1.62), s.MaxLines(2),
							)
						}
						gap(2)
						ui.Row().Style(middle).Children(func() {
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
		ui.Row().Style(wide, s.Justify(s.Center), s.Padding(8, 0)).Children(func() {
			v.compactButton(label, "sync", false, v.loadMoreZLibraryFeed)
		})
		return
	}
	ui.Row().Style(
		wide, s.Padding(16, 18), s.Radius(14), middle, s.Gap(14),
		s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
	).Children(func() {
		v.icon("globe", 24, p.AccentInk)
		ui.Column().Style(grow, s.Gap(3)).Children(func() {
			txt("连接 Z-Library 插件，同步实时推荐流与全站一键下载", 13.5, p.Ink).Style(s.FontWeight(s.Semibold))
			txt("已自动内置安装 noctua.zlibrary 沙箱插件，登录后首页将自动刷新实时书单。", 12, p.Muted).Style(wide)
		})
		v.compactButton("登录 Z-Library", "arrow-right", true, func() { v.OpenSettings(0) })
	})
}

// homeRankingRail renders the floating companion right Ranking panel.
// In single-source mode (<= 1 visible home source), it keeps the exact 4-tab
// 热门 / 推荐 / 新书 / 口碑 layout untouched. In multi-source mode (>= 2 visible
// home sources), it adds a lightweight source selector and dynamically renders
// the active source's declared chart tabs.
func (v *View) homeRankingRail(ranked []magBook, scrollable bool) {
	p := v.pal
	pl, hasZlib := v.zlibraryPlugin()
	multi := v.multiSourceActive()
	visSources := v.visibleHomeSources()
	activeSrc, hasActiveSrc := v.activeRankSource()

	rankTitle := "排行榜"
	if v.homeCategory != "" {
		rankTitle = v.homeCategory + " · 排行榜"
	} else if v.homeChannel == "publish" {
		rankTitle = "出版 · 排行榜"
	} else if v.homeChannel == "webnovel" {
		rankTitle = "网文 · 排行榜"
	}

	ui.Column().Style(wide, grow, s.MinHeight(0), s.Background(p.Base)).Children(func() {
		// Header Row 1: Title + optional source cycle pill (4+ sources) + optional 总榜 / refresh
		ui.Row().Style(wide, s.Padding(16, 16, 8, 16), middle, s.Gap(6)).Children(func() {
			txt(rankTitle, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			if multi && len(visSources) > 3 && hasActiveSrc {
				action("切换榜单书源 "+activeSrc.Name, func() {
					nextIdx := 0
					for i, src := range visSources {
						if src.ID == activeSrc.ID {
							nextIdx = (i + 1) % len(visSources)
							break
						}
					}
					v.selectRankSource(visSources[nextIdx].ID)
				}).Style(
					s.Height(24), s.PaddingX(8), s.Radius(12), middle, s.Gap(4),
					s.Background(p.Accent.Alpha(.12)), s.Hover(s.Background(p.Accent.Alpha(.20))),
				).Children(func() {
					txt(activeSrc.Name, 11, p.AccentInk).Style(s.FontWeight(s.Semibold))
					v.icon("chevron-down", 10.5, p.AccentInk)
				})
			}
			if v.homeCategory != "" || v.homeChannel != "" {
				action("全部总榜", func() { v.selectHomeChannel("") }).Style(
					s.Height(24), s.PaddingX(8), s.Radius(12), middle,
					s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					txt("总榜", 11, p.Muted).Style(s.FontWeight(s.Medium))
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

		// Multi-source inline 1-click source switcher when 2–3 home sources exist
		if multi && len(visSources) <= 3 {
			ui.Box().Style(wide, s.Padding(0, 14, 8, 14)).Children(func() {
				ui.Row().Style(wide, middle, s.Gap(6), s.Wrap(true)).Children(func() {
					for _, item := range visSources {
						src := item
						active := hasActiveSrc && activeSrc.ID == src.ID
						fg, bg, border := p.Muted, p.Layer, p.Line
						w := s.Medium
						if active {
							fg = p.AccentInk
							bg = p.Accent.Alpha(.13)
							border = p.Accent.Alpha(.28)
							w = s.Semibold
						}
						action("榜单书源 "+src.Name, func() { v.selectRankSource(src.ID) }).Style(
							s.Height(25), s.PaddingX(10), s.Radius(12.5), middle,
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Hover(s.BorderColor(p.LineStrong)),
						).Children(func() {
							txt(src.Name, 11.5, fg).Style(s.FontWeight(w))
						})
					}
				})
			})
		}

		// Header Row 2: Chart tabs (dynamic per source in multi-source mode; fixed 4-tab in single-source mode)
		if multi {
			charts := v.activeRankCharts()
			activeChartID := v.effectiveRankChartID()
			if len(charts) > 1 {
				ui.Box().Style(wide, s.Padding(0, 14, 10, 14)).Children(func() {
					ui.Row().Style(
						wide, s.Height(30), s.Padding(3), s.Radius(12), middle, s.Gap(2),
						s.Background(p.Layer),
					).Children(func() {
						for _, item := range charts[:min(5, len(charts))] {
							ch := item
							active := activeChartID == ch.ID
							bg := s.Transparent
							fg := p.Muted
							w := s.Regular
							if active {
								bg = p.Base
								if p.Dark {
									bg = p.Elevated
								}
								fg = p.Ink
								w = s.Semibold
							}
							action(ch.Name, func() { v.selectRankChart(ch.ID) }).Style(
								grow, s.Height(24), s.Radius(9), middle, s.Justify(s.Center),
								s.Background(bg),
							).Children(func() {
								txt(ch.Name, 11.5, fg).Style(s.FontWeight(w))
							})
						}
					})
				})
			} else if len(charts) == 1 {
				ui.Row().Style(wide, s.Padding(0, 16, 8, 16), middle, s.Gap(6)).Children(func() {
					txt(charts[0].Name, 11.5, p.Subtle).Style(s.FontWeight(s.Semibold))
					if hasActiveSrc {
						txt("·  "+activeSrc.Name, 11, p.Subtle)
					}
				})
			}
		} else {
			ui.Box().Style(wide, s.Padding(0, 14, 10, 14)).Children(func() {
				ui.Row().Style(
					wide, s.Height(30), s.Padding(3), s.Radius(12), middle, s.Gap(2),
					s.Background(p.Layer),
				).Children(func() {
					for idx, label := range []string{"热门", "推荐", "新书", "口碑"} {
						i := idx
						active := v.rankTab == i
						bg := s.Transparent
						fg := p.Muted
						w := s.Regular
						if active {
							bg = p.Base
							if p.Dark {
								bg = p.Elevated
							}
							fg = p.Ink
							w = s.Semibold
						}
						action(label, func() { v.rankTab = i; v.changed() }).Style(
							grow, s.Height(24), s.Radius(9), middle, s.Justify(s.Center),
							s.Background(bg),
						).Children(func() {
							txt(label, 11.5, fg).Style(s.FontWeight(w))
						})
					}
				})
			})
		}

		// Soft Z-Library companion chip (single-source mode or when Z-Library is active rank source)
		showZlibChip := hasZlib && (!multi || (hasActiveSrc && activeSrc.ID == zlibraryPluginID))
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
			ui.Box().Style(wide, s.Padding(0, 14, 10, 14)).Children(func() {
				action(statusText, func() { v.OpenSettings(0) }).Style(
					wide, s.Height(32), s.PaddingX(11), s.Radius(11), middle, s.Gap(7),
					s.Background(p.Layer),
					s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					ui.Box().Style(s.Size(6), s.Radius(3), s.Background(dotCol))
					txt(statusText, 11, p.Muted).Style(grow)
					txt(btnText, 11, p.AccentInk).Style(s.FontWeight(s.Semibold))
				})
			})
		}

		renderRows := func() {
			ui.Column().Style(wide, s.Padding(2, 10, 24, 10), s.Gap(3)).Children(func() {
				for i, item := range ranked[:min(len(ranked), 14)] {
					m := item
					rankCol := p.Subtle
					rankBg := s.Transparent
					if i < 3 {
						rankCol = p.AccentInk
						rankBg = p.Accent.Alpha(.11)
					}

					action(m.Title, func() { v.openMagBook(m) }).Style(
						wide, s.Height(62), s.PaddingX(8), s.Radius(11), s.Gap(10),
						middle, s.Justify(s.Start),
						s.Hover(s.Background(p.Layer), s.Translate(0, -1)),
					).Children(func() {
						ui.Box().Style(
							s.Size(22), s.Radius(7), middle, s.Justify(s.Center),
							s.Background(rankBg), s.NoShrink(true),
						).Children(func() {
							txt(fmt.Sprintf("%02d", i+1), 11, rankCol).Style(s.Font(design.Roman), s.FontWeight(s.Semibold))
						})
						v.magCover(m, 32, 46, 4, false, nil)
						ui.Column().Style(grow, s.Gap(2)).Children(func() {
							txt(m.Title, 13, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
							txt(m.Author+" · "+m.Category, 11, p.Muted).Style(wide)
						})
						ui.Column().Style(s.Align(s.End), s.Gap(2), s.NoShrink(true)).Children(func() {
							txt(m.Score, 11.5, p.Ink).Style(s.FontWeight(s.Semibold))
							txt(m.Format, 10, p.Subtle).Style(s.Font(design.Roman))
						})
					})
				}
			})
		}

		if scrollable {
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderRows)
		} else {
			renderRows()
		}
	})
}

func (v *View) bookCardGrid(books []model.Book, availW float32) {
	p := v.pal
	cols := max(2, int((availW+16)/182))
	gutter := float32(16)
	cardW := (availW - float32(cols-1)*gutter) / float32(cols)
	coverW := min(float32(114), cardW-36)

	ui.Row().Style(wide, s.Gap(gutter-.1), s.Wrap(true)).Children(func() {
		for _, b := range books {
			book := b
			prog := percent(book)
			ui.Column().Style(
				s.Width(cardW), s.Radius(14), s.Overflow(s.Clip),
				s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
				s.Hover(s.BorderColor(p.LineStrong), s.Translate(0, -2)),
			).Children(func() {
				ui.Column().Style(
					wide, s.Height(186), middle, s.Justify(s.Center),
				).Draw(func(pa *ui.Painter, r ui.Rect) {
					alpha := float32(.15)
					if !p.Dark {
						alpha = .08
					}
					pa.FillGradient(r, ui.LinearGradient{
						From:  design.Ambient(book).Alpha(alpha),
						To:    p.Layer,
						Angle: 180,
					}, 0)
				}).OnClick(func() { v.Open(book, nil) }).Children(func() {
					v.cover(book, coverW, func() { v.Open(book, nil) })
				})

				ui.Column().Style(wide, s.Padding(10, 12, 12, 12), s.Gap(3)).OnClick(func() {
					v.detail = &book
					v.changed()
				}).Children(func() {
					txt(book.Title, 13.5, p.Ink).Style(wide, s.FontWeight(s.Semibold))
					txt(by(book), 11.5, p.Muted).Style(wide)
					gap(3)
					ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
						ui.Box().Style(grow, s.Height(3)).Draw(func(pa *ui.Painter, r ui.Rect) {
							pa.Fill(r, p.Ink.Alpha(.10), 2)
							if prog > 0 {
								r.W *= float32(min(100, prog) / 100)
								r.W = max(5, r.W)
								pa.Fill(r, p.Accent, 2)
							}
						})
						label := "未读"
						if book.Progress != nil {
							label = fmt.Sprintf("%.0f%%", prog)
						}
						txt(label, 10.5, p.Subtle)
					})
				})
			})
		}
	})
}

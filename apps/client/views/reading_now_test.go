package views

import (
	"slices"
	"testing"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/source"
)

func sampleSourceCatalog() []model.SourceBook {
	return []model.SourceBook{
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:1", Title: "三体", Authors: []string{"刘慈欣"}, Channel: "publish", Format: "epub", LatestChapter: "9.5★", Description: "地球往事三部曲开篇，描绘文明与宇宙法则。", Tags: []string{"科幻", "2008"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:2", Title: "人类简史", Authors: []string{"尤瓦尔·赫拉利"}, Channel: "publish", Format: "epub", LatestChapter: "9.1★", Description: "从认知革命到科学革命的人类演进脉络。", Tags: []string{"历史", "2014"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:3", Title: "银河帝国：基地", Authors: []string{"艾萨克·阿西莫夫"}, Channel: "publish", Format: "epub", LatestChapter: "9.3★", Description: "心理史学预言银河帝国的兴衰与重建。", Tags: []string{"科幻", "1951"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:4", Title: "设计心理学", Authors: []string{"唐·诺曼"}, Channel: "publish", Format: "epub", LatestChapter: "8.9★", Description: "好设计藏在直觉与反馈的细节之中。", Tags: []string{"设计", "2015"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:5", Title: "诡秘之主", Authors: []string{"爱潜水的乌贼"}, Channel: "webnovel", Format: "txt", LatestChapter: "9.6★", Description: "蒸汽与机械的浪潮中，谁能触及非凡？", Tags: []string{"玄幻", "2020"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:6", Title: "宿命之环", Authors: []string{"爱潜水的乌贼"}, Channel: "webnovel", Format: "txt", LatestChapter: "9.2★", Description: "因蒂斯雾气里的命运齿轮再次转动。", Tags: []string{"玄幻", "2023"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:7", Title: "凡人修仙传", Authors: []string{"忘语"}, Channel: "webnovel", Format: "txt", LatestChapter: "9.4★", Description: "一介山村少年以凡人之躯踏上漫漫仙途。", Tags: []string{"仙侠", "2013"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:8", Title: "白夜行", Authors: []string{"东野圭吾"}, Channel: "publish", Format: "epub", LatestChapter: "9.2★", Description: "漫长黑夜里彼此守望的命运轨迹。", Tags: []string{"悬疑", "2017"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:9", Title: "沉思录", Authors: []string{"马可·奥勒留"}, Channel: "publish", Format: "epub", LatestChapter: "9.0★", Description: "罗马帝国君王写给自己的理性自省笔记。", Tags: []string{"哲学", "2019"}},
		{SourceID: zlibraryPluginID, SourceName: "Z-Library", BookURL: "z:10", Title: "雪中悍刀行", Authors: []string{"烽火戏诸侯"}, Channel: "webnovel", Format: "txt", LatestChapter: "9.3★", Description: "江湖庙堂交错下的纵马高歌。", Tags: []string{"玄幻", "2016"}},
	}
}

func TestEmptyViewHasZeroMockContent(t *testing.T) {
	v := &View{}
	hero, spread, table, stream, ranked := v.buildHomeLists()
	if len(hero) != 0 || len(spread) != 0 || len(table) != 0 || len(stream) != 0 || len(ranked) != 0 {
		t.Fatalf("empty view must never fabricate lists: hero=%d spread=%d table=%d stream=%d ranked=%d",
			len(hero), len(spread), len(table), len(stream), len(ranked))
	}
	sh, sq, sf, sr := v.buildHomeShowcase()
	if len(sh) != 0 || len(sq) != 0 || len(sf) != 0 || len(sr) != 0 {
		t.Fatalf("empty view must never fabricate showcase pools: hero=%d quotes=%d featured=%d reading=%d",
			len(sh), len(sq), len(sf), len(sr))
	}
}

func TestBuildHomeListsExcludesLocalBooksFromRanking(t *testing.T) {
	catalog := sampleSourceCatalog()
	v := &View{
		zlibRec: catalog,
		zlibPop: catalog,
	}
	v.Books = []model.Book{
		{ID: "b1", Title: "逍遥游", Authors: []string{"庄子"}},
		{ID: "b2", Title: "赤壁赋", Authors: []string{"东坡居士"}},
	}

	for _, tab := range []int{0, 1, 2, 3} {
		for _, ch := range []string{"", "publish", "webnovel"} {
			for _, src := range []string{"", "zlib", "local"} {
				v.rankTab = tab
				v.homeChannel = ch
				v.homeSource = src
				_, _, _, _, ranked := v.buildHomeLists()
				if len(ranked) == 0 {
					t.Fatalf("tab=%d ch=%q src=%q: expected non-empty ranking list", tab, ch, src)
				}
				for _, m := range ranked {
					if m.isLocal() || m.Title == "逍遥游" || m.Title == "赤壁赋" {
						t.Fatalf("tab=%d ch=%q src=%q: local book %q must not appear in ranking", tab, ch, src, m.Title)
					}
					if ch != "" && m.channelName() != ch {
						t.Fatalf("tab=%d ch=%q: unexpected book %q from channel %q", tab, ch, m.Title, m.channelName())
					}
				}
			}
		}
	}
}

func TestBuildHomeListsCategorySyncsRanking(t *testing.T) {
	catalog := sampleSourceCatalog()
	v := &View{
		homeChannel:  "webnovel",
		homeCategory: "玄幻",
		rankTab:      3,
		zlibRec:      catalog,
		zlibPop:      catalog,
	}
	_, spread, _, _, ranked := v.buildHomeLists()
	if len(spread) == 0 || len(ranked) == 0 {
		t.Fatalf("expected webnovel 玄幻 books, got spread=%d ranked=%d", len(spread), len(ranked))
	}
	for _, m := range ranked {
		if m.Category != "玄幻" {
			t.Fatalf("expected only 玄幻 in synced ranking, got %q (%q)", m.Title, m.Category)
		}
	}
}

func TestHomeBlocksAreStrictlyIndependent(t *testing.T) {
	catalog := sampleSourceCatalog()
	v := &View{
		zlibRec: catalog,
		zlibPop: catalog,
	}
	v.Books = []model.Book{
		{ID: "b1", Title: "逍遥游", Authors: []string{"庄子"}},
		{ID: "b2", Title: "赤壁赋", Authors: []string{"东坡居士"}},
	}

	titles := func(list []magBook) []string {
		out := make([]string, len(list))
		for i, m := range list {
			out[i] = m.Title
		}
		return out
	}
	quoteTexts := func(list []homeQuote) []string {
		out := make([]string, len(list))
		for i, q := range list {
			out[i] = q.Quote
		}
		return out
	}

	h0, q0, f0, r0 := v.buildHomeShowcase()
	if len(h0) < 3 || len(q0) < 3 || len(f0) < 8 || len(r0) < 6 {
		t.Fatalf("expected rich independent pools: hero=%d quotes=%d featured=%d reading=%d", len(h0), len(q0), len(f0), len(r0))
	}

	// Mutating heroIndex, quoteIndex, featuredPage, or store filters must NEVER alter any sibling block's pool.
	v.heroIndex = 2
	v.quoteIndex = 3
	v.featuredPage = 2
	v.homeChannel = "webnovel"
	v.homeCategory = "玄幻"

	h1, q1, f1, r1 := v.buildHomeShowcase()
	if !slices.Equal(titles(h0), titles(h1)) {
		t.Fatalf("hero pool mutated: %v vs %v", titles(h0), titles(h1))
	}
	if !slices.Equal(quoteTexts(q0), quoteTexts(q1)) {
		t.Fatalf("quotes pool mutated")
	}
	if !slices.Equal(titles(f0), titles(f1)) {
		t.Fatalf("featured pool mutated: %v vs %v", titles(f0), titles(f1))
	}
	if !slices.Equal(titles(r0), titles(r1)) {
		t.Fatalf("reading shelf pool mutated: %v vs %v", titles(r0), titles(r1))
	}
}

func TestMultiSourceActiveProgressiveDisclosure(t *testing.T) {
	tests := []struct {
		name    string
		sources []model.HomeSourceInfo
		want    bool
	}{
		{
			name:    "zero sources",
			sources: nil,
			want:    false,
		},
		{
			name: "single visible source",
			sources: []model.HomeSourceInfo{
				{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
			},
			want: false,
		},
		{
			name: "second source hidden from home",
			sources: []model.HomeSourceInfo{
				{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
				{ID: "opds-1", Name: "Public OPDS", Kind: model.SourceKindOPDS, Enabled: true, ShowOnHome: false},
			},
			want: false,
		},
		{
			name: "second source disabled",
			sources: []model.HomeSourceInfo{
				{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
				{ID: "opds-1", Name: "Public OPDS", Kind: model.SourceKindOPDS, Enabled: false, ShowOnHome: true},
			},
			want: false,
		},
		{
			name: "two home-visible enabled sources",
			sources: []model.HomeSourceInfo{
				{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
				{ID: "opds-1", Name: "Public OPDS", Kind: model.SourceKindOPDS, Enabled: true, ShowOnHome: true},
			},
			want: true,
		},
		{
			name: "three sources with two visible",
			sources: []model.HomeSourceInfo{
				{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
				{ID: "opds-1", Name: "Public OPDS", Kind: model.SourceKindOPDS, Enabled: true, ShowOnHome: false},
				{ID: "plug.novel", Name: "Novel Hub", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
			},
			want: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &View{homeSources: tc.sources}
			if got := v.multiSourceActive(); got != tc.want {
				t.Fatalf("multiSourceActive() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildHomeListsMergesHomeAggPreservingAltsAndExcludesLocalFromRanking(t *testing.T) {
	primary := model.SourceBook{
		SourceID:      zlibraryPluginID,
		SourceName:    "Z-Library",
		BookURL:       "100:abc",
		Title:         "深空回响",
		Authors:       []string{"林远"},
		ISBN:          "9787536692930",
		Channel:       "publish",
		Format:        "epub",
		WordCount:     "2.4 MB",
		LatestChapter: "9.4★",
		Tags:          []string{"科幻", "2024"},
	}
	alt := model.SourceBook{
		SourceID:      "opds-feed",
		SourceName:    "开放书库",
		BookURL:       "https://catalog.example/books/100",
		DownloadURL:   "https://catalog.example/books/100.epub",
		Title:         "深空回响",
		Authors:       []string{"林远"},
		ISBN:          "9787536692930",
		Channel:       "publish",
		Format:        "epub",
		WordCount:     "2.1 MB",
		LatestChapter: "开放目录",
		Tags:          []string{"科幻"},
	}
	solo := model.SourceBook{
		SourceID:   "opds-feed",
		SourceName: "开放书库",
		BookURL:    "https://catalog.example/books/200",
		Title:      "星图笔记",
		Authors:    []string{"周白"},
		Channel:    "publish",
		Format:     "epub",
		Tags:       []string{"历史"},
	}

	v := &View{
		Books: []model.Book{
			{ID: "local-1", Title: "逍遥游", Authors: []string{"庄子"}},
		},
		homeSources: []model.HomeSourceInfo{
			{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
			{ID: "opds-feed", Name: "开放书库", Kind: model.SourceKindOPDS, Enabled: true, ShowOnHome: true},
		},
		homeAgg: source.AggregateResult{
			Merged: []model.MergedBook{
				{Key: "9787536692930", Primary: primary, Sources: []model.SourceBook{primary, alt}},
				{Key: "星图笔记|周白", Primary: solo, Sources: []model.SourceBook{solo}},
			},
			Swimlanes: []source.SourceSwimlane{
				{SourceID: zlibraryPluginID, SourceName: "Z-Library", Kind: model.SourceKindPlugin, Books: []model.SourceBook{primary}},
				{SourceID: "opds-feed", SourceName: "开放书库", Kind: model.SourceKindOPDS, Books: []model.SourceBook{alt, solo}},
			},
		},
	}

	hero, spread, _, _, ranked := v.buildHomeLists()
	if len(hero) == 0 || len(spread) != 2 {
		t.Fatalf("expected hero and 2 merged spread items, got hero=%d spread=%d", len(hero), len(spread))
	}

	var mergedItem *magBook
	for i := range spread {
		if spread[i].Title == "深空回响" {
			mergedItem = &spread[i]
			break
		}
	}
	if mergedItem == nil {
		t.Fatalf("expected merged book 深空回响 in spread, got %+v", spread)
	}
	if len(mergedItem.Alts) != 2 {
		t.Fatalf("expected 2 Alts preserved on merged book, got %d (%+v)", len(mergedItem.Alts), mergedItem.Alts)
	}
	if mergedItem.SourceName != "Z-Library" {
		t.Fatalf("expected primary SourceName Z-Library, got %q", mergedItem.SourceName)
	}
	if mergedItem.Alts[1].SourceID != "opds-feed" {
		t.Fatalf("expected second alt from opds-feed, got %+v", mergedItem.Alts[1])
	}

	if len(ranked) == 0 {
		t.Fatal("expected non-empty ranked list")
	}
	for _, m := range ranked {
		if m.isLocal() || m.Title == "逍遥游" {
			t.Fatalf("local book %q must never appear in ranking", m.Title)
		}
	}
}

func TestActiveRankChartsAdaptToSelectedSource(t *testing.T) {
	zlibSrc := model.HomeSourceInfo{
		ID:         zlibraryPluginID,
		Name:       "Z-Library",
		Kind:       model.SourceKindPlugin,
		Enabled:    true,
		ShowOnHome: true,
		Charts: []model.SourceChart{
			{ID: "popular", Name: "热门"},
			{ID: "recommended", Name: "推荐"},
			{ID: "newest", Name: "新书"},
			{ID: "rating", Name: "口碑"},
		},
	}
	novelSrc := model.HomeSourceInfo{
		ID:         "plug.novel",
		Name:       "书海榜单",
		Kind:       model.SourceKindPlugin,
		Enabled:    true,
		ShowOnHome: true,
		Charts: []model.SourceChart{
			{ID: "bestseller", Name: "畅销榜"},
			{ID: "rising", Name: "飙升榜"},
			{ID: "finished", Name: "完结榜"},
		},
	}
	opdsSrc := model.HomeSourceInfo{
		ID:         "opds-plain",
		Name:       "经典 OPDS",
		Kind:       model.SourceKindOPDS,
		Enabled:    true,
		ShowOnHome: true,
	}

	// Single source mode keeps the fixed 4-tab default.
	single := &View{homeSources: []model.HomeSourceInfo{opdsSrc}}
	if single.multiSourceActive() {
		t.Fatal("expected single-source mode")
	}
	singleNames := chartNames(single.activeRankCharts())
	if !slices.Equal(singleNames, []string{"热门", "推荐", "新书", "口碑"}) {
		t.Fatalf("unexpected single-source charts: %v", singleNames)
	}

	// Multi-source mode dynamically adapts to rankSourceID.
	v := &View{
		homeSources:  []model.HomeSourceInfo{zlibSrc, novelSrc, opdsSrc},
		rankSourceID: "plug.novel",
	}
	if !v.multiSourceActive() {
		t.Fatal("expected multi-source mode")
	}
	if got := chartNames(v.activeRankCharts()); !slices.Equal(got, []string{"畅销榜", "飙升榜", "完结榜"}) {
		t.Fatalf("expected novel source charts, got %v", got)
	}
	if got := v.effectiveRankChartID(); got != "bestseller" {
		t.Fatalf("expected default effectiveRankChartID bestseller, got %q", got)
	}

	v.selectRankChart("rising")
	if got := v.effectiveRankChartID(); got != "rising" {
		t.Fatalf("expected effectiveRankChartID rising, got %q", got)
	}

	// Plain OPDS source with no declared charts falls back to single 最新 view.
	v.selectRankSource("opds-plain")
	if got := chartNames(v.activeRankCharts()); !slices.Equal(got, []string{"最新"}) {
		t.Fatalf("expected OPDS fallback chart [最新], got %v", got)
	}
	if got := v.effectiveRankChartID(); got != "" {
		t.Fatalf("expected empty chartID for plain OPDS fallback, got %q", got)
	}

	// Switching back to Z-Library restores its declared 4 charts.
	v.selectRankSource(zlibraryPluginID)
	if got := chartNames(v.activeRankCharts()); !slices.Equal(got, []string{"热门", "推荐", "新书", "口碑"}) {
		t.Fatalf("expected Z-Library charts, got %v", got)
	}
	if got := v.effectiveRankChartID(); got != "popular" {
		t.Fatalf("expected popular chartID for Z-Library, got %q", got)
	}
}

func TestCmdKExternalSourceScopeLabelAndBadge(t *testing.T) {
	v := &View{
		homeSources: []model.HomeSourceInfo{
			{ID: zlibraryPluginID, Name: "Z-Library", Kind: model.SourceKindPlugin, Enabled: true, ShowOnHome: true},
		},
	}
	if got := v.externalSourceScopeLabel(); got != "Z-Library" {
		t.Fatalf("single enabled source label = %q, want Z-Library", got)
	}

	// Second enabled source with ShowOnHome=false still unlocks 全部书源 in ⌘K!
	v.homeSources = append(v.homeSources, model.HomeSourceInfo{
		ID: "opds-hidden", Name: "Hidden OPDS", Kind: model.SourceKindOPDS, Enabled: true, ShowOnHome: false,
	})
	if v.multiSourceActive() {
		t.Fatal("expected Home multiSourceActive to remain false when 2nd source has ShowOnHome=false")
	}
	if got := v.externalSourceScopeLabel(); got != "全部书源" {
		t.Fatalf("multi enabled source label = %q, want 全部书源", got)
	}

	singleHit := model.MergedBook{
		Primary: model.SourceBook{SourceID: zlibraryPluginID, SourceName: "Z-Library", Title: "三体"},
		Sources: []model.SourceBook{{SourceID: zlibraryPluginID, SourceName: "Z-Library", Title: "三体"}},
	}
	if got := mergedSourceBadge(singleHit); got != "Z-Library" {
		t.Fatalf("single mergedSourceBadge = %q, want Z-Library", got)
	}
	multiHit := model.MergedBook{
		Primary: model.SourceBook{SourceID: zlibraryPluginID, SourceName: "Z-Library", Title: "三体"},
		Sources: []model.SourceBook{
			{SourceID: zlibraryPluginID, SourceName: "Z-Library", Title: "三体"},
			{SourceID: "opds-hidden", SourceName: "Hidden OPDS", Title: "三体"},
		},
	}
	if got := mergedSourceBadge(multiHit); got != "Z-Library +1 源" {
		t.Fatalf("multi mergedSourceBadge = %q, want Z-Library +1 源", got)
	}
}

func chartNames(charts []model.SourceChart) []string {
	names := make([]string, len(charts))
	for i, c := range charts {
		names[i] = c.Name
	}
	return names
}

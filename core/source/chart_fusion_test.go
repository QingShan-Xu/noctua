package source

import (
	"context"
	"testing"
	"time"

	"github.com/heartleo/zlib/core/model"
)

func TestFuseChartsWeightedRRFAndConsensusBoost(t *testing.T) {
	lanes := []WeightedChartLane{
		{
			SourceID:   "weread",
			SourceName: "微信读书榜单",
			Weight:     1.0,
			Books: []model.SourceBook{
				{SourceID: "weread", SourceName: "微信读书榜单", BookURL: "wr:1", Title: "微信独享榜首", Authors: []string{"作者甲"}, CoverURL: "https://covers.example/wr1.jpg"},
				{SourceID: "weread", SourceName: "微信读书榜单", BookURL: "wr:2", Title: "三体（全三册）", Authors: []string{"刘慈欣"}, ISBN: "9787536692930", CoverURL: "https://covers.example/wr-santi.jpg", Description: "地球往事三部曲"},
			},
		},
		{
			SourceID:   "douban",
			SourceName: "豆瓣读书榜单",
			Weight:     0.95,
			Books: []model.SourceBook{
				{SourceID: "douban", SourceName: "豆瓣读书榜单", BookURL: "db:1", Title: "三体", Authors: []string{"[中] 刘慈欣"}, LatestChapter: "9.4★"},
				{SourceID: "douban", SourceName: "豆瓣读书榜单", BookURL: "db:2", Title: "豆瓣独享", Authors: []string{"作者乙"}},
			},
		},
		{
			SourceID:   "apple",
			SourceName: "Apple Books 榜单",
			Weight:     0.5,
			Books: []model.SourceBook{
				{SourceID: "apple", SourceName: "Apple Books 榜单", BookURL: "ab:1", Title: "Apple Only", Authors: []string{"Author C"}},
			},
		},
	}

	fused := FuseCharts(lanes)
	if len(fused) != 4 {
		t.Fatalf("expected 4 unique fused books (三体 merged across WeRead+Douban), got %d: %+v", len(fused), fused)
	}

	// "三体" appeared #2 on WeRead and #1 on Douban -> consensus boost puts it #1 overall!
	top := fused[0]
	if top.Key != "9787536692930" {
		t.Fatalf("expected fused top key to upgrade to ISBN 9787536692930, got %q", top.Key)
	}
	if len(top.ChartSources) != 2 {
		t.Fatalf("expected 2 chart attributions for 三体, got %+v", top.ChartSources)
	}
	// Field-level backfill: cover/description/ISBN from WeRead + star rating from Douban!
	if top.Primary.CoverURL == "" || top.Primary.Description == "" || top.Primary.ISBN != "9787536692930" || top.Primary.LatestChapter != "9.4★" {
		t.Fatalf("expected field-level merged metadata on Primary, got %+v", top.Primary)
	}
	if top.FusionScore <= fused[1].FusionScore {
		t.Fatalf("expected consensus #1 score (%v) > single-source #1 score (%v)", top.FusionScore, fused[1].FusionScore)
	}

	// Single-source weight ordering: WeRead (1.0, #1) > Douban (0.95, #2) > Apple (0.5, #1)
	if fused[1].Primary.Title != "微信独享榜首" {
		t.Fatalf("expected 微信独享榜首 at #2, got %+v", fused[1].Primary)
	}
}

func TestFuseChartsRespectsWeightChanges(t *testing.T) {
	baseLanes := func(wA, wB float64) []WeightedChartLane {
		return []WeightedChartLane{
			{SourceID: "a", SourceName: "Source A", Weight: wA, Books: []model.SourceBook{{BookURL: "a:1", Title: "Book A", Authors: []string{"Alpha"}}}},
			{SourceID: "b", SourceName: "Source B", Weight: wB, Books: []model.SourceBook{{BookURL: "b:1", Title: "Book B", Authors: []string{"Beta"}}}},
		}
	}
	first := FuseCharts(baseLanes(2.0, 0.5))
	if first[0].Primary.Title != "Book A" {
		t.Fatalf("expected Book A first when weight A > B, got %+v", first)
	}
	second := FuseCharts(baseLanes(0.5, 2.0))
	if second[0].Primary.Title != "Book B" {
		t.Fatalf("expected Book B first when weight B > A, got %+v", second)
	}
}

type chartOnlyStub struct {
	id, name string
	books    []model.SourceBook
}

func (c chartOnlyStub) ID() string                                           { return c.id }
func (c chartOnlyStub) Name() string                                         { return c.name }
func (c chartOnlyStub) Kind() model.SourceKind                               { return model.SourceKindPlugin }
func (c chartOnlyStub) Search(context.Context, string, int) ([]model.SourceBook, error) {
	return nil, ErrNoSearch
}
func (c chartOnlyStub) Discover(context.Context, string, int) ([]model.SourceBook, error) {
	return c.books, nil
}
func (c chartOnlyStub) Categories(context.Context) ([]model.SourceCategory, error) {
	return nil, nil
}
func (c chartOnlyStub) GetDetail(context.Context, string) (model.SourceBook, error) {
	return model.SourceBook{}, ErrNotFound
}
func (c chartOnlyStub) GetTOC(context.Context, string) ([]model.Chapter, error) {
	return nil, ErrAcquisitionOnly
}
func (c chartOnlyStub) GetContent(context.Context, string) (string, error) {
	return "", ErrAcquisitionOnly
}
func (c chartOnlyStub) Charts(context.Context) ([]model.SourceChart, error) {
	return []model.SourceChart{{ID: "popular", Name: "热门"}}, nil
}
func (c chartOnlyStub) Chart(context.Context, string, string, int) ([]model.SourceBook, error) {
	return c.books, nil
}

func TestSearchMergedSkipsErrNoSearchSilently(t *testing.T) {
	m := NewManager()
	_ = m.Register(chartOnlyStub{
		id: "charts.only", name: "Chart Only",
		books: []model.SourceBook{{BookURL: "c:1", Title: "Chart Book"}},
	}, true)

	res := m.SearchMerged(t.Context(), "anything", 1, time.Second)
	if len(res.Errors) != 0 {
		t.Fatalf("expected ErrNoSearch to be silently ignored, got errors %+v", res.Errors)
	}
	if len(res.Merged) != 0 {
		t.Fatalf("expected 0 search hits from chart-only source, got %+v", res.Merged)
	}
}

func TestMatchesTargetBook(t *testing.T) {
	if !MatchesTargetBook(model.SourceBook{Title: "三体", Authors: []string{"[中] 刘慈欣"}}, "三体（全三册）", "刘慈欣", "") {
		t.Fatal("expected normalized title+author match")
	}
	if !MatchesTargetBook(model.SourceBook{Title: "The Three-Body Problem", ISBN: "978-7-5366-9293-0"}, "三体", "刘慈欣", "9787536692930") {
		t.Fatal("expected ISBN match across languages")
	}
	if MatchesTargetBook(model.SourceBook{Title: "完全无关的书", Authors: []string{"路人甲"}}, "三体", "刘慈欣", "") {
		t.Fatal("unrelated book must not match")
	}
}

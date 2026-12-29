package service_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
)

func writePluginFixture(t *testing.T, id, name, body string) string {
	t.Helper()
	pkg := t.TempDir()
	manifest := fmt.Sprintf(
		`{"id":%q,"name":%q,"version":"1.0.0","description":"Fixture","entrypoint":"main.js","capabilities":["content_source"],"sha256":"%x"}`,
		id, name, sha256.Sum256([]byte(body)),
	)
	check(t, os.WriteFile(filepath.Join(pkg, "plugin.json"), []byte(manifest), 0600))
	check(t, os.WriteFile(filepath.Join(pkg, "main.js"), []byte(body), 0600))
	return pkg
}

func TestMultiSourceHomeGovernanceChartAndSearch(t *testing.T) {
	rssServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Editorial Feed</title>
<item><title>Shared Classic</title><author>Author One</author><category>科幻</category><link>`+r.Host+`/book/shared</link><description>RSS blurb</description></item>
<item><title>RSS Exclusive</title><author>Author RSS</author><category>文学</category><link>`+r.Host+`/book/rss-only</link><description>Feed essay</description></item>
</channel></rss>`)
	}))
	defer rssServer.Close()

	cfg := service.Config{
		DataDir:    t.TempDir(),
		HTTPClient: &source.SafeHTTPClient{AllowLoopbackForTests: true},
	}
	app := openApp(t, cfg)

	alphaPkg := writePluginFixture(t, "plug.alpha", "Alpha Catalog", `
		export function charts(){ return [{id:"popular",name:"热门"},{id:"newest",name:"新书"}] }
		export function categories(){ return [{name:"科幻",url:"q:科幻",channel:"publish",standard:"科幻",kind:"category"}] }
		export function chart(chartId, category, page){
			return [{book_url:"alpha:c1",title:"Alpha Chart " + chartId + ":" + category,authors:["Alpha Writer"],format:"epub"}]
		}
		export function discover(category, page){
			return [
				{book_url:"alpha:shared",title:"Shared Classic",authors:["Author One"],cover_url:"https://covers.example/shared.jpg",description:"Rich plugin description",format:"epub"},
				{book_url:"alpha:only",title:"Alpha Exclusive",authors:["Alpha Writer"],format:"epub"}
			]
		}
		export function search(query, page){
			return [
				{book_url:"alpha:shared",title:"Shared Classic",authors:["Author One"],cover_url:"https://covers.example/shared.jpg",description:"Rich plugin description",format:"epub"},
				{book_url:"alpha:s",title:"Alpha Match",authors:["Alpha Writer"],format:"epub"}
			]
		}
	`)
	betaPkg := writePluginFixture(t, "plug.beta", "Beta Catalog", `
		export function categories(){ return [{name:"榜单",url:"top",kind:"chart"}] }
		export function discover(category, page){
			return [{book_url:"beta:only",title:"Beta Exclusive",authors:["Beta Writer"],format:"txt"}]
		}
		export function search(query, page){
			return [
				{book_url:"beta:shared",title:"Shared Classic",authors:["Author One"],format:"txt"},
				{book_url:"beta:s",title:"Beta Match",authors:["Beta Writer"],format:"txt"}
			]
		}
	`)

	_, err := app.InstallPlugin(t.Context(), plugin.InstallRequest{Path: alphaPkg})
	check(t, err)
	_, err = app.InstallPlugin(t.Context(), plugin.InstallRequest{Path: betaPkg})
	check(t, err)

	rssCfg := &model.SourceConfig{
		ID:       "rss-high",
		Kind:     model.SourceKindRSS,
		Name:     "High Priority Feed",
		BaseURL:  rssServer.URL + "/feed.xml",
		Enabled:  true,
		Priority: 10,
	}
	check(t, app.SaveSource(rssCfg))

	disabledCfg := &model.SourceConfig{
		ID:       "rss-disabled",
		Kind:     model.SourceKindRSS,
		Name:     "Disabled Feed",
		BaseURL:  rssServer.URL + "/disabled.xml",
		Enabled:  false,
		Priority: 50,
	}
	check(t, app.SaveSource(disabledCfg))

	// ListHomeSources: sorted by Priority desc, Name asc; excludes disabled sources.
	sources := app.ListHomeSources(t.Context())
	var ids []string
	for _, s := range sources {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{"rss-high", "plug.alpha", "plug.beta"}) {
		t.Fatalf("unexpected ListHomeSources order: %v", ids)
	}
	if !sources[0].ShowOnHome || len(sources[0].Categories) != 2 {
		t.Fatalf("unexpected rss HomeSourceInfo: %+v", sources[0])
	}
	if !sources[1].ShowOnHome || len(sources[1].Charts) != 2 || len(sources[1].Categories) != 1 {
		t.Fatalf("unexpected alpha HomeSourceInfo: %+v", sources[1])
	}
	if len(sources[2].Charts) != 1 || sources[2].Charts[0].ID != "top" {
		t.Fatalf("expected beta synthesized chart from categories: %+v", sources[2])
	}

	// DiscoverSourceChart on ChartProvider plugin and RSS fallback.
	chartBooks, err := app.DiscoverSourceChart(t.Context(), "plug.alpha", "newest", "科幻", 1)
	check(t, err)
	if len(chartBooks) != 1 || chartBooks[0].Title != "Alpha Chart newest:科幻" {
		t.Fatalf("unexpected alpha chart result: %+v", chartBooks)
	}
	rssChartBooks, err := app.DiscoverSourceChart(t.Context(), "rss-high", "popular", "科幻", 1)
	check(t, err)
	if len(rssChartBooks) != 1 || rssChartBooks[0].Title != "Shared Classic" {
		t.Fatalf("unexpected rss chart fallback result: %+v", rssChartBooks)
	}

	// Hide plug.beta and rss-high from Home; keep plug.alpha visible.
	pInfo, err := app.SetPluginShowOnHome("plug.beta", false)
	check(t, err)
	if pInfo.ShowOnHome {
		t.Fatalf("expected plug.beta ShowOnHome=false: %+v", pInfo)
	}
	sCfg, err := app.SetSourceShowOnHome("rss-high", false)
	check(t, err)
	if sCfg.ShowOnHome() {
		t.Fatalf("expected rss-high ShowOnHome=false: %+v", sCfg)
	}

	// DiscoverHomeAggregated queries ONLY ShowOnHome == true sources (plug.alpha).
	agg, err := app.DiscoverHomeAggregated(t.Context(), "", 1)
	check(t, err)
	if len(agg.Swimlanes) != 1 || agg.Swimlanes[0].SourceID != "plug.alpha" {
		t.Fatalf("expected only plug.alpha in Home aggregation, got %+v", agg.Swimlanes)
	}
	if len(agg.Merged) != 2 {
		t.Fatalf("expected 2 merged books from plug.alpha, got %+v", agg.Merged)
	}

	// SearchAllSources queries ALL enabled sources regardless of ShowOnHome == false,
	// deduplicating "Shared Classic" across rss-high, plug.alpha, and plug.beta.
	merged, err := app.SearchAllSources(t.Context(), "Shared", 1)
	check(t, err)
	var shared *model.MergedBook
	for i := range merged {
		if merged[i].Primary.Title == "Shared Classic" {
			shared = &merged[i]
			break
		}
	}
	if shared == nil {
		t.Fatalf("expected Shared Classic in merged search results: %+v", merged)
	}
	if len(shared.Sources) != 3 {
		t.Fatalf("expected Shared Classic merged from all 3 enabled sources, got %d: %+v", len(shared.Sources), shared.Sources)
	}
	if shared.Primary.SourceID != "plug.alpha" {
		t.Fatalf("expected richest edition (plug.alpha) promoted to Primary, got %+v", shared.Primary)
	}

	// Verify persistence across App restart.
	check(t, app.Close())
	reopened := openApp(t, cfg)
	after := reopened.ListHomeSources(t.Context())
	byID := make(map[string]model.HomeSourceInfo, len(after))
	for _, item := range after {
		byID[item.ID] = item
	}
	if !byID["plug.alpha"].ShowOnHome || byID["plug.beta"].ShowOnHome || byID["rss-high"].ShowOnHome {
		t.Fatalf("ShowOnHome flags did not persist across restart: %+v", after)
	}
}

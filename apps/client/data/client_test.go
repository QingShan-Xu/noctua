package data_test

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/heartleo/zlib/apps/client/data"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
	"github.com/heartleo/zlib/core/source"
)

func TestMultiSourceClientLocalAndRemote(t *testing.T) {
	rssServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = fmt.Fprint(w, `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Feed</title>
<item><title>Shared Title</title><author>Author A</author><category>科幻</category><link>https://feed.example/1</link></item>
</channel></rss>`)
	}))
	defer rssServer.Close()

	app, err := service.Open(service.Config{
		DataDir:    t.TempDir(),
		HTTPClient: &source.SafeHTTPClient{AllowLoopbackForTests: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	const body = `
		export function charts(){ return [{id:"popular",name:"热门"}] }
		export function categories(){ return [{name:"科幻",url:"q:科幻",channel:"publish",standard:"科幻",kind:"category"}] }
		export function chart(chartId, category, page){ return [{book_url:"p:1",title:"Chart:"+chartId+":"+category,authors:["Author A"],format:"epub"}] }
		export function discover(category, page){ return [{book_url:"p:1",title:"Shared Title",authors:["Author A"],cover_url:"https://covers.example/1.jpg",description:"Rich",format:"epub"}] }
		export function search(query, page){ return [{book_url:"p:1",title:"Shared Title",authors:["Author A"],cover_url:"https://covers.example/1.jpg",description:"Rich",format:"epub"}] }
	`
	pkg := t.TempDir()
	manifest := fmt.Sprintf(`{"id":"plug.test","name":"Plug","version":"1.0.0","description":"Fixture","entrypoint":"main.js","capabilities":["content_source"],"sha256":"%x"}`, sha256.Sum256([]byte(body)))
	if err := os.WriteFile(filepath.Join(pkg, "plugin.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "main.js"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := app.InstallPlugin(t.Context(), plugin.InstallRequest{Path: pkg}); err != nil {
		t.Fatal(err)
	}
	if err := app.SaveSource(&model.SourceConfig{
		ID:      "rss-1",
		Kind:    model.SourceKindRSS,
		Name:    "RSS One",
		BaseURL: rssServer.URL + "/feed.xml",
		Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(server.NewHandler(app, server.ServerConfig{Token: "fixture"}))
	defer srv.Close()

	remote, err := data.Remote(srv.URL, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	local := &data.Client{Local: app}

	for name, client := range map[string]*data.Client{"local": local, "remote": remote} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			srcs, err := client.ListHomeSources(ctx)
			if err != nil || len(srcs) != 2 {
				t.Fatalf("ListHomeSources: %+v (%v)", srcs, err)
			}
			books, err := client.DiscoverSourceChart(ctx, "plug.test", "popular", "科幻", 1)
			if err != nil || len(books) != 1 || books[0].Title != "Chart:popular:科幻" {
				t.Fatalf("DiscoverSourceChart: %+v (%v)", books, err)
			}
			if _, err := client.SetSourceShowOnHome(ctx, "rss-1", false); err != nil {
				t.Fatalf("SetSourceShowOnHome: %v", err)
			}
			if _, err := client.SetPluginShowOnHome(ctx, "plug.test", true); err != nil {
				t.Fatalf("SetPluginShowOnHome: %v", err)
			}
			agg, err := client.DiscoverHomeAggregated(ctx, "", 1)
			if err != nil || len(agg.Swimlanes) != 1 || agg.Swimlanes[0].SourceID != "plug.test" {
				t.Fatalf("DiscoverHomeAggregated: %+v (%v)", agg, err)
			}
			merged, err := client.SearchAllSources(ctx, "Shared", 1)
			if err != nil || len(merged) != 1 || len(merged[0].Sources) != 2 {
				t.Fatalf("SearchAllSources: %+v (%v)", merged, err)
			}
			if _, err := client.SetSourceShowOnHome(ctx, "rss-1", true); err != nil {
				t.Fatalf("restore ShowOnHome: %v", err)
			}
			if info, err := client.SetPluginChartWeight(ctx, "plug.test", 1.8); err != nil || info.ChartWeight != 1.8 {
				t.Fatalf("SetPluginChartWeight: %+v (%v)", info, err)
			}
			if cfg, err := client.SetSourceChartWeight(ctx, "rss-1", 0.7); err != nil || cfg.ChartWeight() != 0.7 {
				t.Fatalf("SetSourceChartWeight: %+v (%v)", cfg, err)
			}
			fused, err := client.DiscoverUnifiedChart(ctx, "popular", "科幻", 1)
			if err != nil || len(fused.Merged) == 0 {
				t.Fatalf("DiscoverUnifiedChart: %+v (%v)", fused, err)
			}
			routes, err := client.ResolveBookRoutes(ctx, "Shared", "Author", "")
			if err != nil || len(routes.Routes) == 0 {
				t.Fatalf("ResolveBookRoutes: %+v (%v)", routes, err)
			}
		})
	}
}

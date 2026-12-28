package service_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/service"
)

func TestPluginRegistrationAcrossRestarts(t *testing.T) {
	const body = `export async function search(query,page){return [{title:query,book_url:"ref"}]}`
	pkg := t.TempDir()
	manifest := fmt.Sprintf(`{"id":"fixture","name":"Fixture","version":"1.0.0","description":"Fixture","entrypoint":"main.ts","capabilities":["content_source"],"sha256":"%x"}`, sha256.Sum256([]byte(body)))
	check(t, os.WriteFile(filepath.Join(pkg, "plugin.json"), []byte(manifest), 0600))
	check(t, os.WriteFile(filepath.Join(pkg, "main.ts"), []byte(body), 0600))
	cfg := service.Config{DataDir: t.TempDir()}
	a := openApp(t, cfg)
	_, err := a.InstallPlugin(t.Context(), plugin.InstallRequest{Path: pkg})
	check(t, err)
	for _, enable := range []bool{true, false, false, true} {
		_, err = a.SetPluginEnabled("fixture", enable)
		check(t, err)
		check(t, a.Close())
		a = openApp(t, cfg)
		p, found := a.Sources.Provider("fixture")
		if found != enable {
			t.Fatalf("enabled %v, registered %v", enable, found)
		}
		hits, err := a.Sources.Search(t.Context(), "fixture", 1)
		check(t, err)
		if enable {
			if p.Kind() != model.SourceKindPlugin || len(hits) != 1 || hits[0].SourceID != "fixture" {
				t.Fatal(hits)
			}
		} else if len(hits) != 0 {
			t.Fatal(hits)
		}
		if err = a.SaveSource(&model.SourceConfig{ID: "fixture", Kind: model.SourceKindRSS, BaseURL: "https://feed.example/"}); err == nil {
			t.Fatal("a saved source replaced the installed plugin")
		}
	}
	check(t, a.UninstallPlugin("fixture"))
	check(t, a.Close())
	if len(openApp(t, cfg).ListPlugins()) != 0 {
		t.Fatal("uninstall not durable")
	}
}

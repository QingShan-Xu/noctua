// Command server runs the standalone Noctua library, OPDS and Sync service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
)

func env(name, fallback string) string {
	if v := os.Getenv("NOCTUA_" + name); v != "" {
		return v
	}
	return fallback
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	addr := flag.String("addr", env("ADDR", "127.0.0.1:8787"), "listen address (NOCTUA_ADDR)")
	dir := flag.String("data-dir", env("DATA_DIR", "noctua-data"), "private library directory (NOCTUA_DATA_DIR)")
	token := flag.String("token", "", "bearer token, required for Sync (NOCTUA_TOKEN)")
	web := flag.String("web-dir", env("WEB_DIR", ""), "optional static site (NOCTUA_WEB_DIR)")
	imports := flag.String("import-dir", env("IMPORT_DIR", ""), "confine path imports to this directory (NOCTUA_IMPORT_DIR)")
	origins := flag.String("origins", env("ORIGINS", ""), "comma-separated web origins (NOCTUA_ORIGINS)")
	proxy := flag.String("proxy", "", "outbound plugin proxy (NOCTUA_PROXY)")
	external := flag.Bool("external-search", env("EXTERNAL_SEARCH", "") == "true", "query enabled providers in omni-search")
	flag.Parse()
	if *token == "" {
		*token = env("TOKEN", "")
	}
	cfg := server.ServerConfig{Token: *token, WebDir: *web, ImportDir: *imports}
	for _, o := range strings.Split(*origins, ",") {
		if origin := strings.TrimSpace(o); origin != "" {
			cfg.AllowedOrigins = append(cfg.AllowedOrigins, origin)
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	app, err := service.Open(service.Config{
		DataDir:         *dir,
		PluginOptions:   plugin.Options{Proxy: *proxy},
		LegacyConfigDir: env("LEGACY_DIR", ""),
		ObsidianDir:     env("OBSIDIAN_DIR", ""),
		StarDictPath:    env("STARDICT", ""),
		ExternalSearch:  *external,
		AI: assist.ChatClient{
			Provider: assist.Provider(strings.ToLower(env("AI_PROVIDER", "ollama"))),
			Model:    env("AI_MODEL", ""), BaseURL: env("AI_URL", ""), APIKey: env("AI_KEY", ""),
		},
	})
	if err != nil {
		return err
	}
	defer app.Close()
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		return err
	}
	srv := http.Server{
		Handler:           server.NewHandler(app, cfg),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       90 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	fmt.Printf("Noctua listening on http://%s\n", ln.Addr())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		timeout, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if err = srv.Shutdown(timeout); err != nil {
			return errors.Join(err, srv.Close())
		}
		if err = <-done; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return app.Close()
	}
}

// Command PluginHost runs the real server and plugin runtime against loopback fixtures.
// Only this test executable opts into the Core loopback policy. It is never bundled.
package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
)

func main() {
	token := os.Getenv("NOCTUA_TOKEN")
	if token == "" {
		panic("Missing fixture token")
	}
	allowed := map[string]bool{}
	for _, addr := range strings.Split(os.Getenv("NOCTUA_TEST_ORIGINS"), ",") {
		host, _, err := net.SplitHostPort(addr)
		if err != nil || host != "127.0.0.1" {
			panic("Expected a loopback fixture")
		}
		allowed[addr] = true
	}
	proxy := &httputil.ReverseProxy{
		Rewrite:   func(p *httputil.ProxyRequest) { p.Out.URL.Scheme = "http"; p.Out.URL.Host = p.In.URL.Host },
		Transport: &http.Transport{},
	}
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodConnect || r.URL.Scheme != "http" || !allowed[r.URL.Host] {
			http.Error(w, "Not a fixture", http.StatusForbidden)
			return
		}
		proxy.ServeHTTP(w, r)
	}))
	defer gateway.Close()
	root, err := os.MkdirTemp("", "noctua-fixtures-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)
	app, err := service.Open(service.Config{DataDir: root, PluginOptions: plugin.Options{AllowLoopbackForTests: true, Proxy: gateway.URL}})
	if err != nil {
		panic(err)
	}
	defer app.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	host := httptest.NewServer(server.NewHandler(app, server.ServerConfig{Token: token}))
	defer host.Close()
	fmt.Println(host.URL)
	<-ctx.Done()
}

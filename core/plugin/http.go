package plugin

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/heartleo/zlib/core/source"
)

func newClient(opts Options) (*http.Client, error) {
	raw := opts.Proxy
	for _, key := range []string{"NOCTUA_PROXY", "HTTPS_PROXY", "HTTP_PROXY", "ZLIB_PROXY"} {
		if raw == "" {
			raw = os.Getenv(key)
		}
	}
	var proxy *url.URL
	if raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Hostname() == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, u.Scheme) {
			return nil, errors.New("invalid plugin proxy")
		}
		proxy = u
	}
	policy := &source.SafeHTTPClient{AllowLoopbackForTests: opts.AllowLoopbackForTests}
	resolve := func(ctx context.Context, host string) ([]netip.Addr, error) {
		if os.Getenv("NOCTUA_OFFLINE") == "1" {
			if !opts.AllowLoopbackForTests {
				return nil, errors.New("offline mode")
			}
			lower := strings.ToLower(strings.TrimSpace(host))
			if lower != "localhost" && lower != "127.0.0.1" && lower != "::1" {
				return nil, errors.New("offline mode")
			}
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, source.ErrUnsafeURL
		}
		for _, ip := range ips {
			if !policy.AllowsAddress(ip) {
				return nil, source.ErrUnsafeURL
			}
		}
		return ips, nil
	}
	dialer := net.Dialer{Timeout: 10 * time.Second}
	tr := &http.Transport{TLSHandshakeTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second, MaxResponseHeaderBytes: 64 << 10, MaxConnsPerHost: 12}
	tr.Proxy = func(req *http.Request) (*url.URL, error) {
		if err := validateRequest(req); err != nil {
			return nil, err
		}
		if proxy != nil {
			// Only the configured proxy may be private. Check the original target
			// even for CONNECT, where DialContext sees the proxy address.
			if _, err := resolve(req.Context(), req.URL.Hostname()); err != nil {
				return nil, err
			}
		}
		return proxy, nil
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if proxy != nil {
			return dialer.DialContext(ctx, network, addr)
		}
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := resolve(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, ip := range ips {
			var conn net.Conn
			conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
		}
		return nil, err
	}
	return &http.Client{Transport: tr, CheckRedirect: checkRedirect}, nil
}

func validateRequest(req *http.Request) error {
	u := req.URL
	if (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.Hostname() == "" || strings.Contains(u.Hostname(), "%") || req.Host != "" && !strings.EqualFold(req.Host, u.Host) || req.Method == "CONNECT" {
		return source.ErrUnsafeURL
	}
	req.Header.Del("Proxy-Authorization")
	return nil
}

func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) > 10 {
		return source.ErrRedirectLimit
	}
	if err := validateRequest(req); err != nil {
		return err
	}
	req.Header.Del("Referer")
	for _, prev := range via {
		if prev.URL.Scheme == "https" && req.URL.Scheme != "https" {
			return source.ErrUnsafeURL
		}
		if !strings.EqualFold(prev.URL.Host, req.URL.Host) || prev.URL.Scheme != req.URL.Scheme {
			// Go can reconstruct headers from the initial request on *each* hop.
			// Keep a small allowlist so custom credential names cannot leak either.
			if req.Body != nil && req.Body != http.NoBody {
				return source.ErrUnsafeURL
			}
			for k := range req.Header {
				switch http.CanonicalHeaderKey(k) {
				case "Accept", "Accept-Language", "Range", "User-Agent":
				default:
					delete(req.Header, k)
				}
			}
		}
	}
	return nil
}

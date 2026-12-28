package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnsafeURL        = errors.New("source: unsafe URL or destination")
	ErrResponseTooLarge = errors.New("source: response exceeds limit")
	ErrRedirectLimit    = errors.New("source: redirect limit reached")
)

// SafeHTTPClient only sends anonymous GETs. Configure before first use.
// Zero values select 12 seconds, 8 MiB decoded, and 4 redirects.
// A negative MaxRedirects disallows redirects.
type SafeHTTPClient struct {
	AllowLoopbackForTests bool
	Timeout               time.Duration
	MaxResponseBytes      int64
	MaxRedirects          int
	once                  sync.Once
	client                *http.Client
}

func validURL(u *url.URL) bool {
	return u != nil && (u.Scheme == "https" || u.Scheme == "http") &&
		u.Hostname() != "" && u.User == nil && !strings.Contains(u.Hostname(), "%") &&
		len(u.String()) <= 16<<10
}

func resolve(base, ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	u, err := url.Parse(ref)
	if err != nil {
		return ""
	}
	if !u.IsAbs() {
		b, err := url.Parse(base)
		if err != nil {
			return ""
		}
		u = b.ResolveReference(u)
	}
	if !validURL(u) {
		return ""
	}
	return u.String()
}

// Include shared space, platform service addresses and IPv4 transition
// prefixes which can route nominally global addresses back to local networks.
var reserved = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("168.63.129.16/32"), netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func (c *SafeHTTPClient) allowed(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if ip.IsLoopback() {
		return c.AllowLoopbackForTests
	}
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalV6.Contains(ip) {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

func (c *SafeHTTPClient) init() {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	redirects := c.MaxRedirects
	if redirects == 0 {
		redirects = 4
	}
	c.client = &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > redirects {
				return ErrRedirectLimit
			}
			if !validURL(req.URL) || via[len(via)-1].URL.Scheme == "https" && req.URL.Scheme != "https" {
				return ErrUnsafeURL
			}
			// Referer may contain private query parameters, even on an anonymous GET.
			req.Header = make(http.Header)
			return nil
		},
		Transport: &http.Transport{
			MaxResponseHeaderBytes: 64 << 10,
			IdleConnTimeout:        30 * time.Second,
			TLSHandshakeTimeout:    timeout,
			// No environment proxy. Resolve once per connection, check the entire
			// answer set, then dial numeric addresses so DNS cannot rebind the host.
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				ctx, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				host, port, err := net.SplitHostPort(addr)
				if err != nil {
					return nil, ErrUnsafeURL
				}
				ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
				if err != nil {
					return nil, err
				}
				if len(ips) == 0 {
					return nil, ErrUnsafeURL
				}
				for _, ip := range ips {
					if !c.allowed(ip) {
						return nil, ErrUnsafeURL
					}
				}
				var dialer net.Dialer
				for _, ip := range ips {
					var conn net.Conn
					conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
					if err == nil {
						return conn, nil
					}
				}
				return nil, err
			},
		},
	}
}

func (c *SafeHTTPClient) Get(ctx context.Context, rawURL string) ([]byte, error) {
	data, _, err := c.fetch(ctx, rawURL)
	return data, err
}

// Return the final URL for resolving relative links, never include URLs,
// redirect targets or response bodies in diagnostics.
func (c *SafeHTTPClient) fetch(ctx context.Context, rawURL string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil || !validURL(req.URL) {
		return nil, "", ErrUnsafeURL
	}
	c.once.Do(c.init)
	resp, err := c.client.Do(req)
	if err != nil {
		for _, cause := range []error{ErrUnsafeURL, ErrRedirectLimit, context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, cause) {
				return nil, "", cause
			}
		}
		return nil, "", errors.New("source: HTTP request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("source: HTTP status %d", resp.StatusCode)
	}
	limit := c.MaxResponseBytes
	if limit <= 0 {
		limit = 8 << 20
	}
	if resp.ContentLength > limit {
		return nil, "", ErrResponseTooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, min(limit, math.MaxInt64-1)+1))
	if err != nil {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, "", context.DeadlineExceeded
		}
		return nil, "", errors.New("source: HTTP body read failed")
	}
	if int64(len(data)) > limit {
		return nil, "", ErrResponseTooLarge
	}
	return data, resp.Request.URL.String(), nil
}

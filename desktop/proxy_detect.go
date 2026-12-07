package main

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/rapid7/go-get-proxied/proxy"
)

type localProxyCandidate struct {
	scheme string
	addr   string
}

var defaultLocalProxyCandidates = []localProxyCandidate{
	{scheme: "http", addr: "127.0.0.1:7890"},   // Clash / ClashX / Mihomo
	{scheme: "http", addr: "127.0.0.1:7897"},   // Clash Verge Rev
	{scheme: "http", addr: "127.0.0.1:10809"},  // v2rayN HTTP
	{scheme: "http", addr: "127.0.0.1:6152"},   // Surge HTTP
	{scheme: "http", addr: "127.0.0.1:1087"},   // ShadowsocksX-NG HTTP
	{scheme: "http", addr: "127.0.0.1:20171"},  // v2rayA HTTP
	{scheme: "socks5", addr: "127.0.0.1:10808"}, // v2rayN SOCKS5
	{scheme: "socks5", addr: "127.0.0.1:7891"}, // Clash SOCKS5
}

// DetectLocalProxy silently discovers an active local or OS-configured proxy
// (ZLIB_PROXY -> rapid7/go-get-proxied OS/env detection -> common local proxy ports).
func DetectLocalProxy() string {
	return DetectLocalProxyLight("", true)
}

// DetectLocalProxyLight detects an active local or OS-configured proxy without scanning
// fallback ports unless scanFallbackPorts is true. If prevProxy is already reachable, it
// reuses it directly to avoid waking closed local ports on unrelated window switches.
func DetectLocalProxyLight(prevProxy string, scanFallbackPorts bool) string {
	if norm := normalizeProxyURL(os.Getenv("ZLIB_PROXY")); norm != "" {
		if isProxyReachable(norm, 150*time.Millisecond) {
			return norm
		}
	}

	if sysProxy := detectOSSystemProxy(); sysProxy != "" {
		return sysProxy
	}

	if prev := normalizeProxyURL(prevProxy); prev != "" {
		if isProxyReachable(prev, 120*time.Millisecond) {
			return prev
		}
	}

	if !scanFallbackPorts {
		return ""
	}

	return probeLocalProxyPorts(defaultLocalProxyCandidates)
}

func detectOSSystemProxy() string {
	provider := proxy.NewProvider("")
	if provider == nil {
		return ""
	}
	checks := []func() proxy.Proxy{
		func() proxy.Proxy { return provider.GetHTTPSProxy("https://z-lib.gd") },
		func() proxy.Proxy { return provider.GetHTTPProxy("http://z-lib.gd") },
		func() proxy.Proxy { return provider.GetProxy("socks", "https://z-lib.gd") },
	}
	for _, fn := range checks {
		item := fn()
		if item == nil || item.URL() == nil {
			continue
		}
		if norm := normalizeProxyURL(item.URL().String()); norm != "" {
			if isProxyReachable(norm, 150*time.Millisecond) {
				return norm
			}
		}
	}
	return ""
}

func probeLocalProxyPorts(candidates []localProxyCandidate) string {
	if len(candidates) == 0 {
		return ""
	}
	results := make([]string, len(candidates))
	var wg sync.WaitGroup
	for i, cand := range candidates {
		wg.Add(1)
		go func(idx int, c localProxyCandidate) {
			defer wg.Done()
			if verifyLocalProxyCandidate(c, 150*time.Millisecond) {
				results[idx] = fmt.Sprintf("%s://%s", c.scheme, c.addr)
			}
		}(i, cand)
	}
	wg.Wait()

	for _, r := range results {
		if r != "" {
			return r
		}
	}
	return ""
}

func verifyLocalProxyCandidate(cand localProxyCandidate, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", cand.addr, timeout)
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(timeout))

	switch cand.scheme {
	case "http", "https":
		if _, err := conn.Write([]byte("HEAD / HTTP/1.0\r\n\r\n")); err != nil {
			return false
		}
		buf := make([]byte, 16)
		n, _ := conn.Read(buf)
		return n >= 5 && bytes.HasPrefix(buf[:n], []byte("HTTP/"))
	case "socks5", "socks5h":
		if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
			return false
		}
		buf := make([]byte, 2)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return false
		}
		return buf[0] == 0x05 && buf[1] != 0xff
	default:
		return false
	}
}

func isProxyReachable(proxyRaw string, timeout time.Duration) bool {
	u, err := url.Parse(proxyRaw)
	if err != nil || u.Hostname() == "" {
		return false
	}
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "https":
			port = "443"
		case "socks5", "socks5h":
			port = "1080"
		default:
			port = "80"
		}
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(u.Hostname(), port), timeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func normalizeProxyURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "direct") {
		return ""
	}
	if !strings.Contains(s, "://") {
		s = "http://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || u.Hostname() == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "socks":
		u.Scheme = "socks5"
		return u.String()
	case "http", "https", "socks5", "socks5h":
		u.Scheme = scheme
		return u.String()
	default:
		return ""
	}
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.Trim(strings.TrimSpace(host), "[]"))
	if h == "" {
		return false
	}
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	return isLoopbackHost(u.Hostname())
}

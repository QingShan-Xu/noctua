package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/heartleo/zlib/internal/config"
	"github.com/heartleo/zlib/internal/zlib"
)

//go:embed assets/mirrors.json
var embeddedMirrorsJSON []byte

var defaultRemoteMirrorFeedURLs = []string{
	"https://testingcf.jsdelivr.net/gh/QingShan-Xu/noctua@main/docs/mirrors.json",
	"https://gcore.jsdelivr.net/gh/QingShan-Xu/noctua@main/docs/mirrors.json",
	"https://cdn.jsdelivr.net/gh/QingShan-Xu/noctua@main/docs/mirrors.json",
	"https://raw.githubusercontent.com/QingShan-Xu/noctua/main/docs/mirrors.json",
}

type remoteMirrorsManifest struct {
	UpdatedAt string   `json:"updated_at"`
	Domains   []string `json:"domains"`
	Exclude   []string `json:"exclude"`
}

func parseRemoteMirrorsPayload(data []byte) ([]string, error) {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" {
		return nil, errors.New("empty mirrors payload")
	}

	var rawDomains []string
	var rawExclude []string

	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rawDomains); err != nil {
			return nil, err
		}
	} else {
		var manifest remoteMirrorsManifest
		if err := json.Unmarshal([]byte(trimmed), &manifest); err != nil {
			return nil, err
		}
		rawDomains = manifest.Domains
		rawExclude = manifest.Exclude
	}

	excluded := make(map[string]struct{}, len(rawExclude))
	for _, ex := range rawExclude {
		if origin, err := zlib.ParseMirrorOrigin(ex); err == nil {
			excluded[strings.ToLower(origin)] = struct{}{}
		}
	}

	origins := make([]string, 0, len(rawDomains))
	for _, raw := range rawDomains {
		origin, err := zlib.ParseMirrorOrigin(raw)
		if err != nil {
			continue
		}
		key := strings.ToLower(origin)
		if _, skip := excluded[key]; skip {
			continue
		}
		if !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	return origins, nil
}

func (s *DesktopService) mirrorFeedURLs() []string {
	s.mu.RLock()
	custom := append([]string(nil), s.remoteMirrorURLs...)
	s.mu.RUnlock()
	if len(custom) > 0 {
		return custom
	}
	return defaultRemoteMirrorFeedURLs
}

// personalUserMirrors returns only mirrors explicitly added by the local user in config.json
// (excluding cloud-synced remote mirrors so UI delete buttons only appear on personal mirrors).
func (s *DesktopService) personalUserMirrors() []string {
	cfg, err := config.LoadConfig()
	if err != nil || len(cfg.UserMirrors) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(cfg.UserMirrors))
	for _, raw := range cfg.UserMirrors {
		origin, err := zlib.ParseMirrorOrigin(raw)
		if err != nil || zlib.IsBuiltInDomain(origin) {
			continue
		}
		if !slices.Contains(out, origin) {
			out = append(out, origin)
		}
	}
	return out
}

func isBuiltInApexOrigin(origin string) bool {
	host := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(origin)), "https://")
	for _, suffix := range zlib.AllowedDomainSuffixes() {
		if host == strings.ToLower(strings.TrimSpace(suffix)) {
			return true
		}
	}
	return false
}

// applyTrustedMirrors merges user personal mirrors, embedded build-time mirrors, and cached cloud mirrors into internal/zlib's allowlist.
func (s *DesktopService) applyTrustedMirrors() {
	personal := s.personalUserMirrors()
	embedded, _ := parseRemoteMirrorsPayload(embeddedMirrorsJSON)
	s.mu.RLock()
	remote := append([]string(nil), s.settings.RemoteMirrors...)
	s.mu.RUnlock()

	merged := make([]string, 0, len(personal)+len(embedded)+len(remote))
	for _, m := range personal {
		if !slices.Contains(merged, m) {
			merged = append(merged, m)
		}
	}
	for _, m := range append(embedded, remote...) {
		origin, err := zlib.ParseMirrorOrigin(m)
		if err != nil || isBuiltInApexOrigin(origin) {
			continue
		}
		if !slices.Contains(merged, origin) {
			merged = append(merged, origin)
		}
	}
	_ = zlib.SetUserMirrors(merged)
}

func fetchMirrorFeedOnce(ctx context.Context, feedURL, proxyURL string) ([]string, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(proxyURL) != "" && !isLoopbackURL(feedURL) {
		if pu, err := url.Parse(strings.TrimSpace(proxyURL)); err == nil {
			transport.Proxy = func(req *http.Request) (*url.URL, error) {
				if isLoopbackHost(req.URL.Hostname()) {
					return nil, nil
				}
				return pu, nil
			}
		}
	}
	hc := &http.Client{
		Transport: transport,
		Timeout:   4 * time.Second,
	}
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, feedURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Noctua-Desktop/"+currentAppVersion())
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("unexpected status code")
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	return parseRemoteMirrorsPayload(body)
}

func fetchMirrorFeedRacing(ctx context.Context, feedURLs []string, proxyURL string) ([]string, error) {
	if len(feedURLs) == 0 {
		return nil, errors.New("no mirror feeds configured")
	}
	raceCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type feedResult struct {
		origins []string
		err     error
	}
	ch := make(chan feedResult, len(feedURLs))
	for _, feedURL := range feedURLs {
		u := feedURL
		go func() {
			origins, err := fetchMirrorFeedOnce(raceCtx, u, proxyURL)
			if err == nil && len(origins) == 0 {
				err = errors.New("empty mirrors list")
			}
			ch <- feedResult{origins: origins, err: err}
		}()
	}

	var lastErr error
	for range len(feedURLs) {
		res := <-ch
		if res.err == nil && len(res.origins) > 0 {
			cancel()
			return res.origins, nil
		}
		if res.err != nil {
			lastErr = res.err
		}
	}
	if lastErr == nil {
		lastErr = errors.New("no valid mirror list returned")
	}
	return nil, lastErr
}

// SyncRemoteMirrors races domestic-friendly jsDelivr CDN mirrors and GitHub Raw concurrently
// to pull the latest docs/mirrors.json, caches candidate domains in desktop.json, and merges them into KnownDomains.
func (s *DesktopService) SyncRemoteMirrors(ctx context.Context) ([]string, error) {
	proxyURL := s.effectiveProxyURL()
	feedURLs := s.mirrorFeedURLs()

	fetched, lastErr := fetchMirrorFeedRacing(ctx, feedURLs, proxyURL)
	if (lastErr != nil || len(fetched) == 0) && proxyURL != "" {
		// Fallback to direct concurrent racing if local proxy isn't usable yet
		fetched, lastErr = fetchMirrorFeedRacing(ctx, feedURLs, "")
	}
	if lastErr != nil && len(fetched) == 0 {
		return zlib.KnownDomains(), lastErr
	}

	// Keep only domains beyond the compiled-in suffixes (built-in ones are already in KnownDomains),
	// though storing full validated list is small and harmless; storing non-built-in keeps desktop.json tidy,
	// while storing all validated origins also protects if built-in list differs. Let's store all validated origins.
	s.mu.Lock()
	changed := !slices.Equal(s.settings.RemoteMirrors, fetched)
	if changed {
		s.settings.RemoteMirrors = fetched
		_ = SaveDesktopSettings(s.settings)
	}
	s.mu.Unlock()

	s.applyTrustedMirrors()
	return zlib.KnownDomains(), nil
}

func (s *DesktopService) startBackgroundMirrorSync() {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.mirrorSyncStop != nil {
		s.mirrorSyncStop()
	}
	s.mirrorSyncStop = cancel
	s.mu.Unlock()

	go func() {
		timer := time.NewTimer(1200 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			before := zlib.KnownDomains()
			after, err := s.SyncRemoteMirrors(ctx)
			if err == nil && !slices.Equal(before, after) {
				if st, stErr := s.GetBootstrapState(ctx); stErr == nil {
					s.emit("mirrors:updated", st)
				}
				if h := s.getMirrorHealth(); h.Status == "unhealthy" {
					s.triggerHealthCheck()
				}
			}
		}
	}()
}

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/heartleo/zlib/internal/config"
	"github.com/heartleo/zlib/internal/weread"
	"github.com/heartleo/zlib/internal/zlib"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// DesktopService exposes all Noctua desktop capabilities to the Wails v3 frontend.
type DesktopService struct {
	app *application.App

	mu             sync.RWMutex
	client         *zlib.Client
	settings       DesktopSettings
	loggedIn       bool
	email          string
	cachedProfile  *zlib.UserProfile
	allowedCovers  map[string]struct{}
	tasksMu        sync.Mutex
	tasks          []TransferTask
	taskOrder      []string
	taskMap        map[string]*TransferTask
	taskCancels    map[string]context.CancelFunc
	qrMu           sync.Mutex
	qrCancel       context.CancelFunc
	sseMu          sync.Mutex
	sseSubscribers map[chan sseEvent]struct{}
	healthMu                  sync.RWMutex
	mirrorHealth              MirrorHealthStatus
	healthStop                context.CancelFunc
	healthTrigger             chan struct{}
	healthInterval            time.Duration
	updateMu                  sync.RWMutex
	updateStatus              UpdateStatus
	updateCancel              context.CancelFunc
	updateStop                context.CancelFunc
	updateAPIURL              string
	updateVersionOverride     string
	updateDownloadDirOverride string
	updateExecPathOverride    string
	updateQuitOverride        func()
	mirrorSyncStop            context.CancelFunc
	remoteMirrorURLs          []string
	proxyDetectMu             sync.Mutex
	enableAutoProxy           bool
	autoProxyURL              string
	autoProxyCheckedAt        time.Time
	clientProxyURL            string
	detectLocalProxyFn        func() string
	lastFocusCheckAt          time.Time
	focusRecheckCancel        context.CancelFunc
}

type sseEvent struct {
	Name string
	Data any
}

// NewDesktopService initializes the service from ~/.config/zlib state.
func NewDesktopService() (*DesktopService, error) {
	settings, err := LoadDesktopSettings()
	if err != nil {
		settings = defaultDesktopSettings()
	}

	settings.ProxyURL = ""
	s := &DesktopService{
		settings:        settings,
		allowedCovers:   make(map[string]struct{}),
		taskMap:         make(map[string]*TransferTask),
		taskCancels:     make(map[string]context.CancelFunc),
		sseSubscribers:  make(map[chan sseEvent]struct{}),
		healthTrigger:   make(chan struct{}, 1),
		healthInterval:  30 * time.Second,
		enableAutoProxy: true,
	}

	s.applyTrustedMirrors()
	s.refreshAutoProxy(true)
	s.rebuildClientFromDisk()
	if s.loggedIn && settings.CachedProfile != nil {
		cp := *settings.CachedProfile
		s.cachedProfile = &cp
	}
	s.setMirrorHealth(MirrorHealthStatus{
		Domain: s.activeDomain(),
		Status: "checking",
	}, false)
	s.setUpdateStatus(UpdateStatus{
		CurrentVersion: currentAppVersion(),
		State:          "idle",
		ReleaseURL:     defaultReleasesPageURL,
	}, false)
	s.startHealthMonitor()
	s.startBackgroundMirrorSync()
	s.startBackgroundUpdateCheck()
	return s, nil
}

// Close stops background goroutines (such as periodic mirror health monitoring and update checks).
func (s *DesktopService) Close() {
	s.mu.Lock()
	mStop := s.mirrorSyncStop
	s.mirrorSyncStop = nil
	fStop := s.focusRecheckCancel
	s.focusRecheckCancel = nil
	s.mu.Unlock()
	if mStop != nil {
		mStop()
	}
	if fStop != nil {
		fStop()
	}

	s.healthMu.Lock()
	stop := s.healthStop
	s.healthStop = nil
	s.healthMu.Unlock()
	if stop != nil {
		stop()
	}

	s.updateMu.Lock()
	uStop := s.updateStop
	s.updateStop = nil
	uCancel := s.updateCancel
	s.updateCancel = nil
	s.updateMu.Unlock()
	if uStop != nil {
		uStop()
	}
	if uCancel != nil {
		uCancel()
	}
}

func (s *DesktopService) startBackgroundUpdateCheck() {
	ctx, cancel := context.WithCancel(context.Background())
	s.updateMu.Lock()
	if s.updateStop != nil {
		s.updateStop()
	}
	s.updateStop = cancel
	s.updateMu.Unlock()

	go func() {
		timer := time.NewTimer(2500 * time.Millisecond)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			_, _ = s.CheckForUpdate(ctx)
		}
	}()
}

func (s *DesktopService) activeDomain() string {
	s.mu.RLock()
	client := s.client
	s.mu.RUnlock()
	if client != nil && strings.TrimSpace(client.Domain()) != "" {
		return client.Domain()
	}
	return zlib.CurrentDefaultDomain()
}

func (s *DesktopService) getMirrorHealth() MirrorHealthStatus {
	s.healthMu.RLock()
	defer s.healthMu.RUnlock()
	return s.mirrorHealth
}

func (s *DesktopService) setMirrorHealth(status MirrorHealthStatus, broadcast bool) {
	s.healthMu.Lock()
	s.mirrorHealth = status
	s.healthMu.Unlock()
	if broadcast {
		s.emit("mirror:health", status)
	}
}

func (s *DesktopService) triggerHealthCheck() {
	if s.healthTrigger == nil {
		return
	}
	select {
	case s.healthTrigger <- struct{}{}:
	default:
	}
}

func (s *DesktopService) startHealthMonitor() {
	ctx, cancel := context.WithCancel(context.Background())
	s.healthMu.Lock()
	if s.healthStop != nil {
		s.healthStop()
	}
	s.healthStop = cancel
	interval := s.healthInterval
	if interval <= 0 {
		interval = 30 * time.Second
	}
	s.healthMu.Unlock()

	go func() {
		// Immediate startup probe so UI gets real latency right away
		_, _ = s.CheckActiveMirrorNow(ctx)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				_, _ = s.CheckActiveMirrorNow(ctx)
			case <-s.healthTrigger:
				_, _ = s.CheckActiveMirrorNow(ctx)
			}
		}
	}()
}

// CheckActiveMirrorNow probes the currently active mirror once, updates cached health, and broadcasts mirror:health.
func (s *DesktopService) CheckActiveMirrorNow(ctx context.Context) (MirrorHealthStatus, error) {
	domain := s.activeDomain()
	proxyURL := s.effectiveProxyForTarget(domain)

	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	start := time.Now()
	check := zlib.ProbeDomainWithOptions(probeCtx, domain, zlib.DomainProbeOptions{
		ProxyURL: proxyURL,
		Path:     "/eapi/info/domains",
	})
	elapsed := time.Since(start).Milliseconds()
	if elapsed < 1 {
		elapsed = 1
	}

	online := check.Status == zlib.DomainStatusHealthy && check.ZLibEAPI
	statusStr := "unhealthy"
	if online {
		statusStr = "healthy"
	}
	result := MirrorHealthStatus{
		Domain:    domain,
		Status:    statusStr,
		Online:    online,
		LatencyMs: elapsed,
		Detail:    check.Detail,
		CheckedAt: time.Now().UnixMilli(),
	}

	// Ignore stale probe results if active domain changed mid-flight.
	if s.activeDomain() != domain {
		return s.getMirrorHealth(), nil
	}
	s.setMirrorHealth(result, true)
	return result, nil
}

// SetApp attaches the Wails v3 application instance for native dialogs and events.
func (s *DesktopService) SetApp(app *application.App) {
	s.mu.Lock()
	s.app = app
	s.mu.Unlock()
}

func (s *DesktopService) refreshAutoProxyWithMode(force bool, scanPorts bool) (string, bool) {
	s.mu.RLock()
	detectFn := s.detectLocalProxyFn
	autoEnabled := s.enableAutoProxy
	fallback := strings.TrimSpace(s.settings.ProxyURL)
	cached := s.autoProxyURL
	checkedAt := s.autoProxyCheckedAt
	s.mu.RUnlock()

	if detectFn == nil && !autoEnabled {
		return fallback, false
	}
	if !force && !checkedAt.IsZero() && time.Since(checkedAt) <= 5*time.Second {
		return cached, false
	}

	s.proxyDetectMu.Lock()
	defer s.proxyDetectMu.Unlock()

	s.mu.RLock()
	detectFn = s.detectLocalProxyFn
	autoEnabled = s.enableAutoProxy
	prevAuto := s.autoProxyURL
	checkedAt = s.autoProxyCheckedAt
	s.mu.RUnlock()

	if detectFn == nil && !autoEnabled {
		return prevAuto, false
	}
	if !force && !checkedAt.IsZero() && time.Since(checkedAt) <= 5*time.Second {
		return prevAuto, false
	}

	var detected string
	if detectFn != nil {
		detected = detectFn()
	} else {
		detected = DetectLocalProxyLight(prevAuto, scanPorts)
	}

	s.mu.Lock()
	s.autoProxyURL = detected
	s.autoProxyCheckedAt = time.Now()
	changed := prevAuto != detected
	needRebuild := s.client != nil && s.clientProxyURL != detected
	s.mu.Unlock()

	if needRebuild {
		s.rebuildClientFromDisk()
	}
	return detected, changed
}

func (s *DesktopService) refreshAutoProxy(force bool) string {
	p, _ := s.refreshAutoProxyWithMode(force, force)
	return p
}

// OnWindowFocus performs lightweight proxy change detection and conditional active-mirror health
// recovery when the user switches back to Noctua, guarded by a 3-second throttle.
func (s *DesktopService) OnWindowFocus(ctx context.Context) (WindowFocusResult, error) {
	s.mu.Lock()
	throttled := !s.lastFocusCheckAt.IsZero() && time.Since(s.lastFocusCheckAt) < 3*time.Second
	if !throttled {
		s.lastFocusCheckAt = time.Now()
	}
	s.mu.Unlock()

	h := s.getMirrorHealth()
	if throttled {
		return WindowFocusResult{
			Throttled:          true,
			CurrentHealthState: h.Status,
		}, nil
	}

	unhealthy := h.Status == "unhealthy" || (!h.Online && h.Status != "checking")
	_, proxyChanged := s.refreshAutoProxyWithMode(true, unhealthy)
	shouldRecheck := proxyChanged || unhealthy

	if shouldRecheck {
		recheckCtx, recheckCancel := context.WithCancel(context.Background())
		s.mu.Lock()
		prevCancel := s.focusRecheckCancel
		s.focusRecheckCancel = recheckCancel
		s.mu.Unlock()
		if prevCancel != nil {
			prevCancel()
		}

		go func() {
			timer := time.NewTimer(500 * time.Millisecond)
			defer timer.Stop()
			select {
			case <-recheckCtx.Done():
				return
			case <-timer.C:
				_, _ = s.CheckActiveMirrorNow(recheckCtx)
			}
		}()
	}

	return WindowFocusResult{
		ProxyChanged:       proxyChanged,
		RecheckedHealth:    shouldRecheck,
		CurrentHealthState: h.Status,
	}, nil
}

func (s *DesktopService) effectiveProxyURL() string {
	return s.refreshAutoProxy(false)
}

func (s *DesktopService) effectiveProxyForTarget(targetURL string) string {
	if isLoopbackURL(targetURL) {
		return ""
	}
	return s.effectiveProxyURL()
}

func (s *DesktopService) rebuildClientFromDisk() {
	s.mu.Lock()
	defer s.mu.Unlock()

	proxy := strings.TrimSpace(s.autoProxyURL)
	if proxy == "" && s.detectLocalProxyFn == nil && !s.enableAutoProxy {
		proxy = strings.TrimSpace(s.settings.ProxyURL)
	}

	var opts []zlib.ClientOption
	if proxy != "" {
		opts = append(opts, zlib.WithProxy(proxy))
	}

	sess, sessErr := config.LoadSession()
	if sessErr == nil && strings.TrimSpace(sess.Domain) != "" {
		if normalized, err := zlib.ParseAllowedDomain(sess.Domain); err == nil {
			opts = append(opts, zlib.WithDomain(normalized))
		}
	}

	client := zlib.NewClient(opts...)
	if cfgDir, err := config.Dir(); err == nil {
		client.SetCoverCacheDir(filepath.Join(cfgDir, "covers"))
	}

	loggedIn := false
	if sessErr == nil && len(sess.Cookies) > 0 {
		client.SetCookies(sess.Cookies)
		loggedIn = true
	}

	email := ""
	if cfg, err := config.LoadConfig(); err == nil {
		email = cfg.LastLoginEmail
	}

	s.client = client
	s.clientProxyURL = proxy
	s.loggedIn = loggedIn
	s.email = email
}

func (s *DesktopService) emit(name string, payload any) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil && app.Event != nil {
		app.Event.Emit(name, payload)
	}

	s.sseMu.Lock()
	for ch := range s.sseSubscribers {
		select {
		case ch <- sseEvent{Name: name, Data: payload}:
		default:
		}
	}
	s.sseMu.Unlock()
}

func (s *DesktopService) subscribeSSE() chan sseEvent {
	ch := make(chan sseEvent, 64)
	s.sseMu.Lock()
	s.sseSubscribers[ch] = struct{}{}
	s.sseMu.Unlock()
	return ch
}

func (s *DesktopService) unsubscribeSSE(ch chan sseEvent) {
	s.sseMu.Lock()
	delete(s.sseSubscribers, ch)
	close(ch)
	s.sseMu.Unlock()
}

func (s *DesktopService) getClient() (*zlib.Client, bool) {
	s.refreshAutoProxy(false)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.client, s.loggedIn
}

func (s *DesktopService) newHTTPTransport(proxyRaw string) http.RoundTripper {
	proxyRaw = strings.TrimSpace(proxyRaw)
	if proxyRaw == "" {
		return nil
	}
	if strings.EqualFold(proxyRaw, "direct") {
		if base, ok := http.DefaultTransport.(*http.Transport); ok {
			clone := base.Clone()
			clone.Proxy = nil
			return clone
		}
		return &http.Transport{Proxy: nil}
	}
	u, err := url.Parse(proxyRaw)
	if err != nil {
		return nil
	}
	if base, ok := http.DefaultTransport.(*http.Transport); ok {
		clone := base.Clone()
		clone.Proxy = func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
				return nil, nil
			}
			return u, nil
		}
		return clone
	}
	return &http.Transport{
		Proxy: func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
				return nil, nil
			}
			return u, nil
		},
	}
}

func (s *DesktopService) newWeReadClient() (*weread.Client, error) {
	creds, err := config.LoadWeRead()
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	proxyRaw := s.settings.WeReadProxyURL
	s.mu.RUnlock()

	opts := []weread.Option{
		weread.WithCredentials(creds),
		weread.WithCredentialsSaver(config.WeReadSaver(creds)),
	}
	if rt := s.newHTTPTransport(proxyRaw); rt != nil {
		opts = append(opts, weread.WithTransport(rt))
	}
	return weread.NewClient(opts...), nil
}

// GetBootstrapState returns auth, WeRead, Kindle, settings, mirrors, and tasks.
func (s *DesktopService) GetBootstrapState(ctx context.Context) (BootstrapState, error) {
	s.mu.RLock()
	client := s.client
	loggedIn := s.loggedIn
	email := s.email
	settings := s.settings.RedactForFrontend()
	profile := s.cachedProfile
	s.mu.RUnlock()

	domain := zlib.CurrentDefaultDomain()
	if client != nil {
		domain = client.Domain()
	}

	var wrState WeReadState
	if creds, err := config.LoadWeRead(); err == nil && creds.Valid() {
		wrState = WeReadState{
			LoggedIn: true,
			VID:      creds.VID,
			Name:     creds.Name,
		}
	}

	var kindleCfg zlib.KindleConfig
	if k, err := config.LoadKindleConfig(); err == nil {
		kindleCfg = k
	}

	return BootstrapState{
		AppVersion: s.resolveCurrentVersion(),
		Auth: AuthState{
			LoggedIn: loggedIn,
			Domain:   domain,
			Email:    email,
			Profile:  profile,
		},
		WeRead: wrState,
		Kindle: KindleState{
			Config:      kindleCfg,
			HasPassword: settings.HasKindlePwdHint,
		},
		Settings:     settings,
		KnownDomains: zlib.KnownDomains(),
		UserMirrors:  s.personalUserMirrors(),
		Tasks:        s.snapshotTasks(),
		MirrorHealth: s.getMirrorHealth(),
		UpdateStatus: s.getUpdateStatus(),
	}, nil
}

// SaveSettings persists desktop preferences and refreshes the active HTTP clients.
func (s *DesktopService) SaveSettings(ctx context.Context, next DesktopSettings) (BootstrapState, error) {
	s.mu.Lock()
	next.ProxyURL = ""
	// Keep stored Kindle password & cached remote mirrors if UI omitted them.
	if strings.TrimSpace(next.KindlePassword) == "" {
		next.KindlePassword = s.settings.KindlePassword
	}
	if len(next.RemoteMirrors) == 0 && len(s.settings.RemoteMirrors) > 0 {
		next.RemoteMirrors = append([]string(nil), s.settings.RemoteMirrors...)
	}
	if next.CachedProfile == nil && s.settings.CachedProfile != nil {
		cp := *s.settings.CachedProfile
		next.CachedProfile = &cp
	}
	if strings.TrimSpace(next.DownloadDir) == "" {
		next.DownloadDir = defaultDownloadDir()
	}
	next.DownloadDir = expandHome(next.DownloadDir)
	cleanedDirs := make([]string, 0, len(next.LibraryDirs))
	seenDir := make(map[string]struct{})
	for _, d := range next.LibraryDirs {
		d = strings.TrimSpace(expandHome(d))
		if d == "" {
			continue
		}
		if _, ok := seenDir[d]; !ok {
			seenDir[d] = struct{}{}
			cleanedDirs = append(cleanedDirs, d)
		}
	}
	next.LibraryDirs = cleanedDirs
	if err := os.MkdirAll(next.DownloadDir, 0o755); err != nil {
		s.mu.Unlock()
		return BootstrapState{}, fmt.Errorf("无法创建下载目录: %w", err)
	}
	if err := SaveDesktopSettings(next); err != nil {
		s.mu.Unlock()
		return BootstrapState{}, err
	}
	s.settings = next
	s.mu.Unlock()

	s.applyTrustedMirrors()
	s.rebuildClientFromDisk()
	s.triggerHealthCheck()
	return s.GetBootstrapState(ctx)
}

func expandHome(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" || strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			if path == "~" {
				return home
			}
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

// AddUserMirror validates and saves a trusted custom Z-Library mirror.
func (s *DesktopService) AddUserMirror(ctx context.Context, rawURL string) ([]string, error) {
	origin, err := zlib.ParseMirrorOrigin(rawURL)
	if err != nil {
		return nil, err
	}
	if zlib.IsBuiltInDomain(origin) {
		return s.personalUserMirrors(), nil
	}
	err = config.UpdateConfig(func(c *config.Config) {
		for _, m := range c.UserMirrors {
			if strings.EqualFold(m, origin) {
				return
			}
		}
		c.UserMirrors = append(c.UserMirrors, origin)
	})
	if err != nil {
		return nil, err
	}
	s.applyTrustedMirrors()
	return s.personalUserMirrors(), nil
}

// RemoveUserMirror deletes a user-added mirror from config.json.
func (s *DesktopService) RemoveUserMirror(ctx context.Context, rawURL string) ([]string, error) {
	origin, err := zlib.ParseMirrorOrigin(rawURL)
	if err != nil {
		origin = strings.TrimRight(strings.TrimSpace(rawURL), "/")
	}
	var updated []string
	err = config.UpdateConfig(func(c *config.Config) {
		for _, m := range c.UserMirrors {
			if !strings.EqualFold(m, origin) {
				updated = append(updated, m)
			}
		}
		c.UserMirrors = updated
	})
	if err != nil {
		return nil, err
	}
	s.applyTrustedMirrors()
	return s.personalUserMirrors(), nil
}

// PickDirectory opens a native macOS/desktop directory picker dialog.
func (s *DesktopService) PickDirectory(ctx context.Context, defaultDir string) (string, error) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil || app.Dialog == nil {
		return "", errors.New("当前处于无窗口预览模式，请直接输入或粘贴目录路径")
	}
	dlg := app.Dialog.OpenFile().
		SetTitle("选择书库 / 下载文件夹").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true)
	if d := expandHome(defaultDir); d != "" {
		dlg.SetDirectory(d)
	}
	return dlg.PromptForSingleSelection()
}

// PickEbookFiles opens a native file picker for importing e-books.
func (s *DesktopService) PickEbookFiles(ctx context.Context) ([]string, error) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app == nil || app.Dialog == nil {
		return nil, errors.New("当前处于无窗口预览模式，请直接拖入文件或使用命令行")
	}
	return app.Dialog.OpenFile().
		SetTitle("选择要导入的电子书").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("电子书格式", "*.epub;*.pdf;*.mobi;*.azw;*.azw3;*.fb2;*.docx").
		PromptForMultipleSelection()
}

// ProbeMirrors checks all known & custom Z-Library mirrors concurrently for EAPI readiness.
func (s *DesktopService) ProbeMirrors(ctx context.Context) ([]MirrorCheckResult, error) {
	domains := zlib.KnownDomains()
	proxyURL := s.refreshAutoProxy(true)

	results := make([]MirrorCheckResult, len(domains))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for i, domain := range domains {
		wg.Add(1)
		go func(idx int, dom string) {
			defer wg.Done()
			start := time.Now()
			domProxy := proxyURL
			if isLoopbackURL(dom) {
				domProxy = ""
			}
			check := zlib.ProbeDomainWithOptions(ctx, dom, zlib.DomainProbeOptions{
				ProxyURL: domProxy,
				Path:     "/eapi/info/domains",
			})
			elapsed := time.Since(start).Milliseconds()
			item := MirrorCheckResult{
				Domain:      check.Domain,
				Status:      string(check.Status),
				HTTPStatus:  check.HTTPStatus,
				FinalURL:    check.FinalURL,
				Detail:      check.Detail,
				ZLibEAPI:    check.ZLibEAPI,
				LatencyMs:   elapsed,
				Recommended: check.Status == zlib.DomainStatusHealthy && check.ZLibEAPI,
			}
			mu.Lock()
			results[idx] = item
			mu.Unlock()
			s.emit("mirror:probe", item)
		}(i, domain)
	}
	wg.Wait()

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Recommended != results[j].Recommended {
			return results[i].Recommended
		}
		iHealthy := results[i].Status == string(zlib.DomainStatusHealthy)
		jHealthy := results[j].Status == string(zlib.DomainStatusHealthy)
		if iHealthy != jHealthy {
			return iHealthy
		}
		return results[i].LatencyMs < results[j].LatencyMs
	})
	return results, nil
}

// SwitchDomain switches the active Z-Library mirror domain and persists it to session.json.
func (s *DesktopService) SwitchDomain(ctx context.Context, domain string) (BootstrapState, error) {
	normalized, err := zlib.ParseAllowedDomain(domain)
	if err != nil {
		return BootstrapState{}, err
	}

	s.mu.Lock()
	if s.client != nil {
		s.client.SetDomain(normalized)
	}
	loggedIn := s.loggedIn
	s.mu.Unlock()

	if loggedIn {
		if sess, err := config.LoadSession(); err == nil {
			sess.Domain = normalized
			if sess.Mode == "" {
				sess.Mode = "eapi"
			}
			if err := config.SaveSession(sess); err != nil {
				return BootstrapState{}, err
			}
		}
	}
	s.setMirrorHealth(MirrorHealthStatus{
		Domain: normalized,
		Status: "checking",
	}, true)
	s.triggerHealthCheck()
	return s.GetBootstrapState(ctx)
}

// SetMirrorMode persists whether mirror selection is automatic ("auto") or manual ("manual").
func (s *DesktopService) SetMirrorMode(ctx context.Context, mode string) (BootstrapState, error) {
	if mode != "manual" {
		mode = "auto"
	}
	s.mu.Lock()
	next := s.settings
	next.MirrorMode = mode
	if err := SaveDesktopSettings(next); err != nil {
		s.mu.Unlock()
		return BootstrapState{}, err
	}
	s.settings = next
	s.mu.Unlock()
	return s.GetBootstrapState(ctx)
}

// ProbeAndApplyMirrors probes all mirrors concurrently, persists auto/manual preference,
// automatically applies the lowest-latency healthy mirror when autoSelect is true, and updates live health.
func (s *DesktopService) ProbeAndApplyMirrors(ctx context.Context, autoSelect bool) (ProbeApplyResult, error) {
	mode := "manual"
	if autoSelect {
		mode = "auto"
	}
	s.mu.Lock()
	nextSettings := s.settings
	nextSettings.MirrorMode = mode
	if err := SaveDesktopSettings(nextSettings); err == nil {
		s.settings = nextSettings
	}
	s.mu.Unlock()

	syncCtx, syncCancel := context.WithTimeout(ctx, 3*time.Second)
	_, _ = s.SyncRemoteMirrors(syncCtx)
	syncCancel()

	results, err := s.ProbeMirrors(ctx)
	if err != nil {
		return ProbeApplyResult{}, err
	}

	prevDomain := s.activeDomain()
	appliedDomain := prevDomain
	autoSwitched := false

	var best *MirrorCheckResult
	var currentRes *MirrorCheckResult
	for i := range results {
		item := &results[i]
		if item.Recommended && best == nil {
			best = item
		}
		if strings.EqualFold(item.Domain, prevDomain) {
			currentRes = item
		}
	}

	if autoSelect && best != nil {
		appliedDomain = best.Domain
		if !strings.EqualFold(best.Domain, prevDomain) {
			if _, switchErr := s.switchDomainWithoutReprobe(best.Domain); switchErr == nil {
				autoSwitched = true
			}
		}
		s.setMirrorHealth(MirrorHealthStatus{
			Domain:    appliedDomain,
			Status:    "healthy",
			Online:    true,
			LatencyMs: max(int64(1), best.LatencyMs),
			Detail:    best.Detail,
			CheckedAt: time.Now().UnixMilli(),
		}, true)
	} else if currentRes != nil {
		online := currentRes.Recommended
		statusStr := "unhealthy"
		if online {
			statusStr = "healthy"
		}
		s.setMirrorHealth(MirrorHealthStatus{
			Domain:    appliedDomain,
			Status:    statusStr,
			Online:    online,
			LatencyMs: max(int64(1), currentRes.LatencyMs),
			Detail:    currentRes.Detail,
			CheckedAt: time.Now().UnixMilli(),
		}, true)
	}

	state, err := s.GetBootstrapState(ctx)
	if err != nil {
		return ProbeApplyResult{}, err
	}
	return ProbeApplyResult{
		Results:       results,
		AppliedDomain: appliedDomain,
		AutoSwitched:  autoSwitched,
		Bootstrap:     state,
	}, nil
}

func (s *DesktopService) switchDomainWithoutReprobe(domain string) (string, error) {
	normalized, err := zlib.ParseAllowedDomain(domain)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	if s.client != nil {
		s.client.SetDomain(normalized)
	}
	loggedIn := s.loggedIn
	s.mu.Unlock()

	if loggedIn {
		if sess, err := config.LoadSession(); err == nil {
			sess.Domain = normalized
			if sess.Mode == "" {
				sess.Mode = "eapi"
			}
			if err := config.SaveSession(sess); err != nil {
				return "", err
			}
		}
	}
	return normalized, nil
}

// AutoSelectMirror probes all known mirrors with a 5s timeout and switches to the fastest healthy EAPI mirror.
func (s *DesktopService) AutoSelectMirror(ctx context.Context) (BootstrapState, error) {
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	results, err := s.ProbeMirrors(probeCtx)
	if err != nil {
		return s.GetBootstrapState(ctx)
	}
	for _, item := range results {
		if item.Recommended {
			if _, switchErr := s.switchDomainWithoutReprobe(item.Domain); switchErr == nil {
				s.setMirrorHealth(MirrorHealthStatus{
					Domain:    item.Domain,
					Status:    "healthy",
					Online:    true,
					LatencyMs: max(int64(1), item.LatencyMs),
					Detail:    item.Detail,
					CheckedAt: time.Now().UnixMilli(),
				}, true)
			}
			return s.GetBootstrapState(ctx)
		}
	}
	return s.GetBootstrapState(ctx)
}

// LoginZLib logs in with email and password against the selected mirror.
func (s *DesktopService) LoginZLib(ctx context.Context, domain, email, password string) (BootstrapState, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = zlib.CurrentDefaultDomain()
	}
	normalized, err := zlib.ParseAllowedDomain(domain)
	if err != nil {
		return BootstrapState{}, err
	}
	email = strings.TrimSpace(email)
	if email == "" || password == "" {
		return BootstrapState{}, errors.New("请输入邮箱和密码")
	}

	proxyURL := s.effectiveProxyForTarget(normalized)

	opts := []zlib.ClientOption{zlib.WithDomain(normalized)}
	if proxyURL != "" {
		opts = append(opts, zlib.WithProxy(proxyURL))
	}
	client := zlib.NewClient(opts...)
	if cfgDir, err := config.Dir(); err == nil {
		client.SetCoverCacheDir(filepath.Join(cfgDir, "covers"))
	}

	if err := client.LoginEAPIContext(ctx, email, password); err != nil {
		return BootstrapState{}, err
	}
	profile, err := client.GetProfileContext(ctx)
	if err != nil {
		return BootstrapState{}, fmt.Errorf("登录已通过但获取账号信息失败: %w", err)
	}

	sess := config.Session{
		Cookies: client.Cookies(),
		Domain:  normalized,
		Mode:    "eapi",
	}
	if err := config.SaveSession(sess); err != nil {
		return BootstrapState{}, err
	}
	_ = config.UpdateConfig(func(c *config.Config) {
		c.LastLoginEmail = email
	})

	s.mu.Lock()
	s.client = client
	s.loggedIn = true
	s.email = email
	s.cachedProfile = &profile
	cp := profile
	s.settings.CachedProfile = &cp
	nextSettings := s.settings
	s.mu.Unlock()
	_ = SaveDesktopSettings(nextSettings)
	s.triggerHealthCheck()

	return s.GetBootstrapState(ctx)
}

// ImportCookiesZLib parses browser cookies (JSON array/map, Netscape format, or raw Cookie header),
// verifies them with /eapi/user/profile, and saves session.json.
func (s *DesktopService) ImportCookiesZLib(ctx context.Context, domain, rawCookies string) (BootstrapState, error) {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		domain = zlib.CurrentDefaultDomain()
	}
	normalized, err := zlib.ParseAllowedDomain(domain)
	if err != nil {
		return BootstrapState{}, err
	}
	cookies, err := parseFlexibleCookies(rawCookies)
	if err != nil {
		return BootstrapState{}, err
	}

	proxyURL := s.effectiveProxyForTarget(normalized)

	opts := []zlib.ClientOption{zlib.WithDomain(normalized)}
	if proxyURL != "" {
		opts = append(opts, zlib.WithProxy(proxyURL))
	}
	client := zlib.NewClient(opts...)
	if cfgDir, err := config.Dir(); err == nil {
		client.SetCoverCacheDir(filepath.Join(cfgDir, "covers"))
	}
	client.SetCookies(cookies)

	profile, err := client.GetProfileContext(ctx)
	if err != nil {
		return BootstrapState{}, fmt.Errorf("Cookie 验证失败，请确认镜像域名匹配且未过期: %w", err)
	}

	sess := config.Session{
		Cookies: client.Cookies(),
		Domain:  normalized,
		Mode:    "eapi",
	}
	if err := config.SaveSession(sess); err != nil {
		return BootstrapState{}, err
	}
	if profile.Email != "" {
		_ = config.UpdateConfig(func(c *config.Config) {
			c.LastLoginEmail = profile.Email
		})
	}

	s.mu.Lock()
	s.client = client
	s.loggedIn = true
	s.email = profile.Email
	s.cachedProfile = &profile
	cp := profile
	s.settings.CachedProfile = &cp
	nextSettings := s.settings
	s.mu.Unlock()
	_ = SaveDesktopSettings(nextSettings)
	s.triggerHealthCheck()

	return s.GetBootstrapState(ctx)
}

// parseFlexibleCookies accepts JSON array, JSON object, Netscape cookies.txt, or raw header strings.
func parseFlexibleCookies(raw string) (map[string]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("请粘贴 Cookie 内容")
	}

	out := make(map[string]string)

	// 1. JSON array (Cookie-Editor / EditThisCookie)
	if strings.HasPrefix(trimmed, "[") {
		var items []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		if err := json.Unmarshal([]byte(trimmed), &items); err == nil {
			for _, item := range items {
				if k := strings.TrimSpace(item.Name); k != "" {
					out[k] = item.Value
				}
			}
			if len(out) > 0 {
				return validateZLibCookies(out)
			}
		}
	}

	// 2. JSON object {"remix_userid": "...", "remix_userkey": "..."}
	if strings.HasPrefix(trimmed, "{") {
		var kv map[string]string
		if err := json.Unmarshal([]byte(trimmed), &kv); err == nil {
			for k, v := range kv {
				if key := strings.TrimSpace(k); key != "" && v != "" {
					out[key] = v
				}
			}
			if len(out) > 0 {
				return validateZLibCookies(out)
			}
		}
	}

	// 3. Netscape cookies.txt or multi-line key=value
	if strings.Contains(trimmed, "\t") || strings.Contains(trimmed, "\n") {
		scanner := bufio.NewScanner(strings.NewReader(trimmed))
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			fields := strings.Split(line, "\t")
			if len(fields) >= 7 {
				name := strings.TrimSpace(fields[5])
				val := strings.TrimSpace(fields[6])
				if name != "" {
					out[name] = val
				}
				continue
			}
			if k, v, ok := strings.Cut(line, "="); ok {
				if key := strings.TrimSpace(k); key != "" {
					out[key] = strings.TrimSpace(v)
				}
			}
		}
		if len(out) > 0 {
			return validateZLibCookies(out)
		}
	}

	// 4. Raw Cookie header string: "remix_userid=123; remix_userkey=abc"
	header := strings.TrimPrefix(trimmed, "Cookie:")
	header = strings.TrimPrefix(header, "cookie:")
	for _, part := range strings.Split(header, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if k, v, ok := strings.Cut(part, "="); ok {
			if key := strings.TrimSpace(k); key != "" {
				out[key] = strings.TrimSpace(v)
			}
		}
	}
	return validateZLibCookies(out)
}

func validateZLibCookies(cookies map[string]string) (map[string]string, error) {
	if len(cookies) == 0 {
		return nil, errors.New("未能从输入中解析出有效 Cookie")
	}
	if cookies["remix_userid"] == "" && cookies["remix_userkey"] == "" {
		return nil, errors.New("Cookie 中缺少 remix_userid 或 remix_userkey")
	}
	return cookies, nil
}

// LogoutZLib clears the current Z-Library session.
func (s *DesktopService) LogoutZLib(ctx context.Context) (BootstrapState, error) {
	s.mu.Lock()
	if s.client != nil {
		s.client.Logout()
	}
	s.loggedIn = false
	s.cachedProfile = nil
	s.settings.CachedProfile = nil
	nextSettings := s.settings
	s.mu.Unlock()

	_ = SaveDesktopSettings(nextSettings)
	_ = RemoveQueryCacheFile()

	if _, err := config.RemoveSession(); err != nil {
		return BootstrapState{}, err
	}
	return s.GetBootstrapState(ctx)
}

// RefreshProfile fetches the latest user profile and download quota.
func (s *DesktopService) RefreshProfile(ctx context.Context) (*zlib.UserProfile, error) {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return nil, zlib.ErrNotLoggedIn
	}
	profile, err := client.GetProfileContext(ctx)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.cachedProfile = &profile
	cp := profile
	s.settings.CachedProfile = &cp
	nextSettings := s.settings
	s.mu.Unlock()
	_ = SaveDesktopSettings(nextSettings)
	return &profile, nil
}

// LoadQueryCache reads the persisted TanStack Query snapshot from ~/.config/zlib/query_cache.json.
func (s *DesktopService) LoadQueryCache(_ context.Context) (string, error) {
	return LoadQueryCacheFile()
}

// SaveQueryCache persists the serialized TanStack Query snapshot to ~/.config/zlib/query_cache.json.
func (s *DesktopService) SaveQueryCache(_ context.Context, raw string) error {
	return SaveQueryCacheFile(raw)
}

// ClearQueryCache deletes ~/.config/zlib/query_cache.json.
func (s *DesktopService) ClearQueryCache(_ context.Context) error {
	return RemoveQueryCacheFile()
}

// SearchBooks queries Z-Library EAPI search with optional filters.
func (s *DesktopService) SearchBooks(ctx context.Context, req SearchRequest) (zlib.SearchResult, error) {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return zlib.SearchResult{}, zlib.ErrNotLoggedIn
	}
	if req.Page <= 0 {
		req.Page = 1
	}
	if req.Count <= 0 {
		req.Count = 24
	}
	opts := &zlib.SearchOptions{
		Exact:    req.Exact,
		FromYear: req.FromYear,
		ToYear:   req.ToYear,
		Order:    zlib.OrderOption(strings.TrimSpace(req.Order)),
	}
	for _, lang := range req.Languages {
		if l := strings.ToLower(strings.TrimSpace(lang)); l != "" {
			opts.Languages = append(opts.Languages, zlib.Language(l))
		}
	}
	for _, ext := range req.Extensions {
		if e := strings.ToUpper(strings.TrimSpace(ext)); e != "" {
			opts.Extensions = append(opts.Extensions, zlib.Extension(e))
		}
	}
	return client.SearchContext(ctx, strings.TrimSpace(req.Query), req.Page, req.Count, opts)
}

// GetFeed fetches curated Z-Library shelves: popular, recommended, favorites, history.
func (s *DesktopService) GetFeed(ctx context.Context, kind string, page int) (any, error) {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return nil, zlib.ErrNotLoggedIn
	}
	if page <= 0 {
		page = 1
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "popular":
		books, err := client.MostPopularBooksContext(ctx)
		if err != nil {
			return nil, err
		}
		return zlib.SearchResult{Books: books, Page: 1, TotalPages: 1}, nil
	case "recommended":
		books, err := client.RecommendedBooksContext(ctx)
		if err != nil {
			return nil, err
		}
		return zlib.SearchResult{Books: books, Page: 1, TotalPages: 1}, nil
	case "favorites":
		return client.SavedBooksContext(ctx, page)
	case "history":
		return client.DownloadHistoryContext(ctx, page)
	default:
		return nil, fmt.Errorf("不支持的书单类型: %s", kind)
	}
}

// GetBookDetail fetches full metadata and download link for an id:hash reference.
func (s *DesktopService) GetBookDetail(ctx context.Context, ref string) (zlib.Book, error) {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return zlib.Book{}, zlib.ErrNotLoggedIn
	}
	return client.FetchBookContext(ctx, ref)
}

// DeleteHistoryItem removes an entry from Z-Library's remote download history.
func (s *DesktopService) DeleteHistoryItem(ctx context.Context, ref string) error {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return zlib.ErrNotLoggedIn
	}
	return client.DeleteDownloadHistoryContext(ctx, ref)
}

func isCleanRegistrationWebPage(statusCode int, body string) bool {
	if statusCode == http.StatusNotFound || statusCode >= 520 {
		return false
	}
	lower := strings.ToLower(body)
	if strings.Contains(lower, "suspected phishing") {
		return false
	}
	if strings.Contains(lower, "access denied | diamwall") {
		return false
	}
	return statusCode >= 200 && (statusCode < 400 || statusCode == http.StatusServiceUnavailable)
}

func checkMirrorWebClean(ctx context.Context, origin, proxyURL string) bool {
	checkCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()

	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(proxyURL) != "" && !isLoopbackURL(origin) {
		if pu, err := url.Parse(strings.TrimSpace(proxyURL)); err == nil {
			transport.Proxy = func(req *http.Request) (*url.URL, error) {
				if req != nil && req.URL != nil && isLoopbackHost(req.URL.Hostname()) {
					return nil, nil
				}
				return pu, nil
			}
		}
	}
	hc := &http.Client{
		Transport: transport,
		Timeout:   3500 * time.Millisecond,
	}
	req, err := http.NewRequestWithContext(checkCtx, http.MethodGet, strings.TrimRight(origin, "/")+"/", nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := hc.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	buf, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
	return isCleanRegistrationHTML(resp.StatusCode, string(buf))
}

func isCleanRegistrationHTML(statusCode int, body string) bool {
	return isCleanRegistrationWebPage(statusCode, body)
}

// ResolveRegistrationURL picks the fastest verified Z-Library mirror whose web pages are clean
// (skipping any mirror flagged with a Cloudflare phishing interstitial or DiamWall block)
// and returns its /registration URL.
func (s *DesktopService) ResolveRegistrationURL(ctx context.Context, preferredDomain string) (string, error) {
	proxyURL := s.effectiveProxyURL()

	candidate := strings.TrimSpace(preferredDomain)
	if candidate == "" {
		candidate = s.activeDomain()
	}
	normalizedPreferred, prefErr := zlib.ParseAllowedDomain(candidate)

	// Fast path: if preferred domain is already verified EAPI-healthy and its web root is clean, use it.
	if prefErr == nil {
		eapiCheck := zlib.ProbeDomainWithOptions(ctx, normalizedPreferred, zlib.DomainProbeOptions{
			ProxyURL: proxyURL,
			Path:     "/eapi/info/domains",
		})
		if eapiCheck.Status == zlib.DomainStatusHealthy && eapiCheck.ZLibEAPI && checkMirrorWebClean(ctx, normalizedPreferred, proxyURL) {
			return normalizedPreferred + "/registration", nil
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if results, err := s.ProbeMirrors(probeCtx); err == nil {
		var firstRecommended string
		for _, item := range results {
			if !item.Recommended {
				continue
			}
			if firstRecommended == "" {
				firstRecommended = item.Domain
			}
			if checkMirrorWebClean(ctx, item.Domain, proxyURL) {
				return item.Domain + "/registration", nil
			}
		}
		if firstRecommended != "" {
			return firstRecommended + "/registration", nil
		}
	}

	if prefErr == nil {
		return normalizedPreferred + "/registration", nil
	}
	return "https://z-lib.gd/registration", nil
}

// OpenRegistrationPage resolves the cleanest reachable official Z-Library registration URL
// and opens it in the user's default system browser.
func (s *DesktopService) OpenRegistrationPage(ctx context.Context, preferredDomain string) (string, error) {
	regURL, err := s.ResolveRegistrationURL(ctx, preferredDomain)
	if err != nil {
		return "", err
	}
	if err := s.OpenExternalURL(regURL); err != nil {
		return "", err
	}
	return regURL, nil
}

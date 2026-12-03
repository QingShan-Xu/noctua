package main

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/mod/semver"
)

// appVersion is injected at build time via -ldflags "-X main.appVersion=vX.Y.Z".
var appVersion = "v0.1.4"

const (
	defaultUpdateAPIURL    = "https://api.github.com/repos/QingShan-Xu/noctua/releases/latest"
	defaultReleasesPageURL = "https://github.com/QingShan-Xu/noctua/releases/latest"
	maxChecksumBytes       = 1 << 20   // 1 MiB
	maxInstallerBytes      = 512 << 20 // 512 MiB
)

type ghReleasePayload struct {
	TagName     string           `json:"tag_name"`
	Name        string           `json:"name"`
	HTMLURL     string           `json:"html_url"`
	Body        string           `json:"body"`
	PublishedAt string           `json:"published_at"`
	Draft       bool             `json:"draft"`
	Prerelease  bool             `json:"prerelease"`
	Assets      []ghReleaseAsset `json:"assets"`
}

type ghReleaseAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if !strings.HasPrefix(v, "v") && !strings.HasPrefix(v, "V") {
		v = "v" + v
	}
	if strings.HasPrefix(v, "V") {
		v = "v" + v[1:]
	}
	return v
}

func currentAppVersion() string {
	v := normalizeVersion(appVersion)
	if v == "" {
		return "v0.1.0"
	}
	return v
}

func isNewerVersion(current, latest string) bool {
	c := normalizeVersion(current)
	l := normalizeVersion(latest)
	if !semver.IsValid(c) || !semver.IsValid(l) {
		return false
	}
	return semver.Compare(l, c) > 0
}

func selectPlatformAsset(assets []ghReleaseAsset, goos, goarch string) (installer *ghReleaseAsset, checksumURL string) {
	for i := range assets {
		nameLower := strings.ToLower(strings.TrimSpace(assets[i].Name))
		if nameLower == "sha256sums.txt" || nameLower == "checksums.txt" {
			checksumURL = assets[i].BrowserDownloadURL
		}
	}

	var best *ghReleaseAsset
	bestScore := -1

	for i := range assets {
		a := &assets[i]
		name := strings.ToLower(strings.TrimSpace(a.Name))
		if name == "" || strings.HasSuffix(name, ".txt") || strings.HasSuffix(name, ".sig") || strings.HasSuffix(name, ".sha256") {
			continue
		}
		score := scoreAssetForPlatform(name, goos, goarch)
		if score > bestScore {
			bestScore = score
			best = a
		}
	}
	return best, checksumURL
}

func scoreAssetForPlatform(nameLower, goos, goarch string) int {
	switch goos {
	case "darwin":
		if strings.HasSuffix(nameLower, ".dmg") {
			if strings.Contains(nameLower, "universal") {
				return 100
			}
			if strings.Contains(nameLower, goarch) {
				return 95
			}
			return 80
		}
		if strings.HasSuffix(nameLower, ".app.zip") || (strings.Contains(nameLower, "macos") && strings.HasSuffix(nameLower, ".zip")) {
			if strings.Contains(nameLower, "universal") {
				return 75
			}
			if strings.Contains(nameLower, goarch) {
				return 70
			}
			return 60
		}
	case "windows":
		if strings.Contains(nameLower, "windows") || strings.Contains(nameLower, "win") {
			if strings.HasSuffix(nameLower, ".exe") || strings.HasSuffix(nameLower, ".msi") {
				if strings.Contains(nameLower, goarch) || (goarch == "amd64" && strings.Contains(nameLower, "x64")) {
					return 100
				}
				return 85
			}
			if strings.HasSuffix(nameLower, ".zip") {
				if strings.Contains(nameLower, goarch) || (goarch == "amd64" && strings.Contains(nameLower, "x64")) {
					return 90
				}
				return 75
			}
		}
	case "linux":
		if strings.Contains(nameLower, "linux") {
			if strings.HasSuffix(nameLower, ".appimage") {
				if strings.Contains(nameLower, goarch) || (goarch == "amd64" && strings.Contains(nameLower, "x86_64")) {
					return 95
				}
			}
			if strings.HasSuffix(nameLower, ".tar.gz") || strings.HasSuffix(nameLower, ".tgz") {
				if strings.Contains(nameLower, goarch) || (goarch == "amd64" && strings.Contains(nameLower, "x86_64")) {
					return 90
				}
				return 75
			}
		}
	}
	return -1
}

func parseSHA256Checksum(checksumBody []byte, assetName string) (string, error) {
	target := strings.TrimSpace(assetName)
	if target == "" {
		return "", errors.New("缺少安装包文件名")
	}
	scanner := bufio.NewScanner(strings.NewReader(string(checksumBody)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(strings.TrimSpace(fields[0]))
		file := strings.TrimPrefix(strings.TrimSpace(fields[1]), "*")
		file = filepath.Base(file)
		if file == target || strings.EqualFold(file, target) {
			if len(sum) != 64 {
				return "", fmt.Errorf("校验文件中 %s 的 SHA-256 格式无效", target)
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("SHA256SUMS.txt 中未找到 %s 的校验记录", target)
}

func (s *DesktopService) getUpdateStatus() UpdateStatus {
	s.updateMu.RLock()
	defer s.updateMu.RUnlock()
	st := s.updateStatus
	if st.CurrentVersion == "" {
		st.CurrentVersion = currentAppVersion()
	}
	if st.State == "" {
		st.State = "idle"
	}
	if st.ReleaseURL == "" {
		st.ReleaseURL = defaultReleasesPageURL
	}
	return st
}

func (s *DesktopService) setUpdateStatus(st UpdateStatus, broadcast bool) {
	if st.CurrentVersion == "" {
		st.CurrentVersion = currentAppVersion()
	}
	s.updateMu.Lock()
	s.updateStatus = st
	s.updateMu.Unlock()
	if broadcast {
		s.emit("update:status", st)
	}
}

func (s *DesktopService) newUpdateHTTPClient(timeout time.Duration) *http.Client {
	s.mu.RLock()
	proxyRaw := s.settings.ProxyURL
	s.mu.RUnlock()
	client := &http.Client{Timeout: timeout}
	if rt := s.newHTTPTransport(proxyRaw); rt != nil {
		client.Transport = rt
	}
	return client
}

func (s *DesktopService) resolveUpdateAPIURL() string {
	s.updateMu.RLock()
	custom := strings.TrimSpace(s.updateAPIURL)
	s.updateMu.RUnlock()
	if custom != "" {
		return custom
	}
	return defaultUpdateAPIURL
}

func (s *DesktopService) resolveCurrentVersion() string {
	s.updateMu.RLock()
	custom := strings.TrimSpace(s.updateVersionOverride)
	s.updateMu.RUnlock()
	if custom != "" {
		return normalizeVersion(custom)
	}
	return currentAppVersion()
}

// CheckForUpdate queries GitHub Releases for the latest Noctua version and platform installer.
func (s *DesktopService) CheckForUpdate(ctx context.Context) (UpdateStatus, error) {
	return s.checkForUpdate(ctx, runtime.GOOS, runtime.GOARCH)
}

func (s *DesktopService) checkForUpdate(ctx context.Context, goos, goarch string) (UpdateStatus, error) {
	cur := s.resolveCurrentVersion()

	prev := s.getUpdateStatus()
	// Avoid interrupting an active download or install.
	if prev.State == "downloading" || prev.State == "verifying" || prev.State == "installing" {
		return prev, nil
	}

	checking := prev
	checking.CurrentVersion = cur
	checking.State = "checking"
	checking.Error = ""
	s.setUpdateStatus(checking, true)

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	apiURL := s.resolveUpdateAPIURL()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return s.failUpdateCheck(prev, cur, err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Noctua/"+cur)

	resp, err := s.newUpdateHTTPClient(15 * time.Second).Do(req)
	if err != nil {
		return s.failUpdateCheck(prev, cur, fmt.Errorf("检查更新失败: %w", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		st := UpdateStatus{
			CurrentVersion: cur,
			LatestVersion:  cur,
			HasUpdate:      false,
			State:          "up_to_date",
			ReleaseURL:     defaultReleasesPageURL,
			CheckedAt:      time.Now().Unix(),
		}
		s.setUpdateStatus(st, true)
		return st, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return s.failUpdateCheck(prev, cur, fmt.Errorf("GitHub API 返回状态 %d", resp.StatusCode))
	}

	var rel ghReleasePayload
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&rel); err != nil {
		return s.failUpdateCheck(prev, cur, fmt.Errorf("解析版本信息失败: %w", err))
	}

	latest := normalizeVersion(rel.TagName)
	if latest == "" {
		return s.failUpdateCheck(prev, cur, errors.New("未解析到有效版本号"))
	}

	hasUpdate := isNewerVersion(cur, latest)
	asset, checksumURL := selectPlatformAsset(rel.Assets, goos, goarch)

	s.mu.RLock()
	ignoredVer := normalizeVersion(s.settings.IgnoredUpdateVersion)
	s.mu.RUnlock()

	releaseURL := strings.TrimSpace(rel.HTMLURL)
	if releaseURL == "" {
		releaseURL = defaultReleasesPageURL
	}

	st := UpdateStatus{
		CurrentVersion: cur,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		Ignored:        hasUpdate && ignoredVer != "" && ignoredVer == latest,
		State:          "up_to_date",
		ReleaseURL:     releaseURL,
		ReleaseNotes:   strings.TrimSpace(rel.Body),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		ChecksumURL:    checksumURL,
		CheckedAt:      time.Now().Unix(),
	}
	if asset != nil {
		st.AssetName = asset.Name
		st.AssetURL = asset.BrowserDownloadURL
		st.AssetSize = asset.Size
	}
	if hasUpdate {
		st.State = "available"
		// If we already verified and saved this exact version's installer on disk, keep ready state.
		if prev.State == "ready" && prev.LatestVersion == latest && prev.FilePath != "" {
			if _, statErr := os.Stat(prev.FilePath); statErr == nil {
				st.State = "ready"
				st.FilePath = prev.FilePath
				st.SHA256Verified = prev.SHA256Verified
				st.Downloaded = prev.Downloaded
				st.Total = prev.Total
				st.Percent = 100
			}
		}
	}

	s.setUpdateStatus(st, true)
	return st, nil
}

func (s *DesktopService) failUpdateCheck(prev UpdateStatus, cur string, err error) (UpdateStatus, error) {
	st := prev
	st.CurrentVersion = cur
	st.State = "error"
	st.Error = err.Error()
	st.CheckedAt = time.Now().Unix()
	if st.ReleaseURL == "" {
		st.ReleaseURL = defaultReleasesPageURL
	}
	s.setUpdateStatus(st, true)
	return st, err
}

func (s *DesktopService) updateDownloadDir() (string, error) {
	s.updateMu.RLock()
	custom := strings.TrimSpace(s.updateDownloadDirOverride)
	s.updateMu.RUnlock()
	if custom != "" {
		if err := os.MkdirAll(custom, 0o755); err != nil {
			return "", err
		}
		return custom, nil
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		dl := filepath.Join(home, "Downloads")
		if err := os.MkdirAll(dl, 0o755); err == nil {
			return dl, nil
		}
	}
	s.mu.RLock()
	fallback := s.settings.DownloadDir
	s.mu.RUnlock()
	if fallback == "" {
		fallback = defaultDownloadDir()
	}
	if err := os.MkdirAll(fallback, 0o755); err != nil {
		return "", err
	}
	return fallback, nil
}

// DownloadAndPrepareUpdate downloads the platform installer in the background and verifies SHA-256.
func (s *DesktopService) DownloadAndPrepareUpdate(ctx context.Context) (UpdateStatus, error) {
	return s.startUpdateDownload(ctx, false)
}

// DownloadAndInstallUpdate downloads, verifies SHA-256, and automatically replaces & restarts Noctua in place.
func (s *DesktopService) DownloadAndInstallUpdate(ctx context.Context) (UpdateStatus, error) {
	st := s.getUpdateStatus()
	if st.State == "ready" && strings.TrimSpace(st.FilePath) != "" {
		if _, err := os.Stat(st.FilePath); err == nil {
			go func() {
				_, _ = s.InstallDownloadedUpdate()
			}()
			installing := st
			installing.State = "installing"
			installing.Error = ""
			s.setUpdateStatus(installing, true)
			return installing, nil
		}
	}
	return s.startUpdateDownload(ctx, true)
}

func (s *DesktopService) startUpdateDownload(ctx context.Context, autoInstall bool) (UpdateStatus, error) {
	st := s.getUpdateStatus()
	if st.State == "downloading" || st.State == "verifying" || st.State == "installing" {
		return st, nil
	}
	if st.AssetURL == "" || st.AssetName == "" {
		checked, err := s.CheckForUpdate(ctx)
		if err != nil {
			return checked, err
		}
		st = checked
	}
	if !st.HasUpdate {
		return st, errors.New("当前已是最新版本")
	}
	if st.AssetURL == "" || st.AssetName == "" {
		return st, errors.New("当前系统暂未找到对应的自动安装包，请前往 Releases 页面手动下载")
	}

	dlCtx, cancel := context.WithCancel(context.Background())
	s.updateMu.Lock()
	if s.updateCancel != nil {
		s.updateCancel()
	}
	s.updateCancel = cancel
	st.State = "downloading"
	st.Error = ""
	st.Downloaded = 0
	st.Total = st.AssetSize
	st.Percent = 0
	st.FilePath = ""
	st.SHA256Verified = false
	s.updateStatus = st
	s.updateMu.Unlock()
	s.emit("update:status", st)

	go s.runUpdateDownload(dlCtx, st, autoInstall)
	return st, nil
}

// CancelUpdateDownload aborts any in-flight installer download.
func (s *DesktopService) CancelUpdateDownload() UpdateStatus {
	s.updateMu.Lock()
	cancel := s.updateCancel
	s.updateCancel = nil
	s.updateMu.Unlock()
	if cancel != nil {
		cancel()
	}
	st := s.getUpdateStatus()
	if st.State == "downloading" || st.State == "verifying" {
		st.State = "available"
		st.Downloaded = 0
		st.Percent = 0
		st.Error = ""
		s.setUpdateStatus(st, true)
	}
	return st
}

func (s *DesktopService) runUpdateDownload(ctx context.Context, base UpdateStatus, autoInstall bool) {
	defer func() {
		s.updateMu.Lock()
		s.updateCancel = nil
		s.updateMu.Unlock()
	}()

	var partPath string
	fail := func(err error) {
		if partPath != "" {
			_ = os.Remove(partPath)
		}
		if errors.Is(err, context.Canceled) {
			st := base
			st.State = "available"
			st.Downloaded = 0
			st.Percent = 0
			st.Error = ""
			s.setUpdateStatus(st, true)
			return
		}
		st := base
		st.State = "error"
		st.Error = err.Error()
		s.setUpdateStatus(st, true)
	}

	dir, err := s.updateDownloadDir()
	if err != nil {
		fail(fmt.Errorf("准备下载目录失败: %w", err))
		return
	}

	safeName := filepath.Base(strings.TrimSpace(base.AssetName))
	if safeName == "" || safeName == "." || safeName == "/" {
		fail(errors.New("安装包文件名无效"))
		return
	}
	finalPath := filepath.Join(dir, safeName)
	partPath = finalPath + ".part"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.AssetURL, nil)
	if err != nil {
		fail(err)
		return
	}
	req.Header.Set("User-Agent", "Noctua/"+base.CurrentVersion)

	client := s.newUpdateHTTPClient(0)
	resp, err := client.Do(req)
	if err != nil {
		fail(fmt.Errorf("下载安装包失败: %w", err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		fail(fmt.Errorf("下载安装包返回状态 %d", resp.StatusCode))
		return
	}

	total := resp.ContentLength
	if total <= 0 {
		total = base.AssetSize
	}

	outFile, err := os.Create(partPath)
	if err != nil {
		fail(fmt.Errorf("创建临时文件失败: %w", err))
		return
	}
	cleanupPart := true
	defer func() {
		_ = outFile.Close()
		if cleanupPart {
			_ = os.Remove(partPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxInstallerBytes)
	buf := make([]byte, 32*1024)
	var written int64
	lastEmit := time.Now()

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if _, wErr := outFile.Write(chunk); wErr != nil {
				fail(fmt.Errorf("写入安装包失败: %w", wErr))
				return
			}
			_, _ = hasher.Write(chunk)
			written += int64(n)

			if time.Since(lastEmit) >= 120*time.Millisecond {
				cur := base
				cur.State = "downloading"
				cur.Downloaded = written
				cur.Total = total
				if total > 0 {
					cur.Percent = float64(written) * 100 / float64(total)
					if cur.Percent > 99 {
						cur.Percent = 99
					}
				}
				s.setUpdateStatus(cur, true)
				lastEmit = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			fail(fmt.Errorf("下载中断: %w", readErr))
			return
		}
	}

	if err := outFile.Sync(); err != nil {
		fail(err)
		return
	}
	if err := outFile.Close(); err != nil {
		fail(err)
		return
	}

	actualSHA := hex.EncodeToString(hasher.Sum(nil))
	verified := false

	if strings.TrimSpace(base.ChecksumURL) != "" {
		verifying := base
		verifying.State = "verifying"
		verifying.Downloaded = written
		verifying.Total = total
		verifying.Percent = 100
		s.setUpdateStatus(verifying, true)

		sumReq, err := http.NewRequestWithContext(ctx, http.MethodGet, base.ChecksumURL, nil)
		if err != nil {
			fail(fmt.Errorf("构造校验文件请求失败: %w", err))
			return
		}
		sumReq.Header.Set("User-Agent", "Noctua/"+base.CurrentVersion)
		sumResp, err := s.newUpdateHTTPClient(20 * time.Second).Do(sumReq)
		if err != nil {
			fail(fmt.Errorf("下载 SHA256SUMS.txt 失败: %w", err))
			return
		}
		sumBytes, sumReadErr := io.ReadAll(io.LimitReader(sumResp.Body, maxChecksumBytes))
		_ = sumResp.Body.Close()
		if sumResp.StatusCode < 200 || sumResp.StatusCode >= 300 {
			fail(fmt.Errorf("获取 SHA256SUMS.txt 返回状态 %d", sumResp.StatusCode))
			return
		}
		if sumReadErr != nil {
			fail(fmt.Errorf("读取校验文件失败: %w", sumReadErr))
			return
		}

		expectedSHA, err := parseSHA256Checksum(sumBytes, safeName)
		if err != nil {
			fail(err)
			return
		}
		if !strings.EqualFold(actualSHA, expectedSHA) {
			fail(fmt.Errorf("SHA-256 校验失败（文件可能已损坏，已自动移除）"))
			return
		}
		verified = true
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		fail(fmt.Errorf("保存安装包失败: %w", err))
		return
	}
	cleanupPart = false

	ready := base
	ready.State = "ready"
	ready.Downloaded = written
	ready.Total = written
	ready.Percent = 100
	ready.FilePath = finalPath
	ready.SHA256Verified = verified
	ready.Error = ""
	s.setUpdateStatus(ready, true)

	if autoInstall {
		if _, err := s.InstallDownloadedUpdate(); err != nil {
			errSt := ready
			errSt.State = "ready"
			errSt.Error = err.Error()
			s.setUpdateStatus(errSt, true)
		}
	}
}

func (s *DesktopService) resolveExecutablePath() (string, error) {
	s.updateMu.RLock()
	override := strings.TrimSpace(s.updateExecPathOverride)
	s.updateMu.RUnlock()
	if override != "" {
		return override, nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, evalErr := filepath.EvalSymlinks(exe); evalErr == nil && resolved != "" {
		return resolved, nil
	}
	return exe, nil
}

func (s *DesktopService) scheduleQuitForUpdate() {
	s.updateMu.RLock()
	quitOverride := s.updateQuitOverride
	s.updateMu.RUnlock()
	if quitOverride != nil {
		quitOverride()
		return
	}

	time.AfterFunc(280*time.Millisecond, func() {
		s.Close()
		s.mu.RLock()
		app := s.app
		s.mu.RUnlock()
		if app != nil {
			go app.Quit()
			time.Sleep(750 * time.Millisecond)
		}
		os.Exit(0)
	})
}

func findMacOSAppBundle(exePath string) (string, bool) {
	cur := filepath.Clean(exePath)
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", false
		}
		if strings.HasSuffix(strings.ToLower(cur), ".app") {
			if _, err := os.Stat(filepath.Join(cur, "Contents", "MacOS")); err == nil {
				return cur, true
			}
		}
		cur = parent
	}
}

func isDirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".noctua-perm-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func stageMacOSAppFromArchive(installerPath, stageDir, targetAppName string) (string, error) {
	lower := strings.ToLower(installerPath)
	stagedApp := filepath.Join(stageDir, targetAppName)

	if strings.HasSuffix(lower, ".dmg") {
		mountDir, err := os.MkdirTemp("", "noctua-dmg-*")
		if err != nil {
			return "", fmt.Errorf("创建临时挂载目录失败: %w", err)
		}
		defer os.RemoveAll(mountDir)

		out, err := exec.Command(
			"hdiutil", "attach", installerPath,
			"-nobrowse", "-readonly", "-noverify", "-mountpoint", mountDir,
		).CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("静默挂载 DMG 失败: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		detached := false
		detachFn := func() {
			if detached {
				return
			}
			detached = true
			if err := exec.Command("hdiutil", "detach", mountDir, "-quiet").Run(); err != nil {
				_ = exec.Command("hdiutil", "detach", mountDir, "-force", "-quiet").Run()
			}
		}
		defer detachFn()

		entries, err := os.ReadDir(mountDir)
		if err != nil {
			return "", fmt.Errorf("读取 DMG 内容失败: %w", err)
		}
		var srcApp string
		for _, entry := range entries {
			if strings.HasSuffix(strings.ToLower(entry.Name()), ".app") && entry.IsDir() {
				srcApp = filepath.Join(mountDir, entry.Name())
				break
			}
		}
		if srcApp == "" {
			return "", errors.New("DMG 镜像中未找到 .app 应用程序")
		}

		if copyOut, copyErr := exec.Command("ditto", srcApp, stagedApp).CombinedOutput(); copyErr != nil {
			return "", fmt.Errorf("提取新版本应用失败: %v (%s)", copyErr, strings.TrimSpace(string(copyOut)))
		}
		detachFn()
	} else if strings.HasSuffix(lower, ".zip") {
		unzipDir := filepath.Join(stageDir, "unzip")
		if err := os.MkdirAll(unzipDir, 0o755); err != nil {
			return "", err
		}
		if out, err := exec.Command("ditto", "-x", "-k", installerPath, unzipDir).CombinedOutput(); err != nil {
			return "", fmt.Errorf("解压安装包失败: %v (%s)", err, strings.TrimSpace(string(out)))
		}
		entries, err := os.ReadDir(unzipDir)
		if err != nil {
			return "", err
		}
		var srcApp string
		for _, entry := range entries {
			if strings.HasSuffix(strings.ToLower(entry.Name()), ".app") && entry.IsDir() {
				srcApp = filepath.Join(unzipDir, entry.Name())
				break
			}
		}
		if srcApp == "" {
			return "", errors.New("压缩包中未找到 .app 应用程序")
		}
		if err := os.Rename(srcApp, stagedApp); err != nil {
			return "", err
		}
		_ = os.RemoveAll(unzipDir)
	} else {
		return "", errors.New("不支持的 macOS 安装包格式")
	}

	_ = exec.Command("xattr", "-cr", stagedApp).Run()
	macosBins, err := os.ReadDir(filepath.Join(stagedApp, "Contents", "MacOS"))
	if err != nil || len(macosBins) == 0 {
		return "", errors.New("提取的应用包结构不完整")
	}
	return stagedApp, nil
}

func extractExecutableFromZip(zipPath, destFile string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	var target *zip.File
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(f.Name), ".exe") {
			target = f
			break
		}
	}
	if target == nil {
		return errors.New("压缩包中未找到 .exe 可执行文件")
	}

	rc, err := target.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := os.OpenFile(destFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(rc, maxInstallerBytes)); err != nil {
		_ = out.Close()
		_ = os.Remove(destFile)
		return err
	}
	return out.Close()
}

func extractExecutableFromTarGz(tgzPath, destFile string) error {
	f, err := os.Open(tgzPath)
	if err != nil {
		return err
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := strings.ToLower(filepath.Base(hdr.Name))
		if base == "noctua" || (hdr.Mode&0o111 != 0 && !strings.HasSuffix(base, ".md") && base != "license") {
			out, err := os.OpenFile(destFile, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, io.LimitReader(tr, maxInstallerBytes)); err != nil {
				_ = out.Close()
				_ = os.Remove(destFile)
				return err
			}
			return out.Close()
		}
	}
	return errors.New("压缩包中未找到可执行程序")
}

func openInstallerFallback(abs string) error {
	switch runtime.GOOS {
	case "darwin":
		if strings.HasSuffix(strings.ToLower(abs), ".dmg") {
			return exec.Command("open", abs).Start()
		}
		return exec.Command("open", "-R", abs).Start()
	case "windows":
		if strings.HasSuffix(strings.ToLower(abs), ".exe") || strings.HasSuffix(strings.ToLower(abs), ".msi") {
			return exec.Command("cmd", "/c", "start", "", abs).Start()
		}
		return exec.Command("explorer", "/select,", abs).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(abs)).Start()
	}
}

func (s *DesktopService) applyUpdateAndRestart(absInstaller string) (string, error) {
	exePath, err := s.resolveExecutablePath()
	if err != nil {
		_ = openInstallerFallback(absInstaller)
		return "opened_installer", nil
	}

	switch runtime.GOOS {
	case "darwin":
		bundlePath, ok := findMacOSAppBundle(exePath)
		if !ok || strings.HasPrefix(bundlePath, "/Volumes/") || !isDirWritable(filepath.Dir(bundlePath)) {
			if fbErr := openInstallerFallback(absInstaller); fbErr != nil {
				return "", fbErr
			}
			return "opened_installer", nil
		}

		parentDir := filepath.Dir(bundlePath)
		stageDir, err := os.MkdirTemp(parentDir, ".noctua-update-*")
		if err != nil {
			if fbErr := openInstallerFallback(absInstaller); fbErr != nil {
				return "", fbErr
			}
			return "opened_installer", nil
		}

		stagedApp, err := stageMacOSAppFromArchive(absInstaller, stageDir, filepath.Base(bundlePath))
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return "", err
		}

		scriptFile, err := os.CreateTemp("", "noctua-macos-swap-*.sh")
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return "", err
		}
		scriptPath := scriptFile.Name()
		const macSwapScript = `#!/bin/sh
trap '' HUP INT TERM
OLD_PID="$1"
TARGET_APP="$2"
STAGED_APP="$3"
STAGE_DIR="$4"
INSTALLER_FILE="$5"

i=0
while [ "$i" -lt 60 ] && kill -0 "$OLD_PID" 2>/dev/null; do
  sleep 0.2
  i=$((i + 1))
done

BACKUP_APP="${TARGET_APP}.old-$$"
rm -rf "$BACKUP_APP"
if mv "$TARGET_APP" "$BACKUP_APP"; then
  if mv "$STAGED_APP" "$TARGET_APP"; then
    rm -rf "$BACKUP_APP" "$STAGE_DIR" "$INSTALLER_FILE"
    xattr -cr "$TARGET_APP" >/dev/null 2>&1 || true
    open "$TARGET_APP"
    rm -f "$0"
    exit 0
  else
    mv "$BACKUP_APP" "$TARGET_APP"
  fi
fi
rm -rf "$STAGE_DIR"
open "$TARGET_APP"
rm -f "$0"
`
		if _, err := scriptFile.WriteString(macSwapScript); err != nil {
			_ = scriptFile.Close()
			_ = os.Remove(scriptPath)
			_ = os.RemoveAll(stageDir)
			return "", err
		}
		_ = scriptFile.Close()
		_ = os.Chmod(scriptPath, 0o700)

		cmd := exec.Command("/bin/sh", scriptPath, strconv.Itoa(os.Getpid()), bundlePath, stagedApp, stageDir, absInstaller)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(scriptPath)
			_ = os.RemoveAll(stageDir)
			return "", fmt.Errorf("启动更新替换进程失败: %w", err)
		}
		s.scheduleQuitForUpdate()
		return "restarting", nil

	case "windows":
		lower := strings.ToLower(absInstaller)
		parentDir := filepath.Dir(exePath)
		if !strings.HasSuffix(lower, ".zip") || !isDirWritable(parentDir) {
			if fbErr := openInstallerFallback(absInstaller); fbErr != nil {
				return "", fbErr
			}
			return "opened_installer", nil
		}

		stagedExe := exePath + ".update-new"
		if err := extractExecutableFromZip(absInstaller, stagedExe); err != nil {
			return "", err
		}

		batFile, err := os.CreateTemp("", "noctua-win-swap-*.bat")
		if err != nil {
			_ = os.Remove(stagedExe)
			return "", err
		}
		batPath := batFile.Name()
		const winSwapBat = "@echo off\r\n" +
			"set TARGET=%~1\r\n" +
			"set STAGED=%~2\r\n" +
			"set ARCHIVE=%~3\r\n" +
			"for /L %%i in (1,1,25) do (\r\n" +
			"  ping -n 2 127.0.0.1 >nul\r\n" +
			"  move /Y \"%TARGET%\" \"%TARGET%.old\" >nul 2>&1 && goto :swapped\r\n" +
			")\r\n" +
			"del /F /Q \"%STAGED%\" >nul 2>&1\r\n" +
			"goto :end\r\n" +
			":swapped\r\n" +
			"move /Y \"%STAGED%\" \"%TARGET%\" >nul 2>&1\r\n" +
			"if errorlevel 1 move /Y \"%TARGET%.old\" \"%TARGET%\" >nul 2>&1\r\n" +
			"del /F /Q \"%TARGET%.old\" >nul 2>&1\r\n" +
			"del /F /Q \"%ARCHIVE%\" >nul 2>&1\r\n" +
			"start \"\" \"%TARGET%\"\r\n" +
			":end\r\n" +
			"del \"%~f0\" >nul 2>&1\r\n"
		if _, err := batFile.WriteString(winSwapBat); err != nil {
			_ = batFile.Close()
			_ = os.Remove(batPath)
			_ = os.Remove(stagedExe)
			return "", err
		}
		_ = batFile.Close()

		cmd := exec.Command("cmd", "/c", "start", "/b", "", batPath, exePath, stagedExe, absInstaller)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(batPath)
			_ = os.Remove(stagedExe)
			return "", fmt.Errorf("启动更新替换脚本失败: %w", err)
		}
		s.scheduleQuitForUpdate()
		return "restarting", nil

	default: // linux
		lower := strings.ToLower(absInstaller)
		parentDir := filepath.Dir(exePath)
		if !(strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")) || !isDirWritable(parentDir) {
			if fbErr := openInstallerFallback(absInstaller); fbErr != nil {
				return "", fbErr
			}
			return "opened_installer", nil
		}

		stagedExe := filepath.Join(parentDir, ".noctua.update-new")
		if err := extractExecutableFromTarGz(absInstaller, stagedExe); err != nil {
			return "", err
		}

		scriptFile, err := os.CreateTemp("", "noctua-linux-swap-*.sh")
		if err != nil {
			_ = os.Remove(stagedExe)
			return "", err
		}
		scriptPath := scriptFile.Name()
		const linuxSwapScript = `#!/bin/sh
trap '' HUP INT TERM
OLD_PID="$1"
TARGET_EXE="$2"
STAGED_EXE="$3"
INSTALLER_FILE="$4"

i=0
while [ "$i" -lt 50 ] && kill -0 "$OLD_PID" 2>/dev/null; do
  sleep 0.2
  i=$((i + 1))
done

if mv -f "$STAGED_EXE" "$TARGET_EXE"; then
  chmod +x "$TARGET_EXE"
  rm -f "$INSTALLER_FILE"
fi
"$TARGET_EXE" >/dev/null 2>&1 &
rm -f "$0"
`
		if _, err := scriptFile.WriteString(linuxSwapScript); err != nil {
			_ = scriptFile.Close()
			_ = os.Remove(scriptPath)
			_ = os.Remove(stagedExe)
			return "", err
		}
		_ = scriptFile.Close()
		_ = os.Chmod(scriptPath, 0o700)

		cmd := exec.Command("/bin/sh", scriptPath, strconv.Itoa(os.Getpid()), exePath, stagedExe, absInstaller)
		if err := cmd.Start(); err != nil {
			_ = os.Remove(scriptPath)
			_ = os.Remove(stagedExe)
			return "", fmt.Errorf("启动更新替换进程失败: %w", err)
		}
		s.scheduleQuitForUpdate()
		return "restarting", nil
	}
}

// InstallDownloadedUpdate replaces the running application in place with the verified update and restarts it
// (gracefully falling back to opening/revealing the installer if the install directory is read-only).
func (s *DesktopService) InstallDownloadedUpdate() (string, error) {
	st := s.getUpdateStatus()
	if (st.State != "ready" && st.State != "installing") || strings.TrimSpace(st.FilePath) == "" {
		return "", errors.New("尚未下载完成或未通过校验")
	}
	abs, err := filepath.Abs(st.FilePath)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(abs); err != nil {
		return "", fmt.Errorf("安装包不存在: %w", err)
	}

	installing := st
	installing.State = "installing"
	installing.Error = ""
	s.setUpdateStatus(installing, true)

	mode, err := s.applyUpdateAndRestart(abs)
	if err != nil {
		revert := st
		revert.State = "ready"
		revert.Error = err.Error()
		s.setUpdateStatus(revert, true)
		return "", err
	}
	if mode == "opened_installer" {
		revert := st
		revert.State = "ready"
		s.setUpdateStatus(revert, true)
	}
	return mode, nil
}

// RevealUpdateFile reveals the downloaded update archive in Finder / Explorer.
func (s *DesktopService) RevealUpdateFile() error {
	st := s.getUpdateStatus()
	if strings.TrimSpace(st.FilePath) == "" {
		return errors.New("尚未下载安装包")
	}
	abs, err := filepath.Abs(st.FilePath)
	if err != nil {
		return err
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-R", abs).Start()
	case "windows":
		return exec.Command("explorer", "/select,", abs).Start()
	default:
		return exec.Command("xdg-open", filepath.Dir(abs)).Start()
	}
}

// IgnoreUpdateVersion persists an ignored release version so the sidebar update dot is dismissed.
func (s *DesktopService) IgnoreUpdateVersion(ctx context.Context, version string) (BootstrapState, error) {
	v := normalizeVersion(version)
	s.mu.Lock()
	next := s.settings
	next.IgnoredUpdateVersion = v
	s.settings = next
	s.mu.Unlock()

	if err := SaveDesktopSettings(next); err != nil {
		return BootstrapState{}, err
	}

	st := s.getUpdateStatus()
	st.Ignored = st.HasUpdate && v != "" && normalizeVersion(st.LatestVersion) == v
	s.setUpdateStatus(st, true)
	return s.GetBootstrapState(ctx)
}

// OpenExternalURL opens a safe https URL in the system default browser.
func (s *DesktopService) OpenExternalURL(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("无效的外部链接")
	}
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", rawURL).Start()
	case "windows":
		return exec.Command("cmd", "/c", "start", "", rawURL).Start()
	default:
		return exec.Command("xdg-open", rawURL).Start()
	}
}

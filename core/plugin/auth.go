package plugin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MoeForge/moejs"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/source"
)

// AuthStatus queries a plugin's non-secret authentication state.
// Prefers authStatus(); falls back to legacy status() if exported.
func (m *Manager) AuthStatus(ctx context.Context, id string) (model.PluginAuthStatus, error) {
	p, release, err := m.lock(ctx, id, "")
	if err != nil {
		return model.PluginAuthStatus{}, err
	}
	defer release()

	r, err := m.invoke(ctx, p, "authStatus")
	if errors.Is(err, moejs.ErrHookNotFound) {
		r, err = m.invoke(ctx, p, "status")
		if errors.Is(err, moejs.ErrHookNotFound) {
			return model.PluginAuthStatus{}, nil
		}
	}
	if err != nil {
		return model.PluginAuthStatus{}, err
	}
	return decodeAuthStatus(r.Result)
}

func decodeAuthStatus(raw json.RawMessage) (model.PluginAuthStatus, error) {
	var st model.PluginAuthStatus
	if len(raw) == 0 || string(raw) == "null" {
		return st, nil
	}
	if err := json.Unmarshal(raw, &st); err != nil {
		return st, err
	}
	// Accept camelCase fallback fields from older plugins.
	var compat struct {
		LoggedIn bool   `json:"loggedIn"`
		Email    string `json:"email"`
		UserID   string `json:"userId"`
		Domain   string `json:"domain"`
	}
	if json.Unmarshal(raw, &compat) == nil {
		if compat.LoggedIn && !st.LoggedIn {
			st.LoggedIn = true
		}
		if st.Account == "" {
			if compat.Email != "" {
				st.Account = compat.Email
			} else if compat.UserID != "" {
				st.Account = "ID " + compat.UserID
			}
		}
		if st.Description == "" && compat.Domain != "" {
			st.Description = compat.Domain
		}
	}
	return st, nil
}

// AuthStep runs one step of a plugin's zero-UI declarative authentication flow.
// Pass stepID == "" to fetch the initial authentication step.
func (m *Manager) AuthStep(ctx context.Context, id, stepID string, input map[string]any) (model.PluginAuthStep, error) {
	p, release, err := m.lock(ctx, id, "")
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	defer release()
	if input == nil {
		input = map[string]any{}
	}
	r, err := m.invoke(ctx, p, "authStep", stepID, input)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	return m.validateAuthStep(p, r.Result)
}

// AuthPoll polls a QR or device-code authentication flow until completion.
func (m *Manager) AuthPoll(ctx context.Context, id, pollToken string) (model.PluginAuthStep, error) {
	p, release, err := m.lock(ctx, id, "")
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	defer release()
	r, err := m.invoke(ctx, p, "authPoll", pollToken)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	return m.validateAuthStep(p, r.Result)
}

// AuthLogout runs the plugin's optional logout() hook and unconditionally clears
// every host-managed secret belonging to that plugin.
func (m *Manager) AuthLogout(ctx context.Context, id string) (model.PluginAuthStatus, error) {
	p, release, err := m.lock(ctx, id, "")
	if err != nil {
		return model.PluginAuthStatus{}, err
	}
	defer release()
	if _, err := m.invoke(ctx, p, "logout"); err != nil && !errors.Is(err, moejs.ErrHookNotFound) {
		// Always wipe host secrets even if the plugin's logout hook failed.
		if m.secrets != nil {
			_ = m.secrets.Clear(id)
		}
		return model.PluginAuthStatus{}, err
	}
	if m.secrets != nil {
		if err := m.secrets.Clear(id); err != nil {
			return model.PluginAuthStatus{}, err
		}
	}
	return model.PluginAuthStatus{LoggedIn: false}, nil
}

func (m *Manager) validateAuthStep(p *installed, raw json.RawMessage) (model.PluginAuthStep, error) {
	var step model.PluginAuthStep
	if err := json.Unmarshal(raw, &step); err != nil {
		return step, err
	}
	switch step.Kind {
	case "form", "done", "error":
	case "qr":
		if step.PollIntervalMs <= 0 {
			step.PollIntervalMs = 2000
		} else {
			step.PollIntervalMs = max(1000, min(15000, step.PollIntervalMs))
		}
		if step.VerificationURL != "" {
			if err := m.validateExternalAuthURL(step.VerificationURL); err != nil {
				return model.PluginAuthStep{}, err
			}
		}
	case "oauth":
		if !slices.Contains(p.info.Manifest.Permissions, "auth:oauth") {
			return model.PluginAuthStep{}, fs.ErrPermission
		}
		if err := m.validateExternalAuthURL(step.AuthURL); err != nil {
			return model.PluginAuthStep{}, err
		}
		if step.CallbackPath == "" {
			step.CallbackPath = "/callback"
		}
		if !strings.HasPrefix(step.CallbackPath, "/") || strings.Contains(step.CallbackPath, "..") {
			return model.PluginAuthStep{}, fs.ErrInvalid
		}
	default:
		return model.PluginAuthStep{}, fmt.Errorf("unsupported plugin auth step kind %q", step.Kind)
	}
	return step, nil
}

func (m *Manager) validateExternalAuthURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Hostname() == "" || u.User != nil {
		return source.ErrUnsafeURL
	}
	if u.Scheme == "https" {
		return nil
	}
	if m.opts.AllowLoopbackForTests && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1") {
		return nil
	}
	return source.ErrUnsafeURL
}

func randomURLToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// StartOAuthPKCE executes an RFC 8252 native desktop OAuth 2.0 authorization
// flow using the system browser and an ephemeral 127.0.0.1 loopback listener
// with RFC 7636 PKCE (S256). Zero embedded WebView is used.
func (m *Manager) StartOAuthPKCE(ctx context.Context, id string, step model.PluginAuthStep, openBrowser func(string) error) (model.PluginAuthStep, error) {
	if openBrowser == nil {
		return model.PluginAuthStep{}, errors.New("browser opener is required for OAuth flow")
	}
	info, err := m.Get(id)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	if !info.Enabled || !slices.Contains(info.Manifest.Permissions, "auth:oauth") {
		return model.PluginAuthStep{}, fs.ErrPermission
	}
	if step.Kind != "oauth" {
		return model.PluginAuthStep{}, errors.New("expected oauth step")
	}
	if err := m.validateExternalAuthURL(step.AuthURL); err != nil {
		return model.PluginAuthStep{}, err
	}
	callbackPath := step.CallbackPath
	if callbackPath == "" {
		callbackPath = "/callback"
	}
	if !strings.HasPrefix(callbackPath, "/") || strings.Contains(callbackPath, "..") {
		return model.PluginAuthStep{}, fs.ErrInvalid
	}

	state, err := randomURLToken(24)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	verifier, err := randomURLToken(32)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	defer ln.Close()

	port := ln.Addr().(*net.TCPAddr).Port
	redirectURI := fmt.Sprintf("http://127.0.0.1:%d%s", port, callbackPath)

	authU, err := url.Parse(step.AuthURL)
	if err != nil {
		return model.PluginAuthStep{}, err
	}
	q := authU.Query()
	if q.Get("response_type") == "" {
		q.Set("response_type", "code")
	}
	q.Set("redirect_uri", redirectURI)
	q.Set("state", state)
	if len(step.Scopes) > 0 && q.Get("scope") == "" {
		q.Set("scope", strings.Join(step.Scopes, " "))
	}
	if step.PKCE {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	}
	authU.RawQuery = q.Encode()

	type callbackResult struct {
		code  string
		state string
		err   string
	}
	ch := make(chan callbackResult, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+callbackPath, func(w http.ResponseWriter, r *http.Request) {
		res := callbackResult{
			code:  r.URL.Query().Get("code"),
			state: r.URL.Query().Get("state"),
			err:   r.URL.Query().Get("error"),
		}
		select {
		case ch <- res:
		default:
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><title>Noctua</title><body style="font-family:system-ui,-apple-system,sans-serif;background:#101012;color:#f3f3f6;display:flex;align-items:center;justify-content:center;height:100vh;margin:0"><div style="text-align:center"><h2 style="font-weight:600;margin:0 0 8px">授权已完成</h2><p style="color:#a1a1aa;margin:0">可以关闭此标签页并返回 Noctua。</p></div></body>`))
	})

	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	if err := openBrowser(authU.String()); err != nil {
		return model.PluginAuthStep{}, err
	}

	waitCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	var cb callbackResult
	select {
	case cb = <-ch:
	case <-waitCtx.Done():
		return model.PluginAuthStep{}, waitCtx.Err()
	}

	if subtle.ConstantTimeCompare([]byte(cb.state), []byte(state)) != 1 {
		return model.PluginAuthStep{Kind: "error", Message: "OAuth 回调 state 校验失败，请重试"}, nil
	}
	if cb.err != "" {
		return model.PluginAuthStep{Kind: "error", Message: "授权被取消或拒绝：" + cb.err}, nil
	}
	if cb.code == "" {
		return model.PluginAuthStep{Kind: "error", Message: "未收到 OAuth 授权码"}, nil
	}

	input := map[string]any{
		"code":         cb.code,
		"redirect_uri": redirectURI,
		"state":        state,
	}
	if step.PKCE {
		input["code_verifier"] = verifier
	}
	return m.AuthStep(ctx, id, "oauth_callback", input)
}

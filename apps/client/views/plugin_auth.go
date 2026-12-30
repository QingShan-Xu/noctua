package views

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
)

type pluginAuthMethodMatch struct{ id string }

type pluginAuthUIState struct {
	loaded     bool
	loading    bool
	submitting bool
	status     model.PluginAuthStatus
	step       *model.PluginAuthStep
	methodIdx  int
	errMsg     string
	pollCancel context.CancelFunc
}

func (v *View) authStateFor(pluginID string) *pluginAuthUIState {
	if v.pluginAuth == nil {
		v.pluginAuth = map[string]*pluginAuthUIState{}
	}
	st, ok := v.pluginAuth[pluginID]
	if !ok {
		st = &pluginAuthUIState{}
		v.pluginAuth[pluginID] = st
	}
	return st
}

func (v *View) stopPluginPoll(st *pluginAuthUIState) {
	if st != nil && st.pollCancel != nil {
		st.pollCancel()
		st.pollCancel = nil
	}
}

func (v *View) syncZlibCompatState(pluginID string, st model.PluginAuthStatus) {
	if pluginID != zlibraryPluginID {
		return
	}
	v.zlibLoaded = true
	v.zlibLoggedIn = st.LoggedIn
	if st.Meta != nil {
		if d := st.Meta["domain"]; d != "" {
			v.zlibDomain = d
		}
		v.zlibUserID = st.Meta["user_id"]
		v.zlibEmail = st.Meta["email"]
	} else if !st.LoggedIn {
		v.zlibUserID = ""
		v.zlibEmail = ""
	}
}

func (v *View) seedStepFieldValues(pluginID string, step *model.PluginAuthStep) {
	if step == nil {
		return
	}
	seed := func(prefix string, fields []model.PluginAuthField) {
		for _, f := range fields {
			if f.Name == "" || f.Kind == "info" {
				continue
			}
			key := prefix + ":" + f.Name
			if sig := v.fields[key]; sig == nil {
				v.fields[key] = ui.NewSignal(f.Value)
			} else if sig.Peek() == "" && f.Value != "" && f.Kind != "password" {
				sig.Set(f.Value)
			}
		}
	}
	if len(step.Methods) > 0 {
		for _, m := range step.Methods {
			seed("pauth:"+pluginID+":"+m.ID, m.Fields)
		}
	} else {
		seed("pauth:"+pluginID+":"+step.StepID, step.Fields)
	}
}

func (v *View) ensurePluginAuthLoaded(pl model.InstalledPlugin, force bool) *pluginAuthUIState {
	id := pl.Manifest.ID
	st := v.authStateFor(id)
	if !pl.Enabled || !pl.SupportsAuth {
		return st
	}
	if !force && (st.loaded || st.loading) {
		return st
	}

	apply := func(status model.PluginAuthStatus, step *model.PluginAuthStep, err error) {
		st.loading = false
		st.loaded = true
		if err != nil {
			st.errMsg = err.Error()
			return
		}
		st.errMsg = ""
		st.status = status
		st.step = step
		v.seedStepFieldValues(id, step)
		v.syncZlibCompatState(id, status)
		if step != nil && step.Kind == "qr" && step.PollToken != "" {
			v.startPluginQRPoll(id, step.PollToken, step.PollIntervalMs)
		} else {
			v.stopPluginPoll(st)
		}
		if id == zlibraryPluginID && status.LoggedIn && len(v.zlibRec) == 0 && len(v.zlibPop) == 0 && !v.zlibLoading {
			v.refreshZLibraryFeeds()
		}
	}

	// Local embedded desktop mode: initial authStatus + declarative form schema are
	// purely in-process (~2ms, zero network), so load synchronously for instant frame-1 render.
	if v.Client != nil && v.Client.Local != nil {
		status, err := v.Client.PluginAuthStatus(v.ctx, id)
		var step *model.PluginAuthStep
		if err == nil && !status.LoggedIn {
			s, serr := v.Client.PluginAuthStep(v.ctx, id, "", nil)
			if serr == nil {
				step = &s
			} else {
				err = serr
			}
		}
		apply(status, step, err)
		return st
	}

	if v.Client == nil || v.Context == nil {
		return st
	}
	st.loading = true
	post := v.Context.Post
	v.jobs.Go(func() {
		status, err := v.Client.PluginAuthStatus(v.ctx, id)
		var step *model.PluginAuthStep
		if err == nil && !status.LoggedIn {
			s, serr := v.Client.PluginAuthStep(v.ctx, id, "", nil)
			if serr == nil {
				step = &s
			} else {
				err = serr
			}
		}
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() != nil {
				return
			}
			apply(status, step, err)
			v.changed()
		})
	})
	return st
}

func (v *View) submitPluginAuthStep(pl model.InstalledPlugin, stepID string, fields []model.PluginAuthField, prefix string) {
	id := pl.Manifest.ID
	st := v.authStateFor(id)
	if st.submitting {
		return
	}
	input := make(map[string]any, len(fields))
	var passwordKeys []string
	for _, f := range fields {
		if f.Name == "" || f.Kind == "info" {
			continue
		}
		key := prefix + ":" + f.Name
		val := v.fieldValue(key, f.Value).Peek()
		if f.Kind == "checkbox" {
			input[f.Name] = val == "true"
		} else {
			input[f.Name] = val
		}
		if f.Kind == "password" {
			passwordKeys = append(passwordKeys, key)
		}
	}

	st.submitting = true
	st.errMsg = ""
	v.changed()

	var next model.PluginAuthStep
	v.work(func(ctx context.Context) error {
		var err error
		next, err = v.Client.PluginAuthStep(ctx, id, stepID, input)
		return err
	}, func() {
		st.submitting = false
		for _, pk := range passwordKeys {
			v.fieldValue(pk, "").Set("")
		}
		v.applyAuthStepResult(pl, st, next)
	})
}

func (v *View) applyAuthStepResult(pl model.InstalledPlugin, st *pluginAuthUIState, next model.PluginAuthStep) {
	id := pl.Manifest.ID
	if next.Kind == "done" {
		v.stopPluginPoll(st)
		if next.Status != nil {
			st.status = *next.Status
		} else {
			st.status.LoggedIn = true
		}
		st.step = nil
		st.errMsg = ""
		v.syncZlibCompatState(id, st.status)
		if v.Context != nil {
			v.Context.Toast(pl.Manifest.Name + " 登录成功")
		}
		v.changed()
		if id == zlibraryPluginID {
			v.refreshZLibraryFeeds()
		}
		v.loadHomeSources()
		return
	}
	cp := next
	st.step = &cp
	st.errMsg = next.Message
	v.seedStepFieldValues(id, st.step)
	if next.Kind == "qr" && next.PollToken != "" {
		v.startPluginQRPoll(id, next.PollToken, next.PollIntervalMs)
	} else {
		v.stopPluginPoll(st)
	}
	v.changed()
}

func (v *View) startPluginQRPoll(pluginID, pollToken string, intervalMs int) {
	if v.Client == nil || v.Context == nil {
		return
	}
	st := v.authStateFor(pluginID)
	v.stopPluginPoll(st)
	if intervalMs < 1000 {
		intervalMs = 2000
	}
	pollCtx, cancel := context.WithCancel(v.ctx)
	st.pollCancel = cancel
	post := v.Context.Post

	v.jobs.Go(func() {
		ticker := time.NewTicker(time.Duration(intervalMs) * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-ticker.C:
				next, err := v.Client.PluginAuthPoll(pollCtx, pluginID, pollToken)
				if pollCtx.Err() != nil {
					return
				}
				post(func() {
					if pollCtx.Err() != nil {
						return
					}
					if err != nil {
						st.errMsg = err.Error()
						v.stopPluginPoll(st)
						v.changed()
						return
					}
					if next.Kind != "qr" {
						v.stopPluginPoll(st)
						for _, pl := range v.Plugins {
							if pl.Manifest.ID == pluginID {
								v.applyAuthStepResult(pl, st, next)
								return
							}
						}
					}
				})
			}
		}
	})
}

func (v *View) startPluginOAuth(pl model.InstalledPlugin, step model.PluginAuthStep) {
	id := pl.Manifest.ID
	st := v.authStateFor(id)
	if st.submitting {
		return
	}
	st.submitting = true
	st.errMsg = ""
	v.changed()

	var next model.PluginAuthStep
	v.work(func(ctx context.Context) error {
		var err error
		next, err = v.Client.PluginStartOAuth(ctx, id, step, openSystemBrowser)
		return err
	}, func() {
		st.submitting = false
		v.applyAuthStepResult(pl, st, next)
	})
}

func (v *View) installPluginFromPath(raw string) {
	p := strings.TrimSpace(raw)
	p = strings.Trim(p, `"'`)
	if p == "" {
		if v.Context != nil {
			v.Context.Toast("请输入插件目录或 .zip 路径")
		}
		return
	}
	var installed model.InstalledPlugin
	v.work(func(ctx context.Context) error {
		var err error
		installed, err = v.Client.InstallPlugin(ctx, plugin.InstallRequest{Path: p})
		return err
	}, func() {
		v.fieldValue("plugin_install_path", "").Set("")
		if v.pluginAuth != nil {
			delete(v.pluginAuth, installed.Manifest.ID)
		}
		if v.Context != nil {
			v.Context.Toast("已安装插件：" + installed.Manifest.Name)
		}
		v.Refresh()
		v.loadHomeSources()
	})
}

func (v *View) uninstallPlugin(pl model.InstalledPlugin) {
	id := pl.Manifest.ID
	if st := v.pluginAuth[id]; st != nil {
		v.stopPluginPoll(st)
	}
	v.work(func(ctx context.Context) error {
		return v.Client.UninstallPlugin(ctx, id)
	}, func() {
		delete(v.pluginAuth, id)
		if id == zlibraryPluginID {
			v.zlibLoaded = true
			v.zlibLoggedIn = false
			v.zlibUserID = ""
			v.zlibEmail = ""
			v.zlibRec = nil
			v.zlibPop = nil
			v.zlibCatBooks = nil
		}
		if v.Context != nil {
			v.Context.Toast("已卸载插件：" + pl.Manifest.Name)
		}
		v.Refresh()
		v.loadHomeSources()
	})
}

func (v *View) logoutPlugin(pl model.InstalledPlugin) {
	id := pl.Manifest.ID
	st := v.authStateFor(id)
	v.stopPluginPoll(st)
	v.work(func(ctx context.Context) error {
		_, err := v.Client.PluginAuthLogout(ctx, id)
		return err
	}, func() {
		st.status = model.PluginAuthStatus{LoggedIn: false}
		st.loaded = false
		st.step = nil
		st.errMsg = ""
		if id == zlibraryPluginID {
			v.zlibLoggedIn = false
			v.zlibUserID = ""
			v.zlibEmail = ""
			v.zlibRec = nil
			v.zlibPop = nil
			v.zlibCatBooks = nil
		}
		if v.Context != nil {
			v.Context.Toast("已退出 " + pl.Manifest.Name)
		}
		v.ensurePluginAuthLoaded(pl, true)
		v.changed()
		v.loadHomeSources()
	})
}

func openSystemBrowser(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return errors.New("仅允许在系统浏览器中打开有效的网页地址")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u.String())
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String())
	default:
		cmd = exec.Command("xdg-open", u.String())
	}
	return cmd.Start()
}

func decodeBase64Bitmap(raw string) *ui.Bitmap {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if idx := strings.Index(raw, ","); idx >= 0 && strings.HasPrefix(raw, "data:") {
		raw = raw[idx+1:]
	}
	data, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return ui.NewBitmap(img)
}

// pluginCard renders any installed plugin using Noctua's borderless native UI and
// the host-rendered zero-UI declarative authentication flow (form / qr / oauth).
func (v *View) pluginCard(pl model.InstalledPlugin) {
	p := v.pal
	id := pl.Manifest.ID
	st := v.ensurePluginAuthLoaded(pl, false)

	displayName := pl.Manifest.Name
	if !strings.Contains(displayName, "插件") {
		displayName += " 插件"
	}
	iconName := pl.Manifest.Icon
	if iconName == "" {
		iconName = "globe"
	}

	ui.Column().Style(wide, s.Gap(16)).Children(func() {
		// Plugin header row
		ui.Row().Style(wide, middle, s.Gap(12)).Children(func() {
			gSize := float32(18)
			if v.IconStyle == design.IconLayered {
				gSize = 22
			}
			ui.Box().Style(
				s.Size(40), s.Radius(10), s.NoShrink(true),
				s.Background(p.Accent.Alpha(.13)),
				middle, s.Justify(s.Center),
			).Children(func() {
				v.icon(iconName, gSize, p.AccentInk)
			})
			ui.Column().Style(grow, s.Gap(3)).Children(func() {
				ui.Row().Style(middle, s.Gap(8), s.Wrap(true)).Children(func() {
					txt(displayName, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
					if pl.Manifest.Version != "" {
						txt("v"+pl.Manifest.Version, 11.5, p.Subtle).Style(s.Font(design.Roman))
					}
					statusLabel := "已启用"
					statusColor := p.Green
					statusDot := p.Green
					if !pl.Enabled {
						statusLabel = "已停用"
						statusColor = p.Subtle
						statusDot = p.Subtle
					} else if pl.SupportsAuth {
						if st.status.LoggedIn {
							statusLabel = "已登录"
							statusColor = p.Green
							statusDot = p.Green
						} else {
							statusLabel = "未登录"
							statusColor = p.AccentInk
							statusDot = p.Accent
						}
					}
					ui.Row().Style(
						s.Height(21), s.PaddingX(8), s.Radius(10.5),
						s.Background(p.Layer), middle, s.Justify(s.Center), s.Gap(5), s.NoShrink(true),
					).Children(func() {
						ui.Box().Style(s.Size(6), s.Radius(3), s.Background(statusDot))
						txt(statusLabel, 10.5, statusColor).Style(s.FontWeight(s.Semibold))
					})
					if slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
						roleLabel := "书源线路"
						if len(pl.Methods) > 0 && !slices.Contains(pl.Methods, "search") && !slices.Contains(pl.Methods, "download") {
							roleLabel = "排行榜发现"
						}
						pillBadge(roleLabel, 10.5, 21, 8, p.Layer, p.Muted, s.BorderWidth(1), s.BorderColor(p.Line))
					}
				})
				desc := pl.Manifest.Description
				if id == zlibraryPluginID {
					desc = "无 UI 沙箱隔离运行（network:https · secrets 密钥托管），登录后自动同步书库推荐、热榜与一键下载入库。"
				}
				if desc != "" {
					ui.Text(desc).Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.48))
				}
			})

			ui.Row().Style(middle, s.Gap(6), s.NoShrink(true)).Children(func() {
				if slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
					w := model.ClampChartWeight(pl.ChartWeight)
					cycleWeight := func() {
						steps := []float64{0.5, 0.75, 1.0, 1.5, 2.0}
						next := steps[0]
						for _, stp := range steps {
							if stp > w+0.05 {
								next = stp
								break
							}
						}
						v.work(func(ctx context.Context) error {
							_, err := v.Client.SetPluginChartWeight(ctx, id, next)
							return err
						}, func() {
							v.Refresh()
							v.loadHomeSources()
							v.loadRankChart(true)
						})
					}
					v.chip(fmt.Sprintf("权重 %.2gx", w), w > 1.0, cycleWeight)
					v.chip("首页展示", pl.ShowOnHome, func() {
						next := !pl.ShowOnHome
						v.work(func(ctx context.Context) error {
							_, err := v.Client.SetPluginShowOnHome(ctx, id, next)
							return err
						}, func() {
							v.Refresh()
							v.loadHomeSources()
						})
					})
				}
				toggleLabel := "启用"
				if pl.Enabled {
					toggleLabel = "停用"
				}
				v.chip(toggleLabel, pl.Enabled, func() {
					next := !pl.Enabled
					v.work(func(ctx context.Context) error {
						_, err := v.Client.SetPluginEnabled(ctx, id, next)
						return err
					}, func() {
						st.loaded = false
						v.Refresh()
						v.loadHomeSources()
					})
				})
				v.compactButton("卸载", "", false, func() {
					v.uninstallPlugin(pl)
				})
			})
		})

		if !pl.Enabled || !pl.SupportsAuth {
			return
		}

		// Signed-in status banner
		if st.status.LoggedIn {
			ui.Row().Style(
				wide, s.Padding(12, 14), s.Radius(10), middle, s.Gap(12),
				s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				ui.Box().Style(s.Size(8), s.Radius(4), s.Background(p.Green))
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					who := st.status.Account
					if who == "" {
						who = "已连接 " + pl.Manifest.Name
					}
					txt(who, 13, p.Ink).Style(s.FontWeight(s.Semibold))
					if st.status.Description != "" {
						txt(st.status.Description, 11.5, p.Muted)
					}
				})
				if id == zlibraryPluginID {
					v.compactButton("刷新书库榜单", "sync", true, func() {
						v.refreshZLibraryFeeds()
						if v.Context != nil {
							v.Context.Toast("正在同步 Z-Library 推荐与热榜")
						}
					})
				}
				v.compactButton("退出登录", "", false, func() { v.logoutPlugin(pl) })
			})
			if id == zlibraryPluginID && v.zlibStatusErr != "" {
				txt("同步提示："+v.zlibStatusErr, 12, p.Danger).Style(wide)
			}
			return
		}

		// Signed-out declarative auth flow renderer (form / qr / oauth / error)
		if st.loading && st.step == nil {
			txt("正在加载认证选项…", 12.5, p.Muted)
			return
		}
		if st.step == nil {
			if st.errMsg != "" {
				txt(st.errMsg, 12, p.Danger).Style(wide)
			}
			v.compactButton("重新获取登录步骤", "sync", false, func() {
				v.ensurePluginAuthLoaded(pl, true)
				v.changed()
			})
			return
		}

		v.renderPluginAuthStep(pl, st, st.step)
	})
}

func (v *View) renderPluginAuthStep(pl model.InstalledPlugin, st *pluginAuthUIState, step *model.PluginAuthStep) {
	p := v.pal
	id := pl.Manifest.ID

	switch step.Kind {
	case "form":
		fields := step.Fields
		submitStepID := step.StepID
		submitLabel := step.SubmitLabel
		helpText := step.Description
		prefix := "pauth:" + id + ":" + step.StepID

		if len(step.Methods) > 0 {
			if st.methodIdx < 0 || st.methodIdx >= len(step.Methods) {
				st.methodIdx = 0
			}
			if len(step.Methods) > 1 {
				ui.Row().Style(s.Gap(18)).Children(func() {
					for i, m := range step.Methods {
						idx := i
						active := st.methodIdx == idx
						fg := p.Muted
						w := s.Regular
						if active {
							fg, w = p.Ink, s.Semibold
						}
						action(m.Label, func() { st.methodIdx = idx; v.changed() }).Style(
							s.Direction(s.Vertical), s.Align(s.Center), s.Gap(6),
						).Children(func() {
							txt(m.Label, 12.5, fg).Style(s.FontWeight(w))
							ui.Box().Style(s.Width(24), s.Height(2)).Children(func() {
								if active {
									ui.Box().Style(
										s.Width(24), s.Height(2), s.Radius(1), s.Background(p.AccentInk),
										ui.Animate(&ui.Transition{Animation: glideSpring, Match: pluginAuthMethodMatch{id: id}}),
									)
								}
							})
						})
					}
				})
			}
			activeMethod := step.Methods[st.methodIdx]
			fields = activeMethod.Fields
			submitStepID = activeMethod.ID
			prefix = "pauth:" + id + ":" + activeMethod.ID
			if activeMethod.SubmitLabel != "" {
				submitLabel = activeMethod.SubmitLabel
			}
			if activeMethod.Help != "" {
				helpText = activeMethod.Help
			}
		}

		if submitLabel == "" {
			submitLabel = "继续"
		}
		if st.submitting {
			submitLabel = "正在验证…"
		}

		// Optional captcha bitmap
		if step.ImageData != "" {
			if bm := decodeBase64Bitmap(step.ImageData); bm != nil {
				ui.Image(bm).Style(s.Width(180), s.Height(60), s.Radius(8), s.BorderWidth(1), s.BorderColor(p.Line))
			}
		}

		// Render declarative form fields natively
		ui.Column().Style(wide, s.Gap(10)).Children(func() {
			for _, field := range fields {
				f := field
				key := prefix + ":" + f.Name
				switch f.Kind {
				case "info":
					ui.Text(f.Label).Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.5))
				case "checkbox":
					sig := v.fieldValue(key, f.Value)
					checked := sig.Peek() == "true"
					v.chip(f.Label, checked, func() {
						if checked {
							sig.Set("false")
						} else {
							sig.Set("true")
						}
						v.changed()
					})
				case "select":
					sig := v.fieldValue(key, f.Value)
					opts := make([]string, 0, len(f.Options))
					for _, o := range f.Options {
						if o.Value != "" {
							opts = append(opts, o.Value)
						} else {
							opts = append(opts, o.Label)
						}
					}
					if len(opts) > 0 {
						if sig.Peek() == "" {
							sig.Set(opts[0])
						}
						ui.Column().Style(wide, s.Gap(5)).Children(func() {
							kicker(f.Label, p.Muted)
							ui.Select(sig, opts).Style(
								wide, s.Height(36), s.Radius(9),
								s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.LineStrong),
							)
						})
					}
				default:
					sig := v.fieldValue(key, f.Value)
					hint := f.Placeholder
					if hint == "" {
						hint = f.Label
					}
					secure := f.Kind == "password"
					ui.Column().Style(wide, s.Gap(5)).Children(func() {
						if f.Label != "" {
							kicker(f.Label, p.Muted)
						}
						v.field(sig, hint, secure)
						if f.Help != "" {
							txt(f.Help, 11.5, p.Subtle)
						}
						if ferr := step.FieldErrors[f.Name]; ferr != "" {
							txt(ferr, 11.5, p.Danger)
						}
					})
				}
			}
		})

		if msg := strings.TrimSpace(st.errMsg); msg != "" {
			txt(msg, 12, p.Danger).Style(wide)
		}

		ui.Row().Style(wide, middle, s.Gap(12), s.Wrap(true)).Children(func() {
			v.compactButton(submitLabel, "check", true, func() {
				v.submitPluginAuthStep(pl, submitStepID, fields, prefix)
			})
			if helpText != "" {
				txt(helpText, 12, p.Subtle)
			}
		})

	case "qr":
		ui.Row().Style(
			wide, s.Padding(14, 16), s.Radius(10), middle, s.Gap(16),
			s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
		).Children(func() {
			if bm := decodeBase64Bitmap(step.QRImageData); bm != nil {
				ui.Image(bm).Style(s.Size(112), s.Radius(8), s.Background(s.Hex("#FFFFFF")), s.Padding(6))
			}
			ui.Column().Style(grow, s.Gap(6)).Children(func() {
				title := step.Title
				if title == "" {
					title = "扫码或输入设备码完成登录"
				}
				txt(title, 14, p.Ink).Style(s.FontWeight(s.Semibold))
				if step.Description != "" {
					ui.Text(step.Description).Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.5))
				}
				if step.UserCode != "" {
					ui.Row().Style(middle, s.Gap(8)).Children(func() {
						txt("设备码：", 12, p.Muted)
						pillBadge(step.UserCode, 12, 24, 10, p.Accent.Alpha(.14), p.AccentInk)
					})
				}
				if step.QRData != "" && step.QRImageData == "" {
					txt(step.QRData, 11.5, p.Subtle).Style(wide)
				}
				ui.Row().Style(middle, s.Gap(8), s.Wrap(true)).Children(func() {
					if step.VerificationURL != "" {
						v.compactButton("在浏览器中打开", "arrow-up-right", true, func() {
							_ = openSystemBrowser(step.VerificationURL)
						})
					}
					v.compactButton("刷新二维码", "sync", false, func() {
						v.ensurePluginAuthLoaded(pl, true)
						v.changed()
					})
				})
				if st.errMsg != "" {
					txt(st.errMsg, 12, p.Danger).Style(wide)
				}
			})
		})

	case "oauth":
		label := step.SubmitLabel
		if label == "" {
			label = "在浏览器中授权登录"
		}
		if st.submitting {
			label = "等待浏览器授权…"
		}
		ui.Column().Style(wide, s.Gap(10)).Children(func() {
			if step.Description != "" {
				ui.Text(step.Description).Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.5))
			}
			if st.errMsg != "" {
				txt(st.errMsg, 12, p.Danger).Style(wide)
			}
			ui.Row().Style(middle, s.Gap(10)).Children(func() {
				v.compactButton(label, "arrow-up-right", true, func() {
					v.startPluginOAuth(pl, *step)
				})
				txt("将拉起系统默认浏览器完成授权（RFC 8252 · 无内嵌 WebView）", 11.5, p.Subtle)
			})
		})

	default:
		msg := step.Message
		if msg == "" {
			msg = st.errMsg
		}
		if msg == "" {
			msg = fmt.Sprintf("暂不支持的认证步骤：%s", step.Kind)
		}
		ui.Row().Style(wide, middle, s.Gap(10)).Children(func() {
			txt(msg, 12.5, p.Danger).Style(grow)
			v.compactButton("重试", "sync", false, func() {
				v.ensurePluginAuthLoaded(pl, true)
				v.changed()
			})
		})
	}
}

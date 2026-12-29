package views

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	native "github.com/heartleo/zlib/apps/client/native"
	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
	replica "github.com/heartleo/zlib/core/sync"
	"github.com/heartleo/zlib/internal/weread"
	"github.com/heartleo/zlib/internal/zlib"
)

func (v *View) fieldValue(key, initial string) *ui.Signal[string] {
	if v.fields[key] == nil {
		v.fields[key] = ui.NewSignal(initial)
	}
	return v.fields[key]
}

func (v *View) input(key, label string, secure bool) {
	v.field(v.fieldValue(key, ""), label, secure)
}

func (v *View) value(key string) string { return v.fieldValue(key, "").Peek() }

func (v *View) settingsCard(title, caption string, body func()) {
	p := v.pal
	ui.Column().Style(
		wide, s.Padding(20), s.Radius(14), s.Gap(14),
		s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
	).Children(func() {
		ui.Column().Style(wide, s.Gap(4)).Children(func() {
			txt(title, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			if caption != "" {
				ui.Text(caption).Style(wide, s.TextColor(p.Muted), s.FontSize(12.5), s.LineHeight(1.5))
			}
		})
		body()
	})
}

// settings renders the "设置" page, housing book sources, purify rules, library tools,
// sync & device send, AI models, and appearance preferences.
func (v *View) settings() {
	p := v.pal
	tabs := []struct {
		label string
		ic    string
	}{
		{"书源与净化", "globe"},
		{"书库与格式", "library"},
		{"同步与设备", "sync"},
		{"AI 模型", "sparkles"},
		{"外观与阅读", "sliders"},
	}

	ui.Column().Style(wide, grow, s.MinHeight(0)).Children(func() {
		// Settings horizontal pill bar (draggable on empty space)
		ui.Row().DragWindow().Style(wide, s.Padding(14, v.pad), middle, s.Gap(6), s.Wrap(true)).Children(func() {
			for i, tab := range tabs {
				idx := i
				active := v.settingsTab == idx
				fg, bg, border := p.Muted, p.Layer, p.Line
				if active {
					fg, bg, border = p.Base, p.Ink, s.Transparent
				}
				action(tab.label, func() { v.settingsTab = idx; v.changed() }).Style(
					s.Height(30), s.PaddingX(12), s.Radius(15), s.Gap(6),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
					s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					v.icon(tab.ic, 13.5, fg)
					txt(tab.label, 12.5, fg).Style(s.FontWeight(s.Medium))
				})
			}
		})
		line(p)

		ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
			ui.Column().Style(wide, s.MaxWidth(780), s.Padding(20, v.pad, 40, v.pad), s.Gap(16)).Children(func() {
				switch v.settingsTab {
				case 0:
					v.sourceSettings()
				case 1:
					v.librarySettings()
				case 2:
					v.syncAndDeviceSettings()
				case 3:
					v.aiSettings()
				case 4:
					v.appearanceSettings()
				}
			})
		})
	})
}

func (v *View) zlibraryPluginCard() {
	p := v.pal
	pl, installed := v.zlibraryPlugin()

	ui.Column().Style(
		wide, s.Padding(20), s.Radius(14), s.Gap(14),
		s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
	).Children(func() {
		// Plugin header row
		ui.Row().Style(wide, middle, s.Gap(12)).Children(func() {
			gSize := float32(18)
			if v.IconStyle == design.IconLayered {
				gSize = 22
			}
			ui.Box().Style(
				s.Size(38), s.Radius(10), s.NoShrink(true),
				s.Background(p.Accent.Alpha(.15)), s.BorderWidth(1), s.BorderColor(p.Accent.Alpha(.30)),
				middle, s.Justify(s.Center),
			).Children(func() {
				v.icon("globe", gSize, p.AccentInk)
			})
			ui.Column().Style(grow, s.Gap(3)).Children(func() {
				ui.Row().Style(middle, s.Gap(8)).Children(func() {
					txt("Z-Library 插件", 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
					ver := "v1.0.0"
					if installed && pl.Manifest.Version != "" {
						ver = "v" + pl.Manifest.Version
					}
					ui.Box().Style(s.Padding(1, 7), s.Radius(6), s.Background(p.Elevated)).Children(func() {
						txt(ver, 10.5, p.Muted).Style(s.FontWeight(s.Medium))
					})
					statusLabel := "未登录"
					statusColor := p.AccentInk
					statusDot := p.Accent
					if !installed {
						statusLabel = "未安装"
						statusColor = p.Subtle
						statusDot = p.Subtle
					} else if !pl.Enabled {
						statusLabel = "已停用"
						statusColor = p.Subtle
						statusDot = p.Subtle
					} else if v.zlibLoggedIn {
						statusLabel = "已登录"
						statusColor = p.Green
						statusDot = p.Green
					}
					ui.Row().Style(s.Padding(2, 8), s.Radius(10), s.Background(p.Chrome), s.BorderWidth(1), s.BorderColor(p.Line), middle, s.Gap(5)).Children(func() {
						ui.Box().Style(s.Size(6), s.Radius(3), s.Background(statusDot))
						txt(statusLabel, 10.5, statusColor).Style(s.FontWeight(s.Semibold))
					})
				})
				ui.Text("沙箱隔离运行（network:https · storage:plugin），登录后自动驱动首页推荐、全站热榜与一键下载入库。").Style(wide, s.FontSize(12.5), s.TextColor(p.Muted), s.LineHeight(1.45))
			})
			if installed {
				ui.Row().Style(middle, s.Gap(6), s.NoShrink(true)).Children(func() {
					v.chip("首页展示", pl.ShowOnHome, func() {
						next := !pl.ShowOnHome
						v.work(func(ctx context.Context) error {
							_, err := v.Client.SetPluginShowOnHome(ctx, zlibraryPluginID, next)
							return err
						}, func() {
							v.Refresh()
							v.loadHomeSources()
						})
					})
					toggleLabel := "启用"
					if pl.Enabled {
						toggleLabel = "停用"
					}
					v.chip(toggleLabel, pl.Enabled, func() {
						next := !pl.Enabled
						v.work(func(ctx context.Context) error {
							_, err := v.Client.SetPluginEnabled(ctx, zlibraryPluginID, next)
							return err
						}, func() {
							v.Refresh()
							v.loadZLibraryStatus()
							v.loadHomeSources()
						})
					})
				})
			}
		})

		if !installed || !pl.Enabled {
			return
		}

		line(p)

		// Mirror domain input
		domainSig := v.fieldValue("zlib_domain", v.zlibDomain)
		if domainSig.Peek() == "" {
			domainSig.Set(v.zlibDomain)
		}
		ui.Column().Style(wide, s.Gap(5)).Children(func() {
			kicker("Z-LIBRARY 镜像地址", p.Muted)
			v.field(domainSig, "https://z-lib.gd", false)
		})

		if v.zlibLoggedIn {
			ui.Row().Style(
				wide, s.Padding(12, 14), s.Radius(10), middle, s.Gap(12),
				s.Background(p.Chrome), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				ui.Box().Style(s.Size(8), s.Radius(4), s.Background(p.Green))
				ui.Column().Style(grow, s.Gap(2)).Children(func() {
					who := "用户 ID: " + v.zlibUserID
					if v.zlibEmail != "" {
						who = v.zlibEmail + "  ·  ID " + v.zlibUserID
					}
					txt(who, 13, p.Ink).Style(s.FontWeight(s.Semibold))
					txt("当前镜像："+v.zlibDomain, 11.5, p.Muted)
				})
				v.compactButton("刷新首页榜单", "sync", true, func() {
					v.refreshZLibraryFeeds()
					v.Context.Toast("正在同步 Z-Library 推荐与热榜")
				})
				v.compactButton("退出登录", "", false, func() {
					v.work(func(ctx context.Context) error {
						_, err := v.Client.CallPlugin(ctx, zlibraryPluginID, "logout")
						return err
					}, func() {
						v.zlibLoggedIn = false
						v.zlibUserID = ""
						v.zlibEmail = ""
						v.zlibRec = nil
						v.zlibPop = nil
						v.zlibCatBooks = nil
						v.Context.Toast("已退出 Z-Library")
						v.changed()
						v.loadHomeSources()
					})
				})
			})
			if v.zlibStatusErr != "" {
				txt("同步提示："+v.zlibStatusErr, 12, p.Danger).Style(wide)
			}
			return
		}

		// Native login method switcher: Email/Password vs Cookie Session
		ui.Row().Style(s.Gap(6)).Children(func() {
			v.chip("邮箱密码登录", v.zlibLoginTab == 0, func() { v.zlibLoginTab = 0; v.changed() })
			v.chip("Cookie 会话登录", v.zlibLoginTab == 1, func() { v.zlibLoginTab = 1; v.changed() })
		})

		parseAuthResp := func(raw json.RawMessage) (string, string, string, error) {
			var resp struct {
				LoggedIn bool   `json:"loggedIn"`
				Domain   string `json:"domain"`
				UserID   string `json:"userId"`
				Email    string `json:"email"`
				Error    string `json:"error"`
			}
			if err := json.Unmarshal(raw, &resp); err != nil {
				return "", "", "", err
			}
			if resp.Error != "" {
				return "", "", "", errors.New(resp.Error)
			}
			if !resp.LoggedIn {
				return "", "", "", errors.New("未完成登录，请检查凭据或镜像地址")
			}
			return resp.Domain, resp.UserID, resp.Email, nil
		}

		if v.zlibLoginTab == 0 {
			ui.Row().Style(wide, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Column().Style(grow, s.MinWidth(180)).Children(func() { v.input("zlib_email", "Z-Library 邮箱", false) })
				ui.Column().Style(grow, s.MinWidth(180)).Children(func() { v.input("zlib_pass", "密码（仅保存于本机插件沙箱）", true) })
			})
			ui.Row().Style(wide, middle, s.Gap(12), s.Wrap(true)).Children(func() {
				v.compactButton("登录 Z-Library", "check", true, func() {
					email := strings.TrimSpace(v.value("zlib_email"))
					pass := v.value("zlib_pass")
					domain := strings.TrimSpace(domainSig.Peek())
					var outDomain, outID, outEmail string
					v.work(func(ctx context.Context) error {
						res, err := v.Client.CallPlugin(ctx, zlibraryPluginID, "login", email, pass, domain)
						if err != nil {
							return err
						}
						outDomain, outID, outEmail, err = parseAuthResp(res.Result)
						return err
					}, func() {
						v.fieldValue("zlib_pass", "").Set("")
						v.zlibLoggedIn = true
						if outDomain != "" {
							v.zlibDomain = outDomain
						}
						v.zlibUserID = outID
						v.zlibEmail = outEmail
						v.Context.Toast("Z-Library 登录成功，正在同步首页书单")
						v.refreshZLibraryFeeds()
						v.loadHomeSources()
					})
				})
				txt("登录后首页将自动刷新 Z-Library 实时推荐与全站热榜", 12, p.Subtle)
			})
		} else {
			ui.Row().Style(wide, s.Gap(10), s.Wrap(true)).Children(func() {
				ui.Column().Style(grow, s.MinWidth(160)).Children(func() { v.input("zlib_uid", "remix_userid", false) })
				ui.Column().Style(grow, s.MinWidth(200)).Children(func() { v.input("zlib_ukey", "remix_userkey", true) })
			})
			ui.Row().Style(wide, middle, s.Gap(12), s.Wrap(true)).Children(func() {
				v.compactButton("保存会话并连接", "check", true, func() {
					uid := strings.TrimSpace(v.value("zlib_uid"))
					ukey := strings.TrimSpace(v.value("zlib_ukey"))
					domain := strings.TrimSpace(domainSig.Peek())
					var outDomain, outID, outEmail string
					v.work(func(ctx context.Context) error {
						res, err := v.Client.CallPlugin(ctx, zlibraryPluginID, "setSession", uid, ukey, domain)
						if err != nil {
							return err
						}
						outDomain, outID, outEmail, err = parseAuthResp(res.Result)
						return err
					}, func() {
						v.fieldValue("zlib_ukey", "").Set("")
						v.zlibLoggedIn = true
						if outDomain != "" {
							v.zlibDomain = outDomain
						}
						v.zlibUserID = outID
						v.zlibEmail = outEmail
						v.Context.Toast("已保存 Z-Library 会话，正在同步首页书单")
						v.refreshZLibraryFeeds()
						v.loadHomeSources()
					})
				})
				txt("适用于使用浏览器 Cookie 登录或开启了 SSO 的 Z-Library 账号", 12, p.Subtle)
			})
		}
	})
}

func (v *View) sourceSettings() {
	p := v.pal
	v.zlibraryPluginCard()

	var otherPlugins []model.InstalledPlugin
	for _, pl := range v.Plugins {
		if pl.Manifest.ID != zlibraryPluginID && slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
			otherPlugins = append(otherPlugins, pl)
		}
	}
	if len(otherPlugins) > 0 {
		v.settingsCard("其他书源插件", "管理已安装的第三方内容源插件及其首页展示状态。", func() {
			ui.Column().Style(wide, s.Gap(6)).Children(func() {
				for _, item := range otherPlugins {
					pl := item
					ui.Row().Style(
						wide, s.Padding(8, 12), s.Radius(9), middle, s.Gap(10),
						s.Background(p.Chrome), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						v.icon("globe", 14, p.AccentInk)
						txt(pl.Manifest.Name, 13.5, p.Ink).Style(grow, s.FontWeight(s.Medium))
						txt("PLUGIN", 11, p.Subtle)
						v.chip("首页展示", pl.ShowOnHome, func() {
							next := !pl.ShowOnHome
							v.work(func(ctx context.Context) error {
								_, err := v.Client.SetPluginShowOnHome(ctx, pl.Manifest.ID, next)
								return err
							}, func() {
								v.Refresh()
								v.loadHomeSources()
							})
						})
						toggleLabel := "启用"
						if pl.Enabled {
							toggleLabel = "停用"
						}
						v.chip(toggleLabel, pl.Enabled, func() {
							next := !pl.Enabled
							v.work(func(ctx context.Context) error {
								_, err := v.Client.SetPluginEnabled(ctx, pl.Manifest.ID, next)
								return err
							}, func() {
								v.Refresh()
								v.loadHomeSources()
							})
						})
					})
				}
			})
		})
	}

	v.settingsCard("书源管理", "添加 OPDS 书库、RSS 订阅或导入 Legado 规则源，启用后首页推荐与排行榜将优先读取书源内容。", func() {
		if len(v.Sources) > 0 {
			ui.Column().Style(wide, s.Gap(6)).Children(func() {
				for _, src := range v.Sources {
					sc := src
					showOnHome := sc.ShowOnHome()
					ui.Row().Style(
						wide, s.Padding(8, 12), s.Radius(9), middle, s.Gap(10),
						s.Background(p.Chrome), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						v.icon("globe", 14, p.AccentInk)
						txt(sc.Name, 13.5, p.Ink).Style(grow, s.FontWeight(s.Medium))
						txt(strings.ToUpper(string(sc.Kind)), 11, p.Subtle)
						v.chip("首页展示", showOnHome, func() {
							next := !showOnHome
							v.work(func(ctx context.Context) error {
								_, err := v.Client.SetSourceShowOnHome(ctx, sc.ID, next)
								return err
							}, func() {
								v.Refresh()
								v.loadHomeSources()
							})
						})
						label := "启用"
						if sc.Enabled {
							label = "停用"
						}
						v.chip(label, sc.Enabled, func() {
							sc.Enabled = !sc.Enabled
							if !v.fail(v.Client.Source(v.ctx, sc)) {
								v.Refresh()
								v.loadHomeSources()
							}
						})
					})
				}
			})
		}
		ui.Row().Style(wide, s.Gap(10), middle, s.Wrap(true)).Children(func() {
			ui.Select(v.fieldValue("type", "OPDS"), []string{"OPDS", "RSS"}).Style(
				s.Width(120), s.Height(36), s.Radius(9),
				s.Background(p.Chrome), s.BorderWidth(1), s.BorderColor(p.LineStrong),
			)
			ui.Column().Style(grow, s.MinWidth(140)).Children(func() { v.input("source", "书源名称", false) })
		})
		v.input("address", "订阅地址 (https://...)", false)
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			v.compactButton("添加书源", "plus", true, func() {
				src := model.SourceConfig{
					Kind:    model.SourceKind(strings.ToLower(v.value("type"))),
					Name:    v.value("source"),
					BaseURL: v.value("address"),
					Enabled: true,
				}
				if !v.fail(v.Client.Source(v.ctx, src)) {
					v.Refresh()
				}
			})
			v.compactButton("导入 Legado JSON", "download", false, func() {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Title: "导入 Legado JSON"})
				if v.fail(e) || len(paths) == 0 {
					return
				}
				raw, e := os.ReadFile(paths[0])
				if !v.fail(e) && !v.fail(v.Client.Legado(v.ctx, raw)) {
					v.Refresh()
				}
			})
		})
	})

	v.settingsCard("正文净化", "预览正则替换效果，确认后再保存为全局净化规则。", func() {
		v.input("sample", "粘贴测试原文", false)
		ui.Row().Style(wide, s.Gap(10)).Children(func() {
			ui.Column().Style(grow).Children(func() { v.input("pattern", "正则表达式", false) })
			ui.Column().Style(grow).Children(func() { v.input("replace", "替换为", false) })
		})
		rule := func() model.PurifyRule {
			return model.PurifyRule{
				Scope:       model.PurifyScopeGlobal,
				Pattern:     v.value("pattern"),
				Name:        v.value("pattern"),
				Replacement: v.value("replace"),
				Enabled:     true,
				IsRegex:     true,
			}
		}
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			v.compactButton("预览结果", "", false, func() {
				d := purify.NewEngine(nil).Preview(v.value("sample"), rule())
				if !v.fail(d.Err) {
					v.Preview = fmt.Sprintf("%d 处匹配  ·  %s", d.Matches, d.After)
					v.changed()
				}
			})
			v.compactButton("保存规则", "check", true, func() {
				if !v.fail(v.Client.Rule(v.ctx, rule())) {
					v.Context.Toast("已保存净化规则")
				}
			})
		})
		if v.Preview != "" {
			ui.Text(v.Preview).Style(wide, s.FontSize(13.5), s.TextColor(p.Ink), s.Padding(10), s.Radius(8), s.Background(p.Chrome))
		}
	})
}

// A desktop catalog is opt-in and only exposes read-only OPDS resources on loopback.
type catalog struct {
	http *http.Server
	url  string
}

func (c *catalog) close() { _ = c.http.Close() }

func (v *View) toggleCatalog() {
	if v.server != nil {
		v.server.close()
		v.server = nil
		v.changed()
		return
	}
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if v.fail(e) {
		return
	}
	handler := server.NewHandler(v.Client.Local, server.ServerConfig{})
	mux := http.NewServeMux()
	for _, path := range []string{"/opds/", "/api/v1/books/{id}/download", "/api/v1/books/{id}/cover"} {
		mux.Handle("GET "+path, handler)
	}
	addr := l.Addr().String()
	srv := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr {
			http.NotFound(w, r)
			return
		}
		mux.ServeHTTP(w, r)
	})}
	v.server = &catalog{srv, "http://" + addr + "/opds/v2"}
	v.work(func(context.Context) error {
		err := srv.Serve(l)
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}, nil)
	v.changed()
}

func (v *View) librarySettings() {
	v.settingsCard("OPDS 本机书库", "仅在本机回环地址提供只读 OPDS 目录，供其他阅读器访问。", func() {
		if v.Client.Local == nil {
			ui.Text(v.Client.URL + "/opds/v2").Selectable()
		} else {
			label := "开启 OPDS"
			if v.server != nil {
				label = "关闭 OPDS"
				txt(v.server.url, 13, v.pal.AccentInk).Selectable()
			}
			v.compactButton(label, "globe", false, v.toggleCatalog)
		}
	})

	v.settingsCard("批量转换与 OCR", "为书库内非 EPUB 图书生成 EPUB 版本并保留原始文件。", func() {
		ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
			v.compactButton("全部转为 EPUB", "sync", true, func() {
				books := v.Books
				v.work(func(ctx context.Context) error {
					var errs error
					for _, b := range books {
						if ctx.Err() != nil {
							return ctx.Err()
						}
						errs = errors.Join(errs, v.Client.Convert(ctx, b.ID))
					}
					return errs
				}, func() { v.Refresh(); v.Context.Toast("转换完成") })
			})
			if v.Window != nil {
				if ocr, e := native.NewNativeOCR(); e == nil {
					v.compactButton("识别图片文字", "image", false, func() {
						paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Title: "选择图片"})
						if v.fail(e) || len(paths) == 0 {
							return
						}
						var result string
						v.work(func(ctx context.Context) error {
							raw, e := os.ReadFile(paths[0])
							if e != nil {
								return e
							}
							result, e = ocr.Recognize(ctx, raw)
							return e
						}, func() { v.saveFile("OCR.txt", []byte(result)) })
					})
				}
			}
		})
	})
}

func (v *View) syncAndDeviceSettings() {
	v.settingsCard("同步与加密", "选择同步存储位置。填写加密口令可启用端到端加密，凭据仅在当前会话使用。", func() {
		if v.Client.Local != nil {
			kind := v.fieldValue("backend", "Local")
			ui.Select(kind, []string{"Local", "WebDAV", "S3", "Server"}).Style(wide, s.Height(36), s.Radius(9), s.Background(v.pal.Chrome), s.BorderWidth(1), s.BorderColor(v.pal.LineStrong))
			ui.Dynamic(func() {
				switch kind.Get() {
				case "Local":
					v.input("dir", "同步目录（留空使用默认位置）", false)
				case "WebDAV":
					v.input("dav", "WebDAV URL", false)
					v.input("user", "用户名", false)
					v.input("davPass", "应用密码", true)
				case "S3":
					v.input("s3", "Endpoint", false)
					v.input("region", "Region", false)
					v.input("bucket", "Bucket", false)
					v.input("access", "Access key", true)
					v.input("secret", "Secret key", true)
				case "Server":
					v.input("remote", "Noctua Server URL", false)
					v.input("token", "访问令牌", true)
				}
			})
			v.input("phrase", "E2EE 加密口令（可选）", true)
		}
		v.compactButton("立即同步", "sync", true, func() {
			cfg := service.Config{SyncOptions: replica.Options{Passphrase: []byte(v.value("phrase"))}}
			var target replica.Backend
			switch v.value("backend") {
			case "Local":
				if d := v.value("dir"); d != "" {
					target = replica.LocalFolderBackend{Dir: d}
				}
			case "WebDAV":
				target = replica.WebDAVBackend{BaseURL: v.value("dav"), Username: v.value("user"), Password: v.value("davPass")}
			case "S3":
				target = replica.S3Backend{Endpoint: v.value("s3"), Bucket: v.value("bucket"), Region: v.value("region"), AccessKey: v.value("access"), SecretKey: v.value("secret")}
			case "Server":
				target = replica.NoctuaServerBackend{BaseURL: v.value("remote"), Token: v.value("token")}
			}
			if target != nil {
				cfg.SyncBackends = []replica.Backend{target}
			}
			v.work(func(ctx context.Context) error { return v.Client.Sync(ctx, cfg) }, func() { v.Refresh(); v.Context.Toast("同步完成") })
		})
	})

	if v.Client.Local != nil {
		v.settingsCard("设备投递（微信读书 / Kindle）", "在书架点选图书详情后可一键发送。授权信息仅保留在当前会话。", func() {
			if v.detail != nil {
				txt("当前待发送：《"+v.detail.Title+"》", 13, v.pal.AccentInk)
			}
			send := func(kindle bool) {
				if v.detail == nil {
					v.Context.Toast("请先在书架中点选一本书")
					return
				}
				id := v.detail.ID
				cfg := zlib.KindleConfig{From: v.value("from"), To: v.value("to"), SMTPHost: v.value("smtp")}
				pass := v.value("mailpass")
				creds := weread.Credentials{VID: v.value("vid"), DeviceID: v.value("device"), RefreshToken: v.value("refresh")}
				if kindle {
					port, e := strconv.Atoi(v.value("port"))
					if v.fail(e) {
						return
					}
					cfg.SMTPPort = port
				}
				v.work(func(ctx context.Context) error {
					if kindle {
						return v.Client.Local.SendToKindle(ctx, id, cfg, pass)
					}
					if !creds.Valid() {
						return errors.New("请填写微信读书授权信息")
					}
					_, e := v.Client.Local.SendToWeRead(ctx, id, weread.NewClient(weread.WithCredentials(creds)))
					return e
				}, func() { v.Context.Toast("已发送") })
			}
			kicker("微信读书", v.pal.Muted)
			v.input("vid", "VID", false)
			v.input("device", "Device ID", false)
			v.input("refresh", "Refresh token", true)
			v.compactButton("发送至微信读书", "arrow-right", false, func() { send(false) })
			line(v.pal)
			kicker("Kindle 邮箱", v.pal.Muted)
			v.input("from", "发件地址", false)
			v.input("to", "Kindle 收件地址", false)
			ui.Row().Style(wide, s.Gap(10)).Children(func() {
				ui.Column().Style(grow).Children(func() { v.input("smtp", "SMTP 主机", false) })
				ui.Column().Style(s.Width(100)).Children(func() { v.field(v.fieldValue("port", "465"), "端口", false) })
			})
			v.input("mailpass", "SMTP 密码", true)
			v.compactButton("发送至 Kindle", "arrow-right", false, func() { send(true) })
		})
	}
}

func (v *View) aiSettings() {
	v.settingsCard("AI 阅读模型", "优先使用本机 Ollama。问书、释义与回顾严格限制在当前阅读进度之前的内容。", func() {
		if v.Client.Local == nil {
			txt("外部书库的模型由 Noctua Server 管理。", 13.5, v.pal.Muted)
			return
		}
		ui.Select(v.fieldValue("provider", "ollama"), []string{"ollama", "openai", "anthropic", "gemini"}).Style(
			wide, s.Height(36), s.Radius(9), s.Background(v.pal.Chrome), s.BorderWidth(1), s.BorderColor(v.pal.LineStrong),
		)
		v.input("origin", "服务地址（可选）", false)
		v.field(v.fieldValue("model", "llama3.2"), "模型名称", false)
		v.input("key", "API Key（仅本次会话）", true)
		v.compactButton("应用模型设置", "check", true, func() {
			v.AI = &assist.ChatClient{
				Provider: assist.Provider(v.value("provider")),
				Model:    v.value("model"),
				BaseURL:  v.value("origin"),
				APIKey:   v.value("key"),
			}
			v.Context.Toast("已应用模型设置")
		})
	})
}

func (v *View) appearanceSettings() {
	p := v.pal
	v.settingsCard("界面外观", "切换深色与浅色主题，快捷键 ⌘⇧D。", func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			v.chip("深色模式", p.Dark, func() {
				v.ThemeLocked = true
				v.Dark.Set(true)
				v.changed()
			})
			v.chip("浅色模式", !p.Dark, func() {
				v.ThemeLocked = true
				v.Dark.Set(false)
				v.changed()
			})
			v.chip("跟随系统", !v.ThemeLocked, func() {
				v.ThemeLocked = false
				v.Dark.Set(mygo.Theme.IsDark())
				v.changed()
			})
		})
	})

	v.settingsCard("图标风格（Kubai Icons）", "所有界面图标均由 Kubai Icons 原生渲染，可实时切换对比不同视觉风格。", func() {
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			for _, item := range []struct {
				style design.IconStyle
				label string
			}{
				{design.IconOutline, "经典线性"},
				{design.IconLineDuo, "线性双色"},
				{design.IconSolidTint, "面性填充"},
				{design.IconDuotone, "双色面性"},
				{design.IconLayered, "分层立体"},
			} {
				it := item
				v.chip(it.label, v.IconStyle == it.style, func() {
					v.SetIconStyle(it.style)
				})
			}
		})
	})

	v.settingsCard("阅读主题与排版", "打开图书时默认使用的背景色与排版方式。", func() {
		ui.Row().Style(wide, s.Gap(10)).Children(func() {
			names := []string{"纯白", "米黄", "浅灰", "纯黑"}
			for i, id := range design.Papers {
				surf := id
				ink := design.Paper(surf)
				border := p.Line
				if v.preferences.Surface == surf {
					border = p.Accent
				}
				action(names[i], func() {
					v.preferences.Surface = surf
					v.changed()
				}).Style(
					grow, s.Height(48), s.Radius(10),
					s.Background(ink.Base), s.BorderWidth(1.5), s.BorderColor(border),
					middle, s.Justify(s.Center), s.Gap(6),
				).Children(func() {
					if v.preferences.Surface == surf {
						v.icon("check", 14, ink.Ink)
					}
					txt(names[i], 12.5, ink.Ink).Style(s.FontWeight(s.Medium))
				})
			}
		})
		ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
			for i, id := range design.Presets {
				presetID := id
				v.chip([]string{"宋体", "黑体", "竖排"}[i], v.preferences.Preset == presetID, func() {
					pref := reader.Preset(presetID)
					pref.Surface = v.preferences.Surface
					v.preferences = pref
					v.changed()
				})
			}
		})
	})
}

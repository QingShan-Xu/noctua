package views

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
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

func (v *View) settingsSection(title, caption string, body func()) {
	p := v.pal
	ui.Column().Style(wide, s.Gap(14)).Children(func() {
		ui.Column().Style(wide, s.Gap(4)).Children(func() {
			txt(title, 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
			if caption != "" {
				ui.Text(caption).Style(wide, s.TextColor(p.Muted), s.FontSize(12.5), s.LineHeight(1.52))
			}
		})
		body()
	})
}

type settingsNavItem struct {
	label string
	desc  string
	ic    string
}

var settingsNavItems = []settingsNavItem{
	{"书源与净化", "管理书源插件、OPDS/RSS 与正文净化规则", "globe"},
	{"书库与格式", "本机 OPDS 目录、批量转 EPUB 与图片文字识别", "library"},
	{"同步与设备", "云端端到端同步、微信读书与 Kindle 投递", "sync"},
	{"AI 模型", "配置本地 Ollama 或云端阅读助手模型", "sparkles"},
	{"外观与阅读", "深浅主题、Kubai 图标风格与默认阅读排版", "sliders"},
}

// settings renders the "设置" page as a native macOS split view:
//   - Left flush sidebar rail with Kubai icons and live status hints.
//   - Right borderless, hairline-divided configuration canvas.
func (v *View) settings() {
	p := v.pal
	activeIdx := v.settingsTab
	if activeIdx < 0 || activeIdx >= len(settingsNavItems) {
		activeIdx = 0
	}
	activeMeta := settingsNavItems[activeIdx]

	railBg := s.Hex("#FAF9F6")
	if p.Dark {
		railBg = s.Hex("#131317")
	}
	hoverBg := p.Base.Alpha(.85)
	if p.Dark {
		hoverBg = p.Elevated.Alpha(.65)
	}
	activeBg := p.Base
	if p.Dark {
		activeBg = p.Elevated
	}

	renderContent := func() {
		ui.Column().Style(wide, s.MaxWidth(760), s.Padding(26, 36, 56, 36), s.Gap(26)).Children(func() {
			ui.Column().Style(wide, s.Gap(5)).Children(func() {
				txt(activeMeta.label, 22, p.Ink).Style(s.FontWeight(s.Semibold))
				txt(activeMeta.desc, 13, p.Muted)
			})
			line(p)
			switch activeIdx {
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
	}

	if v.narrow {
		ui.Column().Style(wide, grow, s.MinHeight(0), s.Background(p.Base)).Children(func() {
			ui.Row().Style(wide, s.Overflow(s.ScrollX), s.Padding(10, 16), s.Gap(6), middle).ScrollbarAxes(false, false).Children(func() {
				for i, item := range settingsNavItems {
					idx := i
					active := activeIdx == idx
					fg, bg := p.Muted, s.Transparent
					w := s.Regular
					if active {
						fg, bg, w = p.Ink, p.Layer, s.Semibold
						if p.Dark {
							bg = p.Elevated
						}
					}
					action(item.label, func() { v.settingsTab = idx; v.changed() }).Style(
						s.Height(30), s.PaddingX(11), s.Radius(8), middle, s.Gap(6), s.NoShrink(true),
						s.Background(bg),
					).Children(func() {
						v.icon(item.ic, 14, fg)
						txt(item.label, 12.5, fg).Style(s.FontWeight(w))
					})
				}
			})
			line(p)
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderContent)
		})
		return
	}

	ui.Row().Style(wide, grow, s.MinHeight(0)).Children(func() {
		// Left flush Settings Navigation Sidebar
		ui.Column().Style(
			s.Width(232), s.Height(s.Fill), s.NoShrink(true),
			s.Background(railBg), s.Padding(22, 12, 20, 12), s.Gap(4),
		).Children(func() {
			ui.Column().Style(wide, s.Padding(0, 10, 12, 10), s.Gap(2)).Children(func() {
				txt("设置", 15.5, p.Ink).Style(s.FontWeight(s.Semibold))
				txt("偏好与书源管理", 11.5, p.Subtle)
			})

			for i, item := range settingsNavItems {
				idx := i
				active := activeIdx == idx
				fg, icCol := p.Muted, p.Subtle
				w := s.Regular
				if active {
					fg, icCol = p.Ink, p.AccentInk
					w = s.Semibold
				}
				icSize := float32(15.5)
				if v.IconStyle == design.IconLayered {
					icSize = 18
				}
				el := action(item.label, func() { v.settingsTab = idx; v.changed() }).Style(
					wide, s.Height(38), s.PaddingX(11), s.Radius(9), middle, s.Gap(10),
					s.Justify(s.Start), s.Background(s.Transparent),
				)
				if !active {
					el = el.Style(s.Hover(s.Background(hoverBg)))
				}
				el.Children(func() {
					if active {
						ui.Box().IgnoreInput(true).Style(
							s.Position(s.Absolute), s.Insets(0), s.Radius(9),
							s.Background(activeBg),
							ui.Animate(&ui.Transition{Animation: glideSpring, Match: settingsNavMatch{}}),
						)
					}
					v.icon(item.ic, icSize, icCol)
					txt(item.label, 13.5, fg).Style(grow, s.FontWeight(w))
					// Subtle contextual live indicator on relevant sidebar rows
					switch idx {
					case 0:
						dot := p.Accent
						if v.zlibLoggedIn {
							dot = p.Green
						}
						ui.Box().Style(s.Size(6), s.Radius(3), s.Background(dot))
					case 1:
						if v.server != nil {
							ui.Box().Style(s.Size(6), s.Radius(3), s.Background(p.Green))
						}
					case 4:
						mode := "浅色"
						if p.Dark {
							mode = "深色"
						}
						txt(mode, 11, p.Subtle)
					}
				})
			}

			ui.Spacer()
			ui.Column().Style(wide, s.Padding(12, 10, 0, 10), s.Gap(3)).Children(func() {
				line(p)
				gap(8)
				txt(fmt.Sprintf("%d 本本地图书 · %d 条笔记", len(v.Books), len(v.Notes)), 11, p.Subtle)
				txt("纯本地存储 · 零遥测", 11, p.Subtle)
			})
		})

		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Line), s.NoShrink(true))

		// Right borderless Settings Canvas
		ui.Column().Style(grow, s.Height(s.Fill), s.MinHeight(0), s.Background(p.Base)).Children(func() {
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderContent)
		})
	})
}

func (v *View) sourceSettings() {
	p := v.pal
	var plugins []model.InstalledPlugin
	if zl, ok := v.zlibraryPlugin(); ok {
		plugins = append(plugins, zl)
	}
	for _, pl := range v.Plugins {
		if pl.Manifest.ID != zlibraryPluginID {
			plugins = append(plugins, pl)
		}
	}

	v.settingsSection("已安装插件", "安装无 UI 沙箱插件（支持本地插件目录或 .zip 压缩包），凭据由宿主加密托管。", func() {
		pathSig := v.fieldValue("plugin_install_path", "")
		installFromInput := func() { v.installPluginFromPath(pathSig.Peek()) }
		ui.Row().Style(wide, s.Gap(8), middle, s.Wrap(true)).Children(func() {
			ui.Column().Style(grow, s.MinWidth(220)).Children(func() {
				v.field(pathSig, "输入插件目录或 .zip 路径，按回车安装", false).OnSubmit(installFromInput)
			})
			v.compactButton("安装插件", "plus", true, installFromInput)
			v.compactButton("选择目录", "folder", false, func() {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Directory: true, Title: "选择插件目录"})
				if !v.fail(e) && len(paths) > 0 {
					v.installPluginFromPath(paths[0])
				}
			})
			v.compactButton("选择 .zip", "download", false, func() {
				paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Title: "选择插件压缩包 (.zip)"})
				if !v.fail(e) && len(paths) > 0 {
					v.installPluginFromPath(paths[0])
				}
			})
		})

		if len(plugins) == 0 {
			ui.Row().Style(
				wide, s.Padding(12, 14), s.Radius(10), middle, s.Gap(12),
				s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				v.wireframeSchematic(wirePluginMini, 36, 22)
				txt("尚未安装任何插件。粘贴本地插件路径，或点选「选择目录」「选择 .zip」即可安装。", 12.5, p.Muted).Style(grow)
			})
		} else {
			for i, pl := range plugins {
				if i > 0 {
					line(p)
				}
				v.pluginCard(pl)
			}
		}
	})

	line(p)
	v.settingsSection("自定义书源", "添加 OPDS 书库、RSS 订阅或导入 Legado 规则源，启用后书库与排行榜将自动接入内容。", func() {
		if len(v.Sources) > 0 {
			ui.Column().Style(wide).Children(func() {
				for i, src := range v.Sources {
					sc := src
					showOnHome := sc.ShowOnHome()
					if i > 0 {
						line(p)
					}
					ui.Row().Style(
						wide, s.Padding(10, 6), s.Radius(8), middle, s.Gap(10),
						s.Hover(s.Background(p.Layer.Alpha(.7))),
					).Children(func() {
						v.icon("globe", 14, p.AccentInk)
						txt(sc.Name, 13.5, p.Ink).Style(grow, s.FontWeight(s.Medium))
						txt(strings.ToUpper(string(sc.Kind)), 10.5, p.Subtle).Style(s.Font(design.Roman))
						sw := sc.ChartWeight()
						v.chip(fmt.Sprintf("权重 %.2gx", sw), sw > 1.0, func() {
							steps := []float64{0.5, 0.75, 1.0, 1.5, 2.0}
							next := steps[0]
							for _, stp := range steps {
								if stp > sw+0.05 {
									next = stp
									break
								}
							}
							v.work(func(ctx context.Context) error {
								_, err := v.Client.SetSourceChartWeight(ctx, sc.ID, next)
								return err
							}, func() {
								v.Refresh()
								v.loadHomeSources()
								v.loadRankChart(true)
							})
						})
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
				s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.LineStrong),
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

	line(p)
	v.settingsSection("正文净化", "预览正则替换效果，确认后再保存为全局净化规则。", func() {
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
			ui.Text(v.Preview).Style(wide, s.FontSize(13.5), s.TextColor(p.Ink), s.Padding(10, 12), s.Radius(8), s.Background(p.Layer))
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
	p := v.pal
	v.settingsSection("OPDS 本机书库", "仅在本机回环地址提供只读 OPDS 目录，供其他阅读器访问。", func() {
		if v.Client.Local == nil {
			ui.Text(v.Client.URL + "/opds/v2").Selectable()
		} else {
			label := "开启 OPDS"
			if v.server != nil {
				label = "关闭 OPDS"
				txt(v.server.url, 13, p.AccentInk).Selectable()
			}
			v.compactButton(label, "globe", false, v.toggleCatalog)
		}
	})

	line(p)
	v.settingsSection("批量转换与 OCR", "为书库内非 EPUB 图书生成 EPUB 版本并保留原始文件。", func() {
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
	p := v.pal
	v.settingsSection("同步与加密", "选择同步存储位置。填写加密口令可启用端到端加密，凭据仅在当前会话使用。", func() {
		if v.Client.Local != nil {
			kind := v.fieldValue("backend", "Local")
			ui.Select(kind, []string{"Local", "WebDAV", "S3", "Server"}).Style(wide, s.Height(36), s.Radius(9), s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.LineStrong))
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
		line(p)
		v.settingsSection("设备投递（微信读书 / Kindle）", "在书架点选图书详情后可一键发送。授权信息仅保留在当前会话。", func() {
			target := v.sendTarget
			if target == nil {
				target = v.detail
			}
			if target != nil {
				ui.Row().Style(wide, s.Padding(10, 12), s.Radius(9), middle, s.Gap(8), s.Background(p.Accent.Alpha(.10))).Children(func() {
					v.icon("book-open", 14, p.AccentInk)
					txt("当前待发送：《"+target.Title+"》", 13, p.AccentInk).Style(grow, s.FontWeight(s.Medium))
				})
			}
			send := func(kindle bool) {
				if target == nil {
					v.Context.Toast("请先在书架中点选一本书")
					return
				}
				id := target.ID
				cfg := service.KindleConfig{From: v.value("from"), To: v.value("to"), SMTPHost: v.value("smtp")}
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
			kicker("微信读书", p.Muted)
			v.input("vid", "VID", false)
			v.input("device", "Device ID", false)
			v.input("refresh", "Refresh token", true)
			v.compactButton("发送至微信读书", "arrow-right", false, func() { send(false) })
			line(p)
			kicker("Kindle 邮箱", p.Muted)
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
	p := v.pal
	v.settingsSection("AI 阅读模型", "优先使用本机 Ollama。问书、释义与回顾严格限制在当前阅读进度之前的内容。", func() {
		if v.Client.Local == nil {
			txt("外部书库的模型由 Noctua Server 管理。", 13.5, p.Muted)
			return
		}
		ui.Select(v.fieldValue("provider", "ollama"), []string{"ollama", "openai", "anthropic", "gemini"}).Style(
			wide, s.Height(36), s.Radius(9), s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.LineStrong),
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
	v.settingsSection("界面外观", "切换深色与浅色主题，快捷键 ⌘⇧D。", func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			v.chip("深色模式", v.ThemeLocked && p.Dark, func() {
				v.ThemeLocked = true
				v.Dark.Set(true)
				v.changed()
			})
			v.chip("浅色模式", v.ThemeLocked && !p.Dark, func() {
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

	line(p)
	v.settingsSection("图标风格（Kubai Icons）", "所有界面图标均由 Kubai Icons 原生渲染，可实时切换对比不同视觉风格。", func() {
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

	line(p)
	v.settingsSection("阅读主题与排版", "打开图书时默认使用的背景色与排版方式。", func() {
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

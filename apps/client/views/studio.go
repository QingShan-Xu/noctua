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
	native "github.com/heartleo/zlib/apps/client/native"
	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/purify"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
	replica "github.com/heartleo/zlib/core/sync"
	"github.com/heartleo/zlib/internal/weread"
	"github.com/heartleo/zlib/internal/zlib"
)

func (v *View) Studio() { v.command = false; v.studio = true; v.studioTab = 0; v.changed() }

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
func (v *View) section(title, caption string) {
	ui.Column().Style(wide, s.Gap(7)).Children(func() {
		txt(title, 19, v.pal.Ink).Style(s.FontWeight(s.Semibold))
		ui.Text(caption).Style(wide, s.TextColor(v.pal.Muted), s.FontSize(14), s.LineHeight(1.5))
	})
}
func (v *View) drawStudio() {
	v.sheet(636, func() {
		ui.Row().Style(wide, middle).Children(func() {
			v.heading("工作台", "STUDIO")
			ui.Spacer()
			v.iconButton("关闭工作台", "close", v.Back)
		})
		ui.Row().Style(wide, s.Wrap(true), s.Gap(6)).Children(func() {
			for i, label := range []string{"书源", "书库管理", "同步", "AI 模型", "设备"} {
				v.chip(label, v.studioTab == i, func() { v.studioTab = i; v.changed() })
			}
		})
		line(v.pal)
		switch v.studioTab {
		case 0:
			v.sourceSettings()
		case 1:
			v.librarySettings()
		case 2:
			v.syncSettings()
		case 3:
			v.aiSettings()
		case 4:
			v.devices()
		}
	})
}

func (v *View) sourceSettings() {
	v.section("内容来源", "添加 OPDS 书库或 RSS 订阅，也可以导入 Legado 规则。")
	for _, src := range v.Sources {
		ui.Row().Style(wide, middle).Children(func() {
			txt(src.Name, 15, v.pal.Ink).Style(grow)
			label := "启用"
			if src.Enabled {
				label = "停用"
			}
			v.chip(label, false, func() {
				src.Enabled = !src.Enabled
				if !v.fail(v.Client.Source(v.ctx, src)) {
					v.Refresh()
				}
			})
		})
	}
	ui.Row().Style(wide, s.Gap(12), middle, s.Wrap(true)).Children(func() {
		ui.Select(v.fieldValue("type", "OPDS"), []string{"OPDS", "RSS"}).Style(s.Width(140), s.Height(42), s.Radius(11), s.Background(v.pal.Layer), s.BorderColor(v.pal.Line))
		ui.Column().Style(grow, s.MinWidth(124)).Children(func() { v.input("source", "名称", false) })
	})
	v.input("address", "订阅地址", false)
	ui.Row().Style(s.Gap(10), s.Wrap(true)).Children(func() {
		v.button("添加书源", "plus", true, func() {
			src := model.SourceConfig{Kind: model.SourceKind(strings.ToLower(v.value("type"))), Name: v.value("source"), BaseURL: v.value("address"), Enabled: true}
			if !v.fail(v.Client.Source(v.ctx, src)) {
				v.Refresh()
			}
		})
		v.button("导入 Legado", "download", false, func() {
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
	gap(4)
	line(v.pal)
	v.section("正文净化", "预览正则替换效果，确认后再应用到书库。")
	v.input("sample", "粘贴原文", false)
	ui.Row().Style(wide, s.Gap(12)).Children(func() {
		ui.Column().Style(grow).Children(func() { v.input("pattern", "正则表达式", false) })
		ui.Column().Style(grow).Children(func() { v.input("replace", "替换为", false) })
	})
	rule := func() model.PurifyRule {
		return model.PurifyRule{Scope: model.PurifyScopeGlobal, Pattern: v.value("pattern"), Name: v.value("pattern"), Replacement: v.value("replace"), Enabled: true, IsRegex: true}
	}
	ui.Row().Style(s.Gap(12), s.Wrap(true)).Children(func() {
		v.button("预览结果", "", false, func() {
			d := purify.NewEngine(nil).Preview(v.value("sample"), rule())
			if !v.fail(d.Err) {
				v.Preview = fmt.Sprintf("%d 处匹配    %s", d.Matches, d.After)
				v.changed()
			}
		})
		v.button("保存规则", "", false, func() {
			if !v.fail(v.Client.Rule(v.ctx, rule())) {
				v.Context.Toast("已保存净化规则")
			}
		})
	})
	if v.Preview != "" {
		ui.Text(v.Preview).Style(wide, s.FontSize(15), s.TextColor(v.pal.Ink))
	}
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
	v.section("OPDS", "供本机阅读器访问书库和下载原书。")
	if v.Client.Local == nil {
		ui.Text(v.Client.URL + "/opds/v2").Selectable()
	} else {
		label := "开启 OPDS"
		if v.server != nil {
			label = "关闭 OPDS"
			txt(v.server.url, 14, v.pal.Ink).Selectable()
		}
		v.button(label, "globe", false, v.toggleCatalog)
	}
	line(v.pal)
	v.section("批量转换", "生成 EPUB 版本并保留原始文件。")
	v.button("全部转为 EPUB", "book", true, func() {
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
			v.button("识别图片文字", "card", false, func() {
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
}

func (v *View) syncSettings() {
	v.section("同步与加密", "选择存储位置。填写独立的加密口令可启用端到端加密。凭据仅在当前窗口使用。")
	if v.Client.Local != nil {
		kind := v.fieldValue("backend", "Local")
		ui.Select(kind, []string{"Local", "WebDAV", "S3", "Server"}).Style(wide)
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
	v.button("立即同步", "", true, func() {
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
}

func (v *View) aiSettings() {
	v.section("阅读模型", "优先使用本机 Ollama。问书、释义与回顾只发送当前进度以内的内容。")
	if v.Client.Local == nil {
		txt("由 Noctua Server 管理模型", 14, v.pal.Muted)
		return
	}
	ui.Select(v.fieldValue("provider", "ollama"), []string{"ollama", "openai", "anthropic", "gemini"}).Style(wide)
	v.input("origin", "服务地址（可选）", false)
	v.field(v.fieldValue("model", "llama3.2"), "模型名称", false)
	v.input("key", "API Key（仅本次会话）", true)
	v.button("使用此模型", "check", true, func() {
		v.AI = &assist.ChatClient{Provider: assist.Provider(v.value("provider")), Model: v.value("model"), BaseURL: v.value("origin"), APIKey: v.value("key")}
		v.Context.Toast("已应用模型设置")
	})
}

func (v *View) devices() {
	if v.Client.Local == nil {
		txt("请在本地书库使用设备投递", 15, v.pal.Muted)
		return
	}
	if v.detail != nil {
		if host, err := native.NewAppleSwiftUIHost(); err == nil && v.Window != nil {
			host.SetTitle(v.detail.Title)
			ui.NativeView(host).Style(wide, s.Height(36))
		} else {
			txt(v.detail.Title, 20, v.pal.Ink).Style(wide)
		}
	}
	v.section("微信读书", "从书籍详情选择要发送的书。授权信息仅在本次会话使用。")
	v.input("vid", "VID", false)
	v.input("device", "Device ID", false)
	v.input("refresh", "Refresh token", true)
	send := func(kindle bool) {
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
	if v.detail != nil {
		v.button("发送至微信读书", "next", true, func() { send(false) })
	}
	line(v.pal)
	v.section("Kindle", "填写已获准的发件邮箱和设备收件地址。")
	v.input("from", "发件地址", false)
	v.input("to", "Kindle 地址", false)
	v.input("smtp", "SMTP 主机", false)
	v.field(v.fieldValue("port", "465"), "端口", false)
	v.input("mailpass", "SMTP 密码", true)
	if v.detail != nil {
		v.button("发送至 Kindle", "next", true, func() { send(true) })
	}
}

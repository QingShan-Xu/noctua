package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/data"
	"github.com/heartleo/zlib/apps/client/views"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/plugin"
	"github.com/heartleo/zlib/core/server"
	"github.com/heartleo/zlib/core/service"
)

func waitFor(t *testing.T, u *ui.Tester, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out with %v", u.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		u.Frame()
	}
}

func TestClient(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, e := Connect(dir, "")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Local.Close()
	v, e := views.New(c, views.Home)
	if e != nil {
		t.Fatal(e)
	}
	u := ui.NewTester(v.Build, 1320, 840)
	defer u.Close()
	defer v.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	click := func(s string) {
		t.Helper()
		if e := u.Click(s); e != nil {
			t.Fatalf("click %q: %v (%v)", s, e, u.Texts())
		}
	}
	check := func(labels ...string) {
		t.Helper()
		for _, s := range labels {
			if !u.HasText(s) {
				t.Fatalf("missing %q in %v", s, u.Texts())
			}
		}
	}

	t.Run("HomeAndRanking", func(t *testing.T) {
		if len(v.Books) != 2 || v.Books[0].Title != "逍遥游" || v.Books[1].Title != "赤壁赋" {
			t.Fatalf("unexpected initial library: %d titles", len(v.Books))
		}
		for _, b := range v.Books {
			if b.CoverHash == "" || b.AmbientColor == "" || b.Progress != nil {
				t.Fatal("expected a jacket and no synthetic progress")
			}
		}
		check("首页", "书架", "笔记", "设置", "排行榜", "精选推荐", "更多推荐", "逍遥游", "赤壁赋", "开始阅读")
		foundZlib := false
		for _, pl := range v.Plugins {
			if pl.Manifest.ID == "noctua.zlibrary" && pl.Enabled {
				foundZlib = true
			}
		}
		if !foundZlib {
			t.Fatalf("expected bundled noctua.zlibrary plugin to be installed and enabled, got %+v", v.Plugins)
		}
	})

	t.Run("SpacesAndFolders", func(t *testing.T) {
		click("书架")
		check("古典散文", "新建文件夹", "导入图书")
		click("古典散文")
		check("全部书架", "逍遥游", "赤壁赋")
		click("全部书架")
		click("逍遥游")
		check("打开阅读器", "EPUB", "补全元数据")
		u.Key(0, ui.KeyEscape)
		click("笔记")
		check("导出 Markdown", "同步 Obsidian")
		click("首页")
		check("开始阅读")
	})

	t.Run("CommandBarFTS5", func(t *testing.T) {
		u.Key(ui.Cmd, ui.KeyK)
		check("导入图书", "打开设置")
		u.Type("逍遥游")
		waitFor(t, u, func() bool { return u.HasExactText("书籍") })
		u.Key(0, ui.KeyEscape)
		u.Key(ui.Cmd, ui.KeyK)
		u.Type("扶摇")
		waitFor(t, u, func() bool { return u.HasExactText("正文") })
		check("扶摇")
		u.Key(0, ui.KeyEscape)
	})

	t.Run("Reader", func(t *testing.T) {
		click("开始阅读")
		if v.Reader == nil || v.Reader.HUDVisible() || u.HasExactText("排行榜") || v.Reader.Preferences().Surface != model.SurfacePurePaper {
			t.Fatal("first open must be a bare Pure Paper page")
		}
		if pixel := u.Image().RGBAAt(1, 1); pixel.R != 253 || pixel.B != 251 {
			t.Fatalf("paper pixel %v", pixel)
		}
		u.ClickAt(ui.Point{X: 660, Y: 420})
		u.Advance(time.Second)
		click("Aa")
		click("True Night")
		u.Advance(time.Second)
		if v.Reader.Preferences().Surface != model.SurfaceTrueNight || u.Image().RGBAAt(1, 1).R != 0 {
			t.Fatal("night surface not applied")
		}
		u.Key(0, ui.KeyRight)
		u.Advance(time.Second)
		pg, _ := v.Reader.CurrentPage()
		if pg.Index != 1 || v.Reader.HUDVisible() {
			t.Fatalf("page %d after turn", pg.Index)
		}
		u.Key(0, ui.KeyLeft)
		u.Advance(time.Second)
		pg, _ = v.Reader.CurrentPage()
		if pg.Index != 0 {
			t.Fatal("failed to turn back")
		}
		line := pg.Lines[1]
		u.Drag(ui.Point{X: float32(line.Runs[0].X + 4), Y: float32(line.Runs[0].Y + 4)}, ui.Point{X: float32(line.Runs[9].X + 4), Y: float32(line.Runs[9].Y + 4)})
		check("划线", "想法", "释义", "问 AI")
		click("划线")
		if len(v.Notes) != 1 || v.Notes[0].SelectedText != "北冥有鱼，其名为鲲。" {
			t.Fatalf("incorrect annotation %v", v.Notes)
		}
		u.Key(0, ui.KeyRight)
		u.Advance(time.Second)
		u.Key(0, ui.KeyEscape)
		click("笔记")
		check("北冥有鱼，其名为鲲。", "1 条笔记")
		click("首页")
		click("继续阅读")
		pg, _ = v.Reader.CurrentPage()
		if pg.Index != 1 {
			t.Fatal("resume lost the saved reading point")
		}
		u.Key(0, ui.KeyEscape)
	})

	t.Run("Settings", func(t *testing.T) {
		click("设置")
		check("Z-Library 插件", "登录 Z-Library", "导入 Legado JSON", "正文净化")
		click("同步与设备")
		check("同步与加密", "立即同步", "Kindle")
		click("AI 模型")
		check("AI 阅读模型", "应用模型设置")
		click("书库与格式")
		check("全部转为 EPUB", "开启 OPDS")
		click("外观与阅读")
		check("深色模式", "阅读主题与排版")
	})

	t.Run("SQLiteReopen", func(t *testing.T) {
		if e := c.Local.Close(); e != nil {
			t.Fatal(e)
		}
		next, e := Connect(dir, "")
		if e != nil {
			t.Fatal(e)
		}
		defer next.Local.Close()
		saved, e := next.Load(t.Context())
		if e != nil || len(saved.Books) != 2 || len(saved.Notes) != 1 || saved.Notes[0].ID != v.Notes[0].ID || saved.Stats.AnnotationCount != 1 {
			t.Fatalf("reopen: %v, %d books, %d annotations", e, len(saved.Books), len(saved.Notes))
		}
		for _, kind := range []string{"md", "json", "svg"} {
			id := ""
			if kind == "svg" {
				id = saved.Notes[0].ID
			}
			raw, e := next.Export(t.Context(), id, kind)
			if e != nil || len(raw) == 0 || kind == "json" && !json.Valid(raw) {
				t.Fatalf("bad %s export: %v", kind, e)
			}
		}
	})
}

func TestFileDropAndRemote(t *testing.T) {
	dir := t.TempDir()
	a, e := service.Open(service.Config{DataDir: dir})
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c := &data.Client{Local: a, Dir: dir}
	v, e := views.New(c, views.Shelf)
	if e != nil {
		t.Fatal(e)
	}
	u := ui.NewTester(v.Build, 1100, 720)
	defer u.Close()
	defer v.Close()
	name := filepath.Join(t.TempDir(), "海边.txt")
	if e = os.WriteFile(name, []byte("第一章 天际\n清风从海上来，吹动了白帆。"), 0600); e != nil {
		t.Fatal(e)
	}
	if !u.DropFiles(ui.Point{X: 340, Y: 310}, name) {
		t.Fatal("dropped file not accepted")
	}
	waitFor(t, u, func() bool { return len(v.Books) == 1 })
	if e = Seed(a, dir); e != nil {
		t.Fatal(e)
	}
	srv := httptest.NewServer(server.NewHandler(a, server.ServerConfig{Token: "fixture"}))
	defer srv.Close()
	remote, e := data.Remote(srv.URL, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := remote.Load(t.Context())
	if e != nil || len(snapshot.Books) != 1 {
		t.Fatalf("remote library %d: %v", len(snapshot.Books), e)
	}
	b := snapshot.Books[0]
	ir, e := remote.Read(t.Context(), b)
	if e != nil || len(ir.Chapters) == 0 {
		t.Fatalf("reading through server: %v", e)
	}
	hits, e := remote.Search(t.Context(), "白帆", "")
	if e != nil || len(hits) == 0 {
		t.Fatalf("search through server: %v", e)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	events := make(chan bool, 4)
	go remote.Listen(ctx, func() {
		select {
		case events <- true:
		default:
		}
	})
	nextEvent := func() {
		select {
		case <-events:
		case <-time.After(3 * time.Second):
			t.Fatal("missing server event")
		}
	}
	nextEvent()
	n := model.Annotation{BookID: b.ID, SelectedText: "白帆", StyleColor: "sky"}
	if e = remote.Annotate(ctx, n); e != nil {
		t.Fatal(e)
	}
	nextEvent()
	out, e := remote.Export(ctx, b.ID, "md")
	if e != nil || !strings.Contains(string(out), "白帆") {
		t.Fatalf("remote export: %v", e)
	}
}

func TestMobileStack(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	a, e := service.Open(service.Config{DataDir: dir})
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	_, e = a.ImportBytes(t.Context(), "旅程.txt", []byte("第一章 远方\n落日照亮了河面。"))
	if e != nil {
		t.Fatal(e)
	}
	v, e := views.New(&data.Client{Local: a, Dir: dir}, views.Home)
	if e != nil {
		t.Fatal(e)
	}
	v.Router = ui.NewRouter("/")
	v.Router.SystemStack = true
	u := ui.NewTester(v.Build, 390, 844)
	defer u.Close()
	defer v.Close()
	if e = u.Click("开始阅读"); e != nil {
		t.Fatal(e)
	}
	u.Advance(time.Second)
	if v.Router.Path() != "/read" || v.Reader == nil {
		t.Fatalf("route %s", v.Router.Path())
	}
	v.Router.Back()
	u.Advance(time.Second)
	if v.Reader != nil || !u.HasText("继续阅读") {
		t.Fatalf("return to tabs: %v", u.Texts())
	}
}

func TestGallery(t *testing.T) {
	dir := t.TempDir()
	a, err := service.Open(service.Config{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for i := range 40 {
		title := fmt.Sprintf("Volume %02d", i)
		if _, err := a.ImportBytes(t.Context(), title+".txt", []byte(title+"\nAn extract.")); err != nil {
			t.Fatal(err)
		}
	}
	v, err := views.New(&data.Client{Dir: dir, Local: a}, views.Shelf)
	if err != nil {
		t.Fatal(err)
	}
	v.Dark.Set(true)
	u := ui.NewTester(v.Build, 1180, 760)
	defer u.Close()
	defer v.Close()
	if !u.HasText("Volume 00") || u.HasText("Volume 39") {
		t.Fatalf("expected visible rows only: %v", u.Texts())
	}
	if px := u.Image().RGBAAt(1, 1); px.R != 16 {
		t.Fatalf("obsidian topbar chrome was not applied, got %v", px)
	}
	if err := u.Focus("筛选书架"); err != nil {
		t.Fatal(err)
	}
	u.Type("Volume 39")
	if !u.HasText("Volume 39") || u.HasText("Volume 00") {
		t.Fatalf("bad filter results %v", u.Texts())
	}
	if err := u.Click("Volume 39"); err != nil {
		t.Fatal(err)
	}
	if err := u.Focus("新建文件夹并加入"); err != nil {
		t.Fatal(err)
	}
	u.Type("Collection")
	u.Key(0, ui.KeyEnter)
	names, err := a.Store.ListCollections()
	if err != nil || len(names) != 1 || names[0].BookCount != 1 {
		t.Fatalf("new folder %v: %v", names, err)
	}
}

func writeTestPlugin(t *testing.T, id, name, body string) string {
	t.Helper()
	pkg := t.TempDir()
	manifest := fmt.Sprintf(
		`{"id":%q,"name":%q,"version":"1.0.0","description":"Fixture","entrypoint":"main.js","capabilities":["content_source"],"sha256":"%x"}`,
		id, name, sha256.Sum256([]byte(body)),
	)
	if err := os.WriteFile(filepath.Join(pkg, "plugin.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "main.js"), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return pkg
}

func TestMultiSourceProgressiveDisclosureUI(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, err := Connect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Local.Close()

	v, err := views.New(c, views.Home)
	if err != nil {
		t.Fatal(err)
	}
	u := ui.NewTester(v.Build, 1320, 840)
	defer u.Close()
	defer v.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	// 1. Single-source Z-Library default: progressive disclosure keeps Home clean.
	if err := u.Click("打开分类"); err != nil {
		t.Fatalf("open category popover: %v", err)
	}
	if !u.HasText("出版图书") || !u.HasText("网络小说") {
		t.Fatalf("expected standard category groups in popover, got %v", u.Texts())
	}
	if u.HasText("按书源浏览") {
		t.Fatalf("single-source mode must not show 按书源浏览 clutter: %v", u.Texts())
	}
	u.Key(0, ui.KeyEscape)

	// 2. Install two additional content_source plugins (one with custom charts & native categories).
	alphaPkg := writeTestPlugin(t, "plug.alpha", "星海书阁", `
		export function charts(){ return [{id:"hot",name:"热销榜"},{id:"rise",name:"飙升榜"}] }
		export function categories(){ return [{name:"硬科幻",url:"cat:hard-scifi",channel:"publish",standard:"科幻",kind:"category"}] }
		export function chart(chartId, category, page){
			return [{book_url:"alpha:chart1",title:"星海榜单 " + chartId,authors:["陈星"],format:"epub",latest_chapter:"9.6 分"}]
		}
		export function discover(category, page){
			return [
				{book_url:"alpha:shared",title:"银河远征",authors:["林舟"],isbn:"9787536692930",cover_url:"https://covers.example/galaxy.jpg",description:"来自星海书阁的精校版本",format:"epub",word_count:"2.4 MB",latest_chapter:"9.5★"},
				{book_url:"alpha:only",title:"星海独享",authors:["陈星"],format:"epub",word_count:"1.8 MB"}
			]
		}
		export function search(query, page){
			return [
				{book_url:"alpha:shared",title:"银河远征",authors:["林舟"],isbn:"9787536692930",cover_url:"https://covers.example/galaxy.jpg",description:"来自星海书阁的精校版本",format:"epub",word_count:"2.4 MB"}
			]
		}
	`)
	betaPkg := writeTestPlugin(t, "plug.beta", "清风书屋", `
		export function discover(category, page){
			return [
				{book_url:"beta:shared",title:"银河远征",authors:["林舟"],isbn:"9787536692930",format:"txt",word_count:"1.2 MB",latest_chapter:"完结"}
			]
		}
		export function search(query, page){
			return [
				{book_url:"beta:shared",title:"银河远征",authors:["林舟"],isbn:"9787536692930",format:"txt",word_count:"1.2 MB",latest_chapter:"完结"}
			]
		}
	`)
	if _, err := c.Local.InstallPlugin(t.Context(), plugin.InstallRequest{Path: alphaPkg}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Local.InstallPlugin(t.Context(), plugin.InstallRequest{Path: betaPkg}); err != nil {
		t.Fatal(err)
	}
	v.Refresh()

	// Wait for multi-source Home aggregate & swimlanes to appear.
	waitFor(t, u, func() bool {
		return u.HasText("星海书阁") && u.HasText("清风书屋") && u.HasText("银河远征")
	})

	// Z-Library (unauthenticated) shows quiet 需登录 badge while healthy sources render live books.
	if !u.HasText("需登录") {
		t.Fatalf("expected quiet 需登录 badge on unauthenticated Z-Library swimlane: %v", u.Texts())
	}

	// Category popover now unlocks 按书源浏览 and native categories.
	if err := u.Click("打开分类"); err != nil {
		t.Fatalf("open category popover in multi-source mode: %v", err)
	}
	if !u.HasText("按书源浏览") {
		t.Fatalf("expected 按书源浏览 in multi-source popover: %v", u.Texts())
	}
	if err := u.Click("书源 星海书阁"); err != nil {
		t.Fatalf("select source in popover: %v", err)
	}
	if !u.HasText("硬科幻") {
		t.Fatalf("expected native category 硬科幻 under 星海书阁: %v", u.Texts())
	}
	u.Key(0, ui.KeyEscape)
	// Clear source filter via removable chip back to aggregated view.
	if err := u.Click("清除书源筛选 星海书阁"); err != nil {
		t.Fatalf("clear active source chip: %v", err)
	}

	// Right ranking rail dynamically adapts chart tabs to the selected source.
	if err := u.Click("榜单书源 星海书阁"); err != nil {
		t.Fatalf("switch rank source to 星海书阁: %v", err)
	}
	waitFor(t, u, func() bool { return u.HasText("热销榜") && u.HasText("飙升榜") && u.HasText("星海榜单 hot") })
	if err := u.Click("飙升榜"); err != nil {
		t.Fatalf("click chart tab 飙升榜: %v", err)
	}
	waitFor(t, u, func() bool { return u.HasText("星海榜单 rise") })

	// ⌘K multi-source search shows 全部书源 scope tab & merged +1 源 badge, and opens detail with 可用书源 (2).
	u.Key(ui.Cmd, ui.KeyK)
	if !u.HasText("全部书源") {
		t.Fatalf("expected 全部书源 scope tab in ⌘K: %v", u.Texts())
	}
	u.Type("银河")
	waitFor(t, u, func() bool { return u.HasText("星海书阁 +1 源") })
	if err := u.Click("银河远征"); err != nil {
		t.Fatalf("open merged ⌘K hit: %v", err)
	}
	waitFor(t, u, func() bool { return u.HasText("可用书源 (2)") })
	u.Key(0, ui.KeyEscape)

	// Settings displays 首页展示 governance chips; hiding alpha & beta collapses Home back to single-source mode.
	if err := u.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	if !u.HasText("首页展示") {
		t.Fatalf("expected 首页展示 toggle in settings: %v", u.Texts())
	}
	if _, err := c.Local.SetPluginShowOnHome("plug.alpha", false); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Local.SetPluginShowOnHome("plug.beta", false); err != nil {
		t.Fatal(err)
	}
	v.Refresh()
	u.Frame()
	if err := u.Click("首页"); err != nil {
		t.Fatalf("return home: %v", err)
	}
	waitFor(t, u, func() bool { return !u.HasText("星海书阁") && u.HasText("热门") && u.HasText("口碑") })

	// Even with ShowOnHome=false, ⌘K still searches ALL enabled sources!
	u.Key(ui.Cmd, ui.KeyK)
	if !u.HasText("全部书源") {
		t.Fatalf("expected 全部书源 scope tab even when hidden from Home: %v", u.Texts())
	}
	u.Type("银河")
	waitFor(t, u, func() bool { return u.HasText("星海书阁 +1 源") })
	u.Key(0, ui.KeyEscape)
}

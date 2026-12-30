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

	t.Run("CleanEmptyStart", func(t *testing.T) {
		if len(v.Books) != 0 {
			t.Fatalf("expected clean empty startup with 0 books, got %d", len(v.Books))
		}
		if len(v.Plugins) != 0 {
			t.Fatalf("expected clean empty startup with 0 plugins, got %+v", v.Plugins)
		}
		check("首页", "书库", "书架", "笔记", "设置", "书库为空", "导入图书", "安装书源插件")
		if u.HasText("逍遥游") || u.HasText("三体") {
			t.Fatalf("clean empty start must never render mock or seeded books: %v", u.Texts())
		}
		// Verify the mathematical wireframe illustration stays strictly achromatic and subtly animates over time.
		img0 := u.Image()
		u.Advance(2 * time.Second)
		img1 := u.Image()
		var movedPixels int
		b := img0.Bounds()
		for y := b.Dy()/2 - 120; y <= b.Dy()/2; y++ {
			for x := b.Dx()/2 - 90; x <= b.Dx()/2 + 90; x++ {
				p0 := img0.RGBAAt(x, y)
				p1 := img1.RGBAAt(x, y)
				if p0 != p1 {
					movedPixels++
				}
				// Ensure achromatic monochrome drafting lines (no saturated color fills or blue glow).
				maxCh := max(int(p1.R), max(int(p1.G), int(p1.B)))
				minCh := min(int(p1.R), min(int(p1.G), int(p1.B)))
				if maxCh-minCh > 12 {
					t.Fatalf("empty-state mathematical wireframe should remain achromatic, got pixel %v at (%d,%d)", p1, x, y)
				}
			}
		}
		if movedPixels == 0 {
			t.Fatal("expected subtle continuous wireframe animation to advance pixels across 2s")
		}
		click("书库")
		check("书库暂无内容", "安装书源插件", "排行榜", "暂无榜单数据")
		click("书架")
		check("书架为空", "导入图书")
		click("笔记")
		check("暂无笔记")
		click("首页")
		check("书库为空")
	})

	// Seed two local books explicitly to exercise Home, Shelf, FTS5, Reader, Notes, and Settings.
	if err := Seed(c.Local, dir); err != nil {
		t.Fatal(err)
	}
	v.Refresh()
	u.Frame()
	waitFor(t, u, func() bool { return len(v.Books) == 2 && u.HasText("逍遥游") })

	t.Run("HomeAndStore", func(t *testing.T) {
		if len(v.Books) != 2 || v.Books[0].Title != "逍遥游" || v.Books[1].Title != "赤壁赋" {
			t.Fatalf("unexpected seeded library: %d titles", len(v.Books))
		}
		for _, b := range v.Books {
			if b.CoverHash == "" || b.AmbientColor == "" || b.Progress != nil {
				t.Fatal("expected a jacket and no synthetic progress")
			}
		}
		check("首页", "书库", "书架", "笔记", "设置", "书摘", "逍遥游", "开始阅读", "未连接外部书源")
		if u.HasExactText("排行榜") {
			t.Fatal("Home must stay serene without the Ranking rail; Ranking belongs in 书库")
		}
		// Navigate to 书库 (Store) and verify categories + empty honest Ranking rail live there.
		click("书库")
		check("排行榜", "热门", "推荐", "新书", "口碑", "全部分类", "书库暂无内容")
		click("首页")
		check("书摘", "开始阅读")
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
		check("已安装插件", "安装插件", "尚未安装任何插件", "导入 Legado JSON", "正文净化")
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
	if err := EnsureBundledPlugin(c.Local, dir, "noctua.zlibrary"); err != nil {
		t.Fatalf("install zlibrary fixture: %v", err)
	}

	v, err := views.New(c, views.Store)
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
	if err := u.Click("书库"); err != nil {
		t.Fatalf("return to store: %v", err)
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

func TestBundledChartsWeightedFusionAndRouteResolutionUI(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, err := Connect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Local.Close()

	// EnsureBundledPlugins installs Z-Library + all 4 built-in public chart plugins.
	if err := EnsureBundledPlugins(c.Local, dir); err != nil {
		t.Fatalf("EnsureBundledPlugins: %v", err)
	}
	installed := c.Local.ListPlugins()
	if len(installed) < 5 {
		t.Fatalf("expected 5 bundled plugins installed, got %d", len(installed))
	}

	// Hide live-network bundled charts in this offline test and install 2 deterministic
	// chart-only plugins + 1 searchable/downloadable route plugin to test the full UI flow.
	for _, id := range []string{"noctua.weread-charts", "noctua.douban-charts", "noctua.apple-books-charts", "noctua.openlibrary-charts"} {
		if _, err := c.Local.SetPluginShowOnHome(id, false); err != nil {
			t.Fatalf("hide %s: %v", id, err)
		}
	}

	chartA := writeTestPlugin(t, "chart.alpha", "甲榜单", `
		export function charts(){ return [{id:"popular",name:"热门"},{id:"rating",name:"口碑"}] }
		export function chart(chartId, category, page){
			return [
				{book_url:"ca:1",title:"甲独享书",authors:["作者甲"]},
				{book_url:"ca:2",title:"三体（全三册）",authors:["刘慈欣"],isbn:"9787536692930",description:"地球往事三部曲。"}
			]
		}
		export function discover(category, page){ return chart("popular", category, page) }
	`)
	chartB := writeTestPlugin(t, "chart.beta", "乙榜单", `
		export function charts(){ return [{id:"popular",name:"热门"},{id:"rating",name:"口碑"}] }
		export function chart(chartId, category, page){
			return [
				{book_url:"cb:1",title:"三体",authors:["[中] 刘慈欣"],latest_chapter:"9.5★"},
				{book_url:"cb:2",title:"乙独享书",authors:["作者乙"]}
			]
		}
		export function discover(category, page){ return chart("popular", category, page) }
	`)
	routePlugin := writeTestPlugin(t, "route.direct", "直连线路", `
		export function discover(){ return [] }
		export function search(q, page){
			return [{book_url:"rd:santi",title:"三体",authors:["刘慈欣"],isbn:"9787536692930",format:"epub",word_count:"2.1 MB"}]
		}
		export function download(ref, dest){ return {path: dest, format: "epub"} }
	`)
	for _, pkg := range []string{chartA, chartB, routePlugin} {
		if _, err := c.Local.InstallPlugin(t.Context(), plugin.InstallRequest{Path: pkg}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.Local.SetPluginShowOnHome("route.direct", false); err != nil {
		t.Fatal(err)
	}

	v, err := views.New(c, views.Store)
	if err != nil {
		t.Fatal(err)
	}
	u := ui.NewTester(v.Build, 1320, 840)
	defer u.Close()
	defer v.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	// Default multi-source leaderboard renders weighted fusion (综合排行榜) with 2 榜融合 badge.
	waitFor(t, u, func() bool {
		return u.HasText("综合排行榜") && u.HasText("2 榜融合") && u.HasText("三体")
	})

	// Clicking the fused chart-only book opens detail sheet, displays chart attributions,
	// and automatically resolves the matching downloadable route from 直连线路.
	if err := u.Click("三体（全三册）"); err != nil {
		if err2 := u.Click("三体"); err2 != nil {
			t.Fatalf("click fused book: %v / %v", err, err2)
		}
	}
	waitFor(t, u, func() bool {
		return u.HasText("上榜来源 · 权重融合") && u.HasText("直连线路")
	})
	u.Key(0, ui.KeyEscape)

	// Settings displays role badges (排行榜发现 / 书源线路) and weight chips (权重).
	if err := u.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	waitFor(t, u, func() bool {
		return u.HasText("排行榜发现") && u.HasText("书源线路") && u.HasText("权重 1x")
	})
}

func TestReaderOpensInDedicatedWindow(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, err := Connect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Local.Close()
	if err := Seed(c.Local, dir); err != nil {
		t.Fatal(err)
	}

	mainView, err := views.New(c, views.Home)
	if err != nil {
		t.Fatal(err)
	}
	var openedBook model.Book
	var openedCount int
	mainView.OpenBookWindow = func(b model.Book, _ *model.Locator) {
		openedBook = b
		openedCount++
	}

	u := ui.NewTester(mainView.Build, 1320, 840)
	defer u.Close()
	defer mainView.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	// Clicking 开始阅读 delegates to the dedicated reader window hook and keeps the main window on Home.
	if err := u.Click("开始阅读"); err != nil {
		t.Fatalf("click 开始阅读: %v", err)
	}
	if openedCount != 1 || openedBook.Title != "逍遥游" {
		t.Fatalf("expected dedicated window open for 逍遥游, got count=%d title=%q", openedCount, openedBook.Title)
	}
	if mainView.Reader != nil || !u.HasText("书摘") {
		t.Fatalf("main window must stay on Home while book opens in its own window")
	}

	// Verify ReaderOnly view loads the book directly, supports turning pages, and fires sync/prefs callbacks.
	rv, err := views.New(c, views.Home)
	if err != nil {
		t.Fatal(err)
	}
	var synced, prefsSynced bool
	rv.ReaderOnly = true
	rv.InitialBook = &openedBook
	rv.OnBookSync = func() { synced = true }
	rv.OnPrefsChanged = func(model.ReaderPreferences) { prefsSynced = true }

	ru := ui.NewTester(rv.Build, 1040, 780)
	defer ru.Close()
	defer rv.Close()

	if rv.Reader == nil || ru.HasExactText("精选推荐") {
		t.Fatalf("ReaderOnly view must render only the book canvas")
	}
	ru.Key(0, ui.KeyRight)
	ru.ClickAt(ui.Point{X: 520, Y: 390})
	ru.Advance(time.Second)
	if err := ru.Click("Aa"); err != nil {
		t.Fatalf("open Aa in reader window: %v", err)
	}
	if err := ru.Click("True Night"); err != nil {
		t.Fatalf("switch surface in reader window: %v", err)
	}
	if !prefsSynced {
		t.Fatal("expected reader surface change to sync preferences back to main window")
	}
	rv.Close()
	if !synced {
		t.Fatal("expected closing reader window to sync progress back to main window")
	}
}

func TestBadgesAlignedAndMotionAnimates(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, err := Connect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Local.Close()
	if err := Seed(c.Local, dir); err != nil {
		t.Fatal(err)
	}
	catalogPkg := writeTestPlugin(t, "plug.motion", "星海测试书库", `
		export function discover(category, page){
			return [
				{book_url:"m:1",title:"深空纪元",authors:["林远"],channel:"publish",format:"epub",year:"2024",latest_chapter:"9.5★",description:"跨越光年的文明史诗与人类命运思辨。",tags:["科幻"]},
				{book_url:"m:2",title:"丝路行记",authors:["陈墨"],channel:"publish",format:"epub",year:"2023",latest_chapter:"9.2★",description:"沿着古老商道重走东西方文明交汇之处。",tags:["历史"]},
				{book_url:"m:3",title:"时间褶皱",authors:["周宁"],channel:"publish",format:"epub",year:"2022",latest_chapter:"9.1★",description:"在相对论边界重新审视记忆与时间。",tags:["哲学"]},
				{book_url:"m:4",title:"长安风物",authors:["沈禾"],channel:"publish",format:"epub",year:"2021",latest_chapter:"9.0★",description:"市井烟火与盛唐制度交织的历史画卷。",tags:["历史"]},
				{book_url:"m:5",title:"群星低语",authors:["陆辰"],channel:"publish",format:"epub",year:"2024",latest_chapter:"9.4★",description:"遥远星环深处的信号唤醒沉睡的方舟。",tags:["科幻"]},
				{book_url:"m:6",title:"青铜铭文",authors:["许安"],channel:"publish",format:"epub",year:"2020",latest_chapter:"8.9★",description:"从器物铭文读懂礼乐文明的源流。",tags:["历史"]},
				{book_url:"m:7",title:"轨道灯塔",authors:["江澄"],channel:"publish",format:"epub",year:"2023",latest_chapter:"9.3★",description:"拉格朗日点守塔人的孤独与守望。",tags:["科幻"]},
				{book_url:"m:8",title:"江山舆图",authors:["顾言"],channel:"publish",format:"epub",year:"2019",latest_chapter:"9.1★",description:"从古地图线条看懂山河变迁与王朝兴替。",tags:["历史"]}
			]
		}
	`)
	if _, err := c.Local.InstallPlugin(t.Context(), plugin.InstallRequest{Path: catalogPkg}); err != nil {
		t.Fatal(err)
	}

	v, err := views.New(c, views.Home)
	if err != nil {
		t.Fatal(err)
	}
	u := ui.NewTester(v.Build, 1320, 840)
	defer u.Close()
	defer v.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})
	waitFor(t, u, func() bool { return u.HasText("深空纪元") && u.HasText("丝路行记") && u.HasText("精选推荐") })
	u.Advance(time.Second)

	// 1. Verify badge ink is vertically centered inside its pill background (regression for
	// column-oriented ui.Box pinning badge text to the top edge).
	checkBadgeCentered := func(label string) {
		t.Helper()
		r, ok := u.Find(label)
		if !ok {
			t.Fatalf("badge text %q not found", label)
		}
		img := u.Image()
		b := img.Bounds()
		// Scan a small vertical strip around the text to detect the pill background
		// vs the brighter glyph ink pixels.
		midX := int(r.X + r.W/2)
		midY := int(r.Y + r.H/2)
		y0 := max(b.Min.Y, int(r.Y)-16)
		y1 := min(b.Max.Y-1, int(r.Y+r.H)+16)
		bgRef := img.RGBAAt(midX, max(b.Min.Y, y0))
		lum := func(x, y int) int {
			px := img.RGBAAt(x, y)
			return int(px.R) + int(px.G) + int(px.B)
		}
		bgLum := int(bgRef.R) + int(bgRef.G) + int(bgRef.B)
		// Walk contiguously outward from midY so adjacent lines of text below the badge
		// are never mistaken for part of the pill background.
		pillTop, pillBot := -1, -1
		if lum(midX, midY)-bgLum > 12 {
			pillTop, pillBot = midY, midY
			for y := midY - 1; y >= y0 && lum(midX, y)-bgLum > 12; y-- {
				pillTop = y
			}
			for y := midY + 1; y <= y1 && lum(midX, y)-bgLum > 12; y++ {
				pillBot = y
			}
		}
		if pillTop < 0 || pillBot-pillTop < 14 {
			t.Fatalf("badge %q pill background not detected around %+v (top=%d bot=%d)", label, r, pillTop, pillBot)
		}
		inkTop, inkBot := -1, -1
		for y := pillTop; y <= pillBot; y++ {
			for x := max(b.Min.X, int(r.X)); x < min(b.Max.X, int(r.X+r.W)); x++ {
				if lum(x, y)-bgLum > 110 {
					if inkTop < 0 {
						inkTop = y
					}
					inkBot = y
				}
			}
		}
		if inkTop < 0 {
			t.Fatalf("badge %q ink pixels not detected inside pill [%d..%d]", label, pillTop, pillBot)
		}
		topMargin := inkTop - pillTop
		botMargin := pillBot - inkBot
		diff := topMargin - botMargin
		if diff < 0 {
			diff = -diff
		}
		if diff > 3 {
			t.Fatalf("badge %q text not vertically centered: pill=[%d..%d] ink=[%d..%d] topMargin=%d botMargin=%d",
				label, pillTop, pillBot, inkTop, inkBot, topMargin, botMargin)
		}
	}

	checkBadgeCentered("古典散文 · 本地")
	checkBadgeCentered("科幻")
	checkBadgeCentered("历史")

	// 2. Verify critically-damped GPU animations actually engage across key interactions.
	assertAnimates := func(name string, act func()) {
		t.Helper()
		u.Advance(time.Second)
		act()
		if !u.Animating() {
			t.Fatalf("expected %s to trigger native GPU transition", name)
		}
		u.Advance(time.Second)
	}

	assertAnimates("Home Left Showcase slide + Oklab wash + numeric roll", func() {
		if err := u.Click("封面 2"); err != nil {
			t.Fatal(err)
		}
	})
	assertAnimates("Home Quote crossfade + numeric roll", func() {
		if err := u.Click("下一条书摘"); err != nil {
			t.Fatal(err)
		}
	})
	assertAnimates("Home Featured picks numeric roll", func() {
		if err := u.Click("下一组推荐"); err != nil {
			t.Fatal(err)
		}
	})
	assertAnimates("Book detail sheet slide-in", func() {
		if err := u.Click("详情"); err != nil {
			t.Fatal(err)
		}
	})
	u.Key(0, ui.KeyEscape)
	u.Advance(time.Second)

	assertAnimates("Top navigation shared-element pill glide", func() {
		if err := u.Click("书库"); err != nil {
			t.Fatal(err)
		}
	})
	checkBadgeCentered("哲学")
	assertAnimates("Store ranking underline glide", func() {
		if err := u.Click("新书"); err != nil {
			t.Fatal(err)
		}
	})
	assertAnimates("Command palette Enter float-in", func() {
		u.Key(ui.Cmd, ui.KeyK)
	})
	u.Key(0, ui.KeyEscape)
	u.Advance(time.Second)
}

func TestZeroUIPluginAuthFlowInSettings(t *testing.T) {
	t.Setenv("NOCTUA_OFFLINE", "1")
	dir := t.TempDir()
	c, err := Connect(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Local.Close()
	if err := EnsureBundledPlugin(c.Local, dir, "noctua.zlibrary"); err != nil {
		t.Fatalf("install zlibrary fixture: %v", err)
	}

	// Install a completely custom third-party headless plugin (zero UI files, zero hardcoded views).
	pkgDir := filepath.Join(t.TempDir(), "custom-auth")
	if err := os.MkdirAll(pkgDir, 0700); err != nil {
		t.Fatal(err)
	}
	const js = `
		export function authStatus() {
			const k = noctua.secrets.get("api_key")
			return {
				logged_in: Boolean(k),
				account: k ? "reader@example.com" : "",
				description: k ? "通过宿主加密密钥库托管" : ""
			}
		}
		export function authStep(stepId, input) {
			if (!stepId) {
				return {
					kind: "form",
					step_id: "key_form",
					submit_label: "连接测试书源",
					fields: [
						{ name: "api_key", label: "访问密钥", kind: "password", placeholder: "输入测试密钥", required: true }
					]
				}
			}
			if (!input || input.api_key !== "FAKE-CUSTOM-KEY") {
				return {
					kind: "form",
					step_id: "key_form",
					submit_label: "连接测试书源",
					message: "密钥无效",
					fields: [
						{ name: "api_key", label: "访问密钥", kind: "password", placeholder: "输入测试密钥", required: true }
					]
				}
			}
			noctua.secrets.set("api_key", input.api_key)
			return { kind: "done", status: authStatus() }
		}
		export function discover() { return [] }
	`
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(js)))
	manifest := fmt.Sprintf(`{"id":"custom.headless","name":"云端测试源","version":"1.0.0","description":"Zero-UI auth fixture","entrypoint":"main.js","capabilities":["content_source"],"permissions":["secrets"],"sha256":%q}`, sum)
	if err := os.WriteFile(filepath.Join(pkgDir, "main.js"), []byte(js), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "plugin.json"), []byte(manifest), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Local.InstallPlugin(context.Background(), plugin.InstallRequest{Path: pkgDir}); err != nil {
		t.Fatalf("install custom plugin: %v", err)
	}

	v, err := views.New(c, views.Home)
	if err != nil {
		t.Fatal(err)
	}
	u := ui.NewTester(v.Build, 1320, 840)
	defer u.Close()
	defer v.Close()
	u.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	if err := u.Click("设置"); err != nil {
		t.Fatalf("open settings: %v", err)
	}
	u.Advance(time.Second)

	// Both Z-Library (upgraded to zero-UI auth) and our brand-new third-party plugin
	// render their declarative native forms via the single generic host renderer.
	for _, want := range []string{"Z-Library 插件", "登录 Z-Library", "Cookie 会话登录", "云端测试源 插件", "连接测试书源"} {
		if !u.HasText(want) {
			t.Fatalf("expected %q in Settings, visible: %v", want, u.Texts())
		}
	}

	// Switch Z-Library to Cookie tab declaratively via generic tab switcher.
	if err := u.Click("Cookie 会话登录"); err != nil {
		t.Fatalf("click Cookie tab: %v", err)
	}
	if !u.HasText("保存会话并连接") {
		t.Fatalf("expected cookie tab submit button, visible: %v", u.Texts())
	}

	// Sign into custom third-party plugin through the generic host form!
	if err := u.Click("输入测试密钥"); err != nil {
		t.Fatalf("focus custom key input: %v", err)
	}
	u.Type("FAKE-CUSTOM-KEY")
	if err := u.Click("连接测试书源"); err != nil {
		t.Fatalf("submit custom plugin auth: %v", err)
	}
	waitFor(t, u, func() bool { return u.HasText("reader@example.com") && u.HasText("退出登录") })

	// Sign out through generic logout button and verify secret wiped.
	if err := u.Click("退出登录"); err != nil {
		t.Fatalf("click logout: %v", err)
	}
	waitFor(t, u, func() bool { return u.HasText("连接测试书源") && !u.HasText("reader@example.com") })
}

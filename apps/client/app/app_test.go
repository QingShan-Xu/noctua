package app

import (
	"context"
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
	dir := t.TempDir()
	c, e := Connect(dir, "")
	if e != nil {
		t.Fatal(e)
	}
	defer c.Local.Close()
	v, e := views.New(c, views.Now)
	if e != nil {
		t.Fatal(e)
	}
	u := ui.NewTester(v.Build, 1200, 820)
	defer u.Close()
	defer v.Close()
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

	t.Run("ReadingNow", func(t *testing.T) {
		if len(v.Books) != 2 || v.Books[0].Title != "逍遥游" || v.Books[1].Title != "赤壁赋" {
			t.Fatalf("unexpected initial library: %d titles", len(v.Books))
		}
		for _, b := range v.Books {
			if b.CoverHash == "" || b.AmbientColor == "" || b.Progress != nil {
				t.Fatal("expected a jacket and no synthetic progress")
			}
		}
		check("正在读", "逍遥游", "赤壁赋", "开始阅读")
		img := u.Image()
		if img.Bounds().Dx() != 1200 || img.RGBAAt(330, 320).B <= img.RGBAAt(330, 320).R {
			t.Fatal("missing cover artwork")
		}
	})
	t.Run("Spaces", func(t *testing.T) {
		click("书库")
		check("LIBRARY", "导入书籍")
		click("逍遥游")
		check("打开阅读器", "EPUB", "补全元数据")
		u.Key(0, ui.KeyEscape)
		click("思绪")
		check("THOUGHTS", "Markdown", "Obsidian")
		click("正在读")
		check("开始阅读")
	})
	t.Run("CommandBarFTS5", func(t *testing.T) {
		u.Key(ui.Cmd, ui.KeyK)
		check("导入书籍", "打开工作台")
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
		if v.Reader == nil || v.Reader.HUDVisible() || u.HasExactText("书库") || v.Reader.Preferences().Surface != model.SurfacePurePaper {
			t.Fatal("first open must be a bare Pure Paper page")
		}
		if pixel := u.Image().RGBAAt(1, 1); pixel.R != 253 || pixel.B != 251 {
			t.Fatalf("paper pixel %v", pixel)
		}
		u.ClickAt(ui.Point{X: 600, Y: 410})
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
		click("思绪")
		check("北冥有鱼，其名为鲲。", "1 条摘录")
		click("正在读")
		click("继续阅读")
		pg, _ = v.Reader.CurrentPage()
		if pg.Index != 1 {
			t.Fatal("resume lost the saved reading point")
		}
		u.Key(0, ui.KeyEscape)
	})
	t.Run("Studio", func(t *testing.T) {
		click("工作台")
		check("导入 Legado", "正文净化")
		click("同步")
		check("同步与加密", "立即同步")
		click("AI 模型")
		check("阅读模型", "使用此模型")
		click("书库管理")
		check("批量转换", "开启 OPDS")
		click("设备")
		check("Kindle")
		u.Key(0, ui.KeyEscape)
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
	v, e := views.New(c, views.Library)
	if e != nil {
		t.Fatal(e)
	}
	u := ui.NewTester(v.Build, 900, 680)
	defer u.Close()
	defer v.Close()
	name := filepath.Join(t.TempDir(), "海边.txt")
	if e = os.WriteFile(name, []byte("第一章 天际\n清风从海上来，吹动了白帆。"), 0600); e != nil {
		t.Fatal(e)
	}
	if !u.DropFiles(ui.Point{X: 240, Y: 310}, name) {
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
	v, e := views.New(&data.Client{Local: a, Dir: dir}, views.Now)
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
	for i := range 24 {
		title := fmt.Sprintf("Volume %02d", i)
		if _, err := a.ImportBytes(t.Context(), title+".txt", []byte(title+"\nAn extract.")); err != nil {
			t.Fatal(err)
		}
	}
	v, err := views.New(&data.Client{Dir: dir, Local: a}, views.Library)
	if err != nil {
		t.Fatal(err)
	}
	v.Dark.Set(true)
	u := ui.NewTester(v.Build, 920, 720)
	defer u.Close()
	defer v.Close()
	if !u.HasText("Volume 00") || u.HasText("Volume 23") {
		t.Fatalf("expected visible rows only: %v", u.Texts())
	}
	if u.Image().RGBAAt(1, 1).R != 10 {
		t.Fatal("obsidian chrome was not applied")
	}
	if err := u.Focus("筛选书库"); err != nil {
		t.Fatal(err)
	}
	u.Type("Volume 23")
	if !u.HasText("Volume 23") || u.HasText("Volume 00") {
		t.Fatalf("bad filter results %v", u.Texts())
	}
	if err := u.Click("Volume 23"); err != nil {
		t.Fatal(err)
	}
	if err := u.Focus("新建书架"); err != nil {
		t.Fatal(err)
	}
	u.Type("Collection")
	u.Key(0, ui.KeyEnter)
	names, err := a.Store.ListCollections()
	if err != nil || len(names) != 1 || names[0].BookCount != 1 {
		t.Fatalf("new shelf %v: %v", names, err)
	}
}

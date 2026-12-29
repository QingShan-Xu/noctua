package app

import (
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/data"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/apps/client/views"
)

// Capture exercises the actual controls and rasterizes 2x GPU scenes in dark obsidian
// mode with macOS traffic-light safe insets simulated.
func Capture(client *data.Client, dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	v, err := views.New(client, views.Home)
	if err != nil {
		return err
	}
	v.Dark.Set(os.Getenv("NOCTUA_LIGHT") != "1")
	t := ui.NewTester(v.Build, 1320, 840)
	defer t.Close()
	defer v.Close()
	t.SetScale(2)
	// Simulate macOS TitleBarHiddenInset traffic lights (x=18..70, height=52).
	t.SetTitleBar(ui.TitleBar{Height: 52, Left: 78, Bottom: 31, ControlsLeft: 18})

	shot := func(name string) error {
		t.Advance(time.Second)
		f, e := os.Create(filepath.Join(dir, name+".png"))
		if e != nil {
			return e
		}
		return errors.Join(png.Encode(f, t.Image()), f.Close())
	}
	click := func(label string) error {
		if e := t.Click(label); e != nil {
			return fmt.Errorf("%w, visible %v", e, t.Texts())
		}
		return nil
	}

	// Open book, turn a page to create real reading progress, return to Home.
	if err = click("开始阅读"); err != nil {
		return err
	}
	t.Key(0, ui.KeyRight)
	t.Advance(time.Second)
	t.Key(0, ui.KeyEscape)

	// Wait briefly for real photographic book covers (Douban / Open Library / Google Books)
	// to finish decoding when online.
	for start := time.Now(); v.CoversLoading() && time.Since(start) < 12*time.Second; {
		time.Sleep(40 * time.Millisecond)
		t.Frame()
	}

	if os.Getenv("NOCTUA_ICON_COMPARE") == "1" {
		v.SetIconStyle(design.IconLayered)
		v.Navigate(views.Home)
		t.Frame()
		if err = shot("cat-01-home-default"); err != nil {
			return err
		}
		// Open grouped Category Popover (出版图书 + 网络小说)
		if err = click("打开分类"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("cat-02-popover-open"); err != nil {
			return err
		}
		// Select Webnovel channel via popover ("全部网络小说")
		if err = click("全部网络小说"); err != nil {
			return err
		}
		t.Frame()
		// Wait briefly for webnovel real book covers to resolve
		for start := time.Now(); v.CoversLoading() && time.Since(start) < 8*time.Second; {
			time.Sleep(40 * time.Millisecond)
			t.Frame()
		}
		if err = shot("cat-03-webnovel-ranking"); err != nil {
			return err
		}
		// Switch back to all and test 口碑 tab
		if err = click("全部总榜"); err != nil {
			return err
		}
		t.Frame()
		if err = click("口碑"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("cat-04-rating-tab"); err != nil {
			return err
		}
		return nil
	}

	// Home above-the-fold: 48px book spine + Portrait Book Cover Editorial Wrap Hero
	if err = shot("01-mygo-home"); err != nil {
		return err
	}

	// Switch carousel to 《三体》 to verify a real photographic vertical cover in the hero slot
	if err = click("切换到 三体"); err != nil {
		return err
	}
	t.Frame()
	if err = shot("01b-mygo-home-portrait-slide"); err != nil {
		return err
	}
	// Switch back to 《逍遥游》 (slide 1)
	if err = click("封面 1"); err != nil {
		return err
	}
	t.Frame()

	// Scroll editorial feed to capture 3-col reviews, book table, and reading stream
	t.Scroll(ui.Point{X: 560, Y: 440}, 0, 520)
	if err = shot("01c-mygo-home-feed"); err != nil {
		return err
	}
	t.Scroll(ui.Point{X: 560, Y: 440}, 0, -520)
	t.Frame()

	// Collapse left dock via button to verify clean distraction-free layout
	if err = click("收起侧边栏  ⌘B"); err != nil {
		return err
	}
	t.Frame()
	if err = shot("02-mygo-home-clean"); err != nil {
		return err
	}
	if err = click("展开侧边栏  ⌘B"); err != nil {
		return err
	}
	t.Frame()

	// Shelf view (folders + books)
	if err = click("书架"); err != nil {
		return err
	}
	if err = shot("03-mygo-shelf-grid"); err != nil {
		return err
	}

	// Open reader, highlight + add note
	if err = click("首页"); err != nil {
		return err
	}
	if err = click("继续阅读"); err != nil {
		return err
	}
	if v.Reader == nil {
		return errors.New("reader did not open")
	}
	t.Key(0, ui.KeyLeft)
	t.ClickAt(ui.Point{X: 660, Y: 420})
	t.Advance(time.Second)
	if err = click("Aa"); err != nil {
		return err
	}
	if err = click("True Night"); err != nil {
		return err
	}
	if err = shot("04-mygo-reader-dark-hud"); err != nil {
		return err
	}
	t.ClickAt(ui.Point{X: 660, Y: 420})
	t.Advance(time.Second)
	pg, _ := v.Reader.CurrentPage()
	selectText := func(line, n int) error {
		if len(pg.Lines) <= line {
			return errors.New("opening page too short")
		}
		a := pg.Lines[line].Runs
		if len(a) == 0 {
			return errors.New("empty line")
		}
		start, end := a[0], a[min(n-1, len(a)-1)]
		t.Drag(ui.Point{X: float32(start.X + 3), Y: float32(start.Y + 5)}, ui.Point{X: float32(end.X + 3), Y: float32(end.Y + 5)})
		return nil
	}
	if err = selectText(1, 10); err != nil {
		return err
	}
	if err = click("划线"); err != nil {
		return err
	}
	if err = selectText(2, len([]rune("鹏之背，不知其几千里也。怒而飞，其翼若垂天之云。"))); err != nil {
		return err
	}
	if err = click("想法"); err != nil {
		return err
	}
	t.Type("从一尾鱼到一只大鹏，视角也随之展开。")
	if err = click("保存想法"); err != nil {
		return err
	}
	t.Key(0, ui.KeyEscape)

	// Two-pane Command Palette
	t.Key(ui.Cmd, ui.KeyK)
	t.Type("北冥")
	for start := time.Now(); t.HasText("当前分类没有匹配结果") && time.Since(start) < 3*time.Second; {
		time.Sleep(15 * time.Millisecond)
		t.Frame()
	}
	if err = shot("05-mygo-cmdk"); err != nil {
		return err
	}
	t.Key(0, ui.KeyEscape)

	// Notes page ("笔记")
	if err = click("笔记"); err != nil {
		return err
	}
	if err = shot("06-mygo-notes"); err != nil {
		return err
	}

	// Settings page ("设置")
	if err = click("设置"); err != nil {
		return err
	}
	return shot("07-mygo-settings")
}

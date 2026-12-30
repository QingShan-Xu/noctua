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
	if client.Local != nil {
		_ = Seed(client.Local, client.Dir)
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

	if os.Getenv("NOCTUA_HOME_BLOCKS_AUDIT") == "1" {
		v.SetIconStyle(design.IconLayered)
		v.Dark.Set(true)
		v.Navigate(views.Home)
		t.Frame()
		if err = shot("block-01-initial"); err != nil {
			return err
		}
		// 1. Change ONLY Block 1 (Left Book Showcase -> slide 3: 三体)
		if err = click("封面 3"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("block-02-left-changed"); err != nil {
			return err
		}
		// 2. Change ONLY Block 2 (书摘 -> next quote)
		if err = click("下一条书摘"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("block-03-quote-changed"); err != nil {
			return err
		}
		// 3. Change ONLY Block 3 (精选推荐 -> page 2/3)
		if err = click("下一组推荐"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("block-04-featured-paged"); err != nil {
			return err
		}
		// 4. Change ONLY Block 4 (大家在读 -> scroll right)
		if err = click("向右滑动大家在读"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("block-05-reading-scrolled"); err != nil {
			return err
		}
		return nil
	}

	if os.Getenv("NOCTUA_FULL_AUDIT") == "1" {
		v.SetIconStyle(design.IconLayered)
		v.Dark.Set(true)
		v.Navigate(views.Home)
		t.Frame()
		if err = shot("01-home-dark"); err != nil {
			return err
		}
		// Open book detail drawer from Home
		if err = click("详情"); err == nil {
			t.Frame()
			if err = shot("08-detail-drawer-dark"); err != nil {
				return err
			}
			t.Key(0, ui.KeyEscape)
			t.Frame()
		}
		// Store (书库)
		if err = click("书库"); err != nil {
			return err
		}
		t.Frame()
		for start := time.Now(); v.CoversLoading() && time.Since(start) < 6*time.Second; {
			time.Sleep(40 * time.Millisecond)
			t.Frame()
		}
		if err = shot("02-store-dark"); err != nil {
			return err
		}
		// Shelf (书架)
		if err = click("书架"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("03-shelf-dark"); err != nil {
			return err
		}
		// Create a real highlight + note so Notes (笔记) renders populated content, and capture Reader HUD too
		if err = click("首页"); err == nil {
			if err = click("继续阅读"); err == nil && v.Reader != nil {
				t.Key(0, ui.KeyLeft)
				t.ClickAt(ui.Point{X: 660, Y: 420})
				t.Advance(time.Second)
				_ = click("Aa")
				_ = click("True Night")
				_ = shot("10-reader-dark-hud")
				t.ClickAt(ui.Point{X: 660, Y: 420})
				t.Advance(time.Second)
				pg, _ := v.Reader.CurrentPage()
				if len(pg.Lines) > 2 && len(pg.Lines[1].Runs) > 4 {
					runs := pg.Lines[1].Runs
					s0, s1 := runs[0], runs[min(9, len(runs)-1)]
					t.Drag(ui.Point{X: float32(s0.X + 3), Y: float32(s0.Y + 5)}, ui.Point{X: float32(s1.X + 3), Y: float32(s1.Y + 5)})
					_ = click("划线")
				}
				if len(pg.Lines) > 2 && len(pg.Lines[2].Runs) > 6 {
					runs := pg.Lines[2].Runs
					s0, s1 := runs[0], runs[min(18, len(runs)-1)]
					t.Drag(ui.Point{X: float32(s0.X + 3), Y: float32(s0.Y + 5)}, ui.Point{X: float32(s1.X + 3), Y: float32(s1.Y + 5)})
					if click("想法") == nil {
						t.Type("从一尾鱼到一只大鹏，视角也随之展开。")
						_ = click("保存想法")
					}
				}
				t.Key(0, ui.KeyEscape)
				t.Frame()
			}
		}
		// Notes (笔记)
		if err = click("笔记"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("04-notes-dark"); err != nil {
			return err
		}
		// Settings (设置: 书源与净化 + 外观与阅读)
		if err = click("设置"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("05-settings-sources-dark"); err != nil {
			return err
		}
		if err = click("外观与阅读"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("06-settings-appearance-dark"); err != nil {
			return err
		}
		// Light mode check on Settings
		v.Dark.Set(false)
		t.Frame()
		if err = shot("09-settings-light"); err != nil {
			return err
		}
		v.Dark.Set(true)
		t.Frame()
		// Command Palette (⌘K)
		t.Key(ui.Cmd, ui.KeyK)
		t.Type("北冥")
		for start := time.Now(); t.HasText("当前分类没有匹配结果") && time.Since(start) < 3*time.Second; {
			time.Sleep(15 * time.Millisecond)
			t.Frame()
		}
		if err = shot("07-cmdk-dark"); err != nil {
			return err
		}
		t.Key(0, ui.KeyEscape)
		return nil
	}

	if os.Getenv("NOCTUA_FINAL_PREVIEW") == "1" {
		v.SetIconStyle(design.IconLayered)
		v.Dark.Set(true)
		v.Navigate(views.Home)
		t.Frame()
		if err = shot("01-home-onescreen-dark"); err != nil {
			return err
		}
		if err = click("封面 3"); err == nil {
			t.Frame()
			if err = shot("02-home-santi-dark"); err != nil {
				return err
			}
		}
		// Test horizontal scroll on 大家在读 + next page on 精选推荐
		_ = click("下一组推荐")
		_ = click("向右滑动大家在读")
		t.Frame()
		if err = shot("03-home-scrolled-dark"); err != nil {
			return err
		}
		// Navigate to 书库 (Store: left categories & books + right Ranking)
		if err = click("书库"); err != nil {
			return err
		}
		t.Frame()
		for start := time.Now(); v.CoversLoading() && time.Since(start) < 6*time.Second; {
			time.Sleep(40 * time.Millisecond)
			t.Frame()
		}
		if err = shot("04-store-dark"); err != nil {
			return err
		}
		v.Dark.Set(false)
		t.Frame()
		if err = shot("05-store-light"); err != nil {
			return err
		}
		if err = click("首页"); err != nil {
			return err
		}
		t.Frame()
		if err = shot("06-home-onescreen-light"); err != nil {
			return err
		}
		return nil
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

	// Hide right ranking rail via ⌘B button to verify distraction-free book gallery mode
	if err = click("隐藏排行榜  ⌘B"); err != nil {
		return err
	}
	t.Frame()
	if err = shot("02-mygo-home-clean"); err != nil {
		return err
	}
	if err = click("显示排行榜  ⌘B"); err != nil {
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

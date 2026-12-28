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
	"github.com/heartleo/zlib/apps/client/views"
)

// Capture exercises the actual controls and rasterizes the retained scenes.
// The entry point always supplies a disposable library for this walkthrough.
func Capture(client *data.Client, dir string) error {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	v, err := views.New(client, views.Now)
	if err != nil {
		return err
	}
	t := ui.NewTester(v.Build, 1200, 820)
	defer t.Close()
	defer v.Close()
	t.SetScale(2)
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
	if err = click("开始阅读"); err != nil {
		return err
	}
	t.Key(0, ui.KeyRight)
	t.Advance(time.Second)
	t.Key(0, ui.KeyEscape)
	if err = shot("01-client-reading-now"); err != nil {
		return err
	}
	if err = click("书库"); err != nil {
		return err
	}
	if err = shot("02-client-library"); err != nil {
		return err
	}
	if err = click("正在读"); err != nil {
		return err
	}
	if err = click("继续阅读"); err != nil {
		return err
	}
	if v.Reader == nil {
		return errors.New("reader did not open")
	}
	t.Key(0, ui.KeyLeft)
	if err = shot("03-client-reader-pure-paper"); err != nil {
		return err
	}
	t.ClickAt(ui.Point{X: 600, Y: 410})
	t.Advance(time.Second)
	if err = click("Aa"); err != nil {
		return err
	}
	if err = click("True Night"); err != nil {
		return err
	}
	if err = shot("04-client-reader-true-night-hud"); err != nil {
		return err
	}
	t.ClickAt(ui.Point{X: 600, Y: 410})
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
	t.Key(ui.Cmd, ui.KeyK)
	t.Type("北冥")
	for start := time.Now(); !t.HasText("正文") && time.Since(start) < 3*time.Second; {
		time.Sleep(15 * time.Millisecond)
		t.Frame()
	}
	if !t.HasExactText("正文") || !t.HasExactText("书籍") {
		return errors.New("missing search results")
	}
	if err = shot("05-client-cmdk"); err != nil {
		return err
	}
	t.Key(0, ui.KeyEscape)
	if err = click("思绪"); err != nil {
		return err
	}
	if err = shot("06-client-thoughts"); err != nil {
		return err
	}
	if err = click("工作台"); err != nil {
		return err
	}
	return shot("07-client-studio")
}

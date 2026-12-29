// Package app owns window lifetime, navigation and service invalidations.
package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/data"
	"github.com/heartleo/zlib/apps/client/views"
	"github.com/heartleo/zlib/core/service"
)

func Connect(dir, remote string) (*data.Client, error) {
	if remote != "" {
		return data.Remote(remote, os.Getenv("NOCTUA_SERVER_TOKEN"))
	}
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			return nil, err
		}
		dir = filepath.Join(base, "Noctua")
	}
	a, err := service.Open(service.Config{DataDir: dir, ExternalSearch: os.Getenv("NOCTUA_EXTERNAL_SEARCH") == "1"})
	if err != nil {
		return nil, err
	}
	if err = Seed(a, dir); err != nil {
		a.Close()
		return nil, err
	}
	if err = EnsureBundledPlugins(a, dir); err != nil {
		a.Close()
		return nil, err
	}
	return &data.Client{Local: a, Dir: dir}, nil
}

func menu(v *views.View) *mygo.Menu {
	item := func(name, key string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: name, Accelerator: key, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			item("导入图书…", "CmdOrCtrl+O", v.Pick),
			item("搜索与命令", "CmdOrCtrl+K", v.Commands),
			item("设置", "CmdOrCtrl+,", func() { v.Navigate(views.Settings) }),
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			item("展开或收起侧边栏", "CmdOrCtrl+B", v.ToggleSidebar),
			item("切换深色/浅色外观", "CmdOrCtrl+Shift+D", v.ToggleTheme),
		}},
		{Label: "前往", Submenu: []*mygo.MenuItem{
			item("首页", "CmdOrCtrl+1", func() { v.Navigate(views.Home) }),
			item("书架", "CmdOrCtrl+2", func() { v.Navigate(views.Shelf) }),
			item("笔记", "CmdOrCtrl+3", func() { v.Navigate(views.Notes) }),
			item("设置", "CmdOrCtrl+4", func() { v.Navigate(views.Settings) }),
		}},
		{Role: mygo.RoleWindowMenu},
	})
}

func bind(v *views.View) {
	ctx, cancel := context.WithCancel(context.Background())
	var pending atomic.Bool
	post := v.Context.Post
	var wg sync.WaitGroup
	wg.Go(func() {
		v.Client.Listen(ctx, func() {
			if !pending.Swap(true) {
				post(func() {
					pending.Store(false)
					if ctx.Err() == nil {
						v.Refresh()
					}
				})
			}
		})
	})
	off := mygo.Theme.OnUpdated(func() {
		if !v.ThemeLocked {
			v.Dark.Set(mygo.Theme.IsDark())
		}
	})
	ui.OnCleanup(func() { off(); cancel(); wg.Wait(); v.Close() })
}

func Run(c *data.Client) error {
	mobile := runtime.GOOS == "ios" || runtime.GOOS == "android"
	var startup error
	mygo.App.SetName("Noctua")
	mygo.App.WhenReady(func() {
		var tabs []mygo.TabItem
		for i, name := range views.Spaces {
			v, e := views.New(c, i)
			if e != nil {
				startup = e
				mygo.App.Quit()
				return
			}
			if mobile {
				v.Router = ui.NewRouter("/")
				v.Router.SystemStack = true
			}
			if os.Getenv("NOCTUA_LIGHT") == "1" {
				v.ThemeLocked = true
				v.Dark.Set(false)
			} else if os.Getenv("NOCTUA_DARK") == "1" {
				v.ThemeLocked = true
				v.Dark.Set(true)
			} else {
				v.Dark.Set(mygo.Theme.IsDark())
			}
			opts := mygo.WindowOptions{
				Title:     "Noctua",
				Width:     1320,
				Height:    840,
				MinWidth:  780,
				MinHeight: 540,
				Hidden:    mobile,
				Content:   ui.View(func() { v.Build(); bind(v) }),
			}
			if !mobile {
				opts.TitleBarStyle = mygo.TitleBarHiddenInset
				opts.TitleBarHeight = 52
				if runtime.GOOS == "darwin" {
					opts.TrafficLightPosition = &mygo.Point{X: 13, Y: 18}
				}
			}
			v.Window = mygo.NewWindow(opts)
			if !mobile {
				v.Window.OnFileDrop(func(e *mygo.FileDropEvent) { v.Import(e.Paths) })
				m := menu(v)
				if runtime.GOOS == "darwin" {
					mygo.App.SetMenu(m)
				} else {
					v.Window.SetMenu(m)
				}
				return
			}
			tabs = append(tabs, mygo.TabItem{
				Title:  name,
				Symbol: []string{"house", "books.vertical", "note.text", "gearshape"}[i],
				Icon:   views.TabIcon(i),
				Window: v.Window,
			})
		}
		if _, startup = mygo.NewTabs(tabs...); startup != nil {
			mygo.App.Quit()
		}
	})
	if err := mygo.App.Run(); err != nil {
		return err
	}
	return startup
}

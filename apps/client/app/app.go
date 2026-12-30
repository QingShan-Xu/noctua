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
	"github.com/heartleo/zlib/core/model"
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
			{Role: mygo.RoleClose},
			{Role: mygo.RoleQuit},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: "视图", Submenu: []*mygo.MenuItem{
			item("显示或隐藏排行榜", "CmdOrCtrl+B", v.ToggleSidebar),
			item("切换深色/浅色外观", "CmdOrCtrl+Shift+D", v.ToggleTheme),
		}},
		{Label: "前往", Submenu: []*mygo.MenuItem{
			item("首页", "CmdOrCtrl+1", func() { v.Navigate(views.Home) }),
			item("书库", "CmdOrCtrl+2", func() { v.Navigate(views.Store) }),
			item("书架", "CmdOrCtrl+3", func() { v.Navigate(views.Shelf) }),
			item("笔记", "CmdOrCtrl+4", func() { v.Navigate(views.Notes) }),
			item("设置", "CmdOrCtrl+5", func() { v.Navigate(views.Settings) }),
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
			} else {
				v.ThemeLocked = true
				v.Dark.Set(true)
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
					opts.TrafficLightPosition = &mygo.Point{X: 18, Y: 18}
				}
			}
			v.Window = mygo.NewWindow(opts)
			if !mobile {
				var (
					rwMu          sync.Mutex
					readerWindows = map[string]*views.View{}
				)
				syncMain := func() {
					if v.Context != nil {
						v.Context.Post(v.Refresh)
					}
				}
				var openReaderWindow func(b model.Book, loc *model.Locator)
				openReaderWindow = func(b model.Book, loc *model.Locator) {
					rwMu.Lock()
					existing := readerWindows[b.ID]
					openCount := len(readerWindows)
					rwMu.Unlock()
					if existing != nil && existing.Window != nil && !existing.Window.IsDestroyed() {
						existing.Window.Show()
						existing.Window.Focus()
						if loc != nil && existing.Context != nil {
							target := *loc
							existing.Context.Post(func() { existing.JumpTo(target) })
						}
						return
					}

					rv, err := views.New(c, views.Home)
					if err != nil {
						return
					}
					bookCopy := b
					var locCopy *model.Locator
					if loc != nil {
						l := *loc
						locCopy = &l
					}
					rv.ReaderOnly = true
					rv.InitialBook = &bookCopy
					rv.InitialLoc = locCopy
					rv.IconStyle = v.IconStyle
					rv.ThemeLocked = v.ThemeLocked
					rv.Dark.Set(v.Dark.Peek())
					rv.AI = v.AI
					rv.SetPreferences(v.Preferences())
					rv.OpenBookWindow = openReaderWindow
					rv.OnBookSync = syncMain
					rv.OnPrefsChanged = func(p model.ReaderPreferences) {
						if v.Context != nil {
							v.Context.Post(func() { v.SetPreferences(p) })
						}
					}

					title := b.Title
					if title == "" {
						title = "Noctua 阅读器"
					}
					rOpts := mygo.WindowOptions{
						Title:     title,
						Width:     1040,
						Height:    780,
						MinWidth:  540,
						MinHeight: 480,
						Content:   ui.View(func() { rv.Build(); bind(rv) }),
					}
					rOpts.TitleBarStyle = mygo.TitleBarHiddenInset
					rOpts.TitleBarHeight = 44
					if runtime.GOOS == "darwin" {
						rOpts.TrafficLightPosition = &mygo.Point{X: 16, Y: 14}
					}
					if v.Window != nil && !v.Window.IsDestroyed() {
						mx, my := v.Window.Position()
						offset := (openCount % 6) * 28
						rOpts.X = mx + 72 + offset
						rOpts.Y = my + 44 + offset
					}

					rw := mygo.NewWindow(rOpts)
					rv.Window = rw
					rwMu.Lock()
					readerWindows[b.ID] = rv
					rwMu.Unlock()
					rw.OnClosed(func() {
						rwMu.Lock()
						if readerWindows[b.ID] == rv {
							delete(readerWindows, b.ID)
						}
						rwMu.Unlock()
						syncMain()
					})
					rw.Show()
					rw.Focus()
				}
				v.OpenBookWindow = openReaderWindow
				v.Window.OnClosed(func() {
					rwMu.Lock()
					open := make([]*views.View, 0, len(readerWindows))
					for _, rv := range readerWindows {
						open = append(open, rv)
					}
					rwMu.Unlock()
					for _, rv := range open {
						if rv.Window != nil && !rv.Window.IsDestroyed() {
							rv.Window.Close()
						}
					}
				})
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
				Symbol: []string{"house", "book", "books.vertical", "note.text", "gearshape"}[i],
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

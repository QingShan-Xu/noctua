// Package views builds the retained MyGo tree. Each window owns its UI state.
package views

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/heartleo/zlib/apps/client/canvas"
	"github.com/heartleo/zlib/apps/client/data"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/source"
)

const (
	Home = iota
	Store
	Shelf
	Notes
	Settings
)

// Compatibility aliases for callers using older space names.
const (
	Now      = Home
	Library  = Shelf
	Thoughts = Notes
)

var Spaces = []string{"首页", "书库", "书架", "笔记", "设置"}
var spaceIcons = []string{"home", "book-open", "library", "notebook-text", "settings"}

type View struct {
	Client      *data.Client
	Window      *mygo.Window
	Router      *ui.Router
	Space          int
	Dark           *ui.Signal[bool]
	ThemeLocked    bool
	IconStyle      design.IconStyle
	ReaderOnly     bool
	InitialBook    *model.Book
	InitialLoc     *model.Locator
	OpenBookWindow func(b model.Book, loc *model.Locator)
	OnBookSync     func()
	OnPrefsChanged func(p model.ReaderPreferences)
	Context        *ui.Context
	Cancel      context.CancelFunc
	ctx         context.Context
	jobs        sync.WaitGroup
	hud         *ui.Animated
	dirty       *ui.Signal[int]
	data.Snapshot
	w, h, contentW                float32
	narrow                        bool
	sidebarCollapsed              bool
	pad                           float32
	pal                           design.Palette
	covers                        map[string]*ui.Signal[*ui.Bitmap]
	coverOrder                    []string
	coverSlots                    chan struct{}
	loadSeq, openSeq              int
	filter, query, text           *ui.Signal[string]
	heroIndex                     int
	quoteIndex                    int
	heroSig                       *ui.Signal[int]
	quoteSig                      *ui.Signal[int]
	featuredSig                   *ui.Signal[int]
	heroAmbAnim                   *ui.AnimatedColor
	heroAccAnim                   *ui.AnimatedColor
	detailSig                     *ui.Signal[string]
	magDetailSig                  *ui.Signal[string]
	catPickerSig                  *ui.Signal[bool]
	cmdSig                        *ui.Signal[bool]
	themeDarkSig                  *ui.Signal[bool]
	homeChannel                   string // "", "publish", "webnovel"
	homeCategory                  string
	categoryPickerOpen            bool
	homeTheme                     string
	homeSource                    string
	featuredPage                  int
	readingScroll                 *ui.ScrollState
	rankTab                       int // 0: 热门, 1: 推荐, 2: 新书, 3: 口碑
	zlibPage                      int
	folderID                      string
	shelfStatus                   string
	shelfListMode                 bool
	creatingFolder                bool
	bookFilter, color             string
	detail                        *model.Book
	sendTarget                    *model.Book
	magDetail                     *magBook
	magSearchHits                 []model.SourceBook
	magSearching                  bool
	magRoutes                     *model.BookRoutesResult
	magRoutesKey                  string
	magRoutesLoading              bool
	command                       bool
	cmdScope                      string
	settingsTab                   int
	zlibLoginTab                  int
	zlibLoaded                    bool
	zlibLoading                   bool
	zlibLoggedIn                  bool
	zlibDomain                    string
	zlibUserID                    string
	zlibEmail                     string
	zlibStatusErr                 string
	zlibRec                       []model.SourceBook
	zlibPop                       []model.SourceBook
	zlibCatBooks                  []model.SourceBook
	zlibCatKey                    string
	zlibAcquiring                 string
	homeSources                   []model.HomeSourceInfo
	activeSourceID                string
	activeNativeCat               string
	rankSourceID                  string
	rankChartID                   string
	rankChartBooks                []model.SourceBook
	rankUnifiedBooks              []model.MergedBook
	rankChartKey                  string
	homeAgg                       source.AggregateResult
	homeAggKey                    string
	sourceFeedBooks               []model.SourceBook
	sourceFeedKey                 string
	cmdMergedHits                 []model.MergedBook
	remoteCovers                  map[string]*ui.Signal[*ui.Bitmap]
	remoteOrder                   []string
	coversActive                  atomic.Int32
	iconMotions                   map[string]*iconMotion
	pluginAuth                    map[string]*pluginAuthUIState
	fields                        map[string]*ui.Signal[string]
	Preview                       string
	AI                            *assist.ChatClient
	server                        *catalog
	Book                          model.Book
	Reader                        *canvas.Reader
	preferences                   model.ReaderPreferences
	panel                         string
	started                       time.Time
	cancelSave                    func()
	audio                         *audio
	answer                        assist.Answer
	searchCancel                  context.CancelFunc
	searchSeq                     int
	results                       *ui.Signal[int]
	hits                          []model.OmniSearchHit
	cursor                        int
}

func New(c *data.Client, space int) (*View, error) {
	ctx, cancel := context.WithCancel(context.Background())
	v := &View{
		Client: c, ctx: ctx, Cancel: cancel, Space: space,
		IconStyle:     parseIconStyle(os.Getenv("NOCTUA_ICONS")),
		ThemeLocked:   true,
		dirty:         ui.NewSignal(0), Dark: ui.NewSignal(true),
		heroSig:       ui.NewSignal(0), quoteSig: ui.NewSignal(0), featuredSig: ui.NewSignal(0),
		detailSig:     ui.NewSignal(""), magDetailSig: ui.NewSignal(""),
		catPickerSig:  ui.NewSignal(false), cmdSig: ui.NewSignal(false),
		themeDarkSig:  ui.NewSignal(true),
		filter:        ui.NewSignal(""), query: ui.NewSignal(""), text: ui.NewSignal(""),
		readingScroll: ui.NewScrollState(),
		fields:       map[string]*ui.Signal[string]{},
		pluginAuth:   map[string]*pluginAuthUIState{},
		covers:       map[string]*ui.Signal[*ui.Bitmap]{},
		remoteCovers: map[string]*ui.Signal[*ui.Bitmap]{},
		coverSlots:   make(chan struct{}, 6),
		zlibDomain:   "https://z-lib.gd",
		preferences:  reader.Preset(model.PresetClassicSerif),
	}
	v.preferences.FontSize = 21
	snapshot, err := c.Load(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	v.Snapshot = snapshot
	return v, nil
}

func (v *View) Close() {
	for _, st := range v.pluginAuth {
		if st != nil && st.pollCancel != nil {
			st.pollCancel()
			st.pollCancel = nil
		}
	}
	if v.Reader != nil {
		v.finish()
	}
	if v.server != nil {
		v.server.close()
	}
	v.Cancel()
	v.jobs.Wait()
}

func (v *View) syncOverlaySignals() {
	if v.detailSig != nil {
		id := ""
		if v.detail != nil {
			id = v.detail.ID
		}
		if v.detailSig.Peek() != id {
			v.detailSig.Set(id)
		}
	}
	if v.magDetailSig != nil {
		key := ""
		if v.magDetail != nil {
			key = v.magDetail.Key
			if key == "" {
				key = v.magDetail.Title
			}
		}
		if v.magDetailSig.Peek() != key {
			v.magDetailSig.Set(key)
		}
	}
	if v.catPickerSig != nil {
		open := v.categoryPickerOpen && v.Space == Store && v.Reader == nil
		if v.catPickerSig.Peek() != open {
			v.catPickerSig.Set(open)
		}
	}
	if v.cmdSig != nil {
		if v.cmdSig.Peek() != v.command {
			v.cmdSig.Set(v.command)
		}
	}
	if v.themeDarkSig != nil {
		dark := v.Dark != nil && v.Dark.Peek()
		if v.Reader != nil || v.ReaderOnly {
			dark = design.Paper(v.preferences.Surface).Dark
		}
		if v.themeDarkSig.Peek() != dark {
			v.themeDarkSig.Set(dark)
		}
	}
}

func (v *View) changed() {
	v.syncOverlaySignals()
	if v.dirty != nil {
		v.dirty.Set(v.dirty.Peek() + 1)
	}
}

func (v *View) Refresh() {
	v.loadSeq++
	seq := v.loadSeq
	var snap data.Snapshot
	load := func(ctx context.Context) error {
		var err error
		snap, err = v.Client.Load(ctx)
		return err
	}
	show := func() {
		if seq != v.loadSeq {
			return
		}
		v.Snapshot = snap
		v.updateNotes()
		v.changed()
		v.loadHomeSources()
	}
	if v.Client.Local == nil {
		v.work(load, show)
		return
	}
	if !v.fail(load(v.ctx)) {
		show()
	}
}

func (v *View) fail(err error) bool {
	if err == nil {
		return false
	}
	if v.Context != nil {
		v.Context.Toast(err.Error())
	}
	return true
}

// All view state stays on the UI thread. Blocking work captures its inputs
// before launch, and only publishes the result while the view is alive.
func (v *View) work(job func(context.Context) error, done func()) {
	post := v.Context.Post
	v.jobs.Go(func() {
		err := job(v.ctx)
		if v.ctx.Err() != nil {
			return
		}
		post(func() {
			if v.ctx.Err() == nil && !v.fail(err) && done != nil {
				done()
			}
		})
	})
}

func (v *View) Preferences() model.ReaderPreferences { return v.preferences }

func (v *View) SetPreferences(p model.ReaderPreferences) {
	v.preferences = p
	v.changed()
}

func (v *View) JumpTo(loc model.Locator) {
	if v.Reader == nil {
		return
	}
	v.Reader.Jump(loc)
	v.panel = ""
	v.changed()
}

func (v *View) Build() {
	v.Context = ui.Current()
	v.hud = ui.NewAnimated(0, ui.Animation{Duration: 170 * time.Millisecond})
	ui.Shortcut(ui.Cmd, ui.KeyK, v.Commands)
	if !v.ReaderOnly {
		ui.Shortcut(ui.Cmd, ui.KeyO, v.Pick)
		ui.Shortcut(ui.Cmd, ui.KeyB, v.ToggleSidebar)
	}
	ui.Shortcut(0, ui.KeyEscape, v.Back)
	ui.Shortcut(0, ui.KeyLeft, func() { v.arrow(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { v.arrow(1) })
	if !v.ReaderOnly {
		v.loadZLibraryStatus()
		v.loadHomeSources()
	} else if v.InitialBook != nil {
		b := *v.InitialBook
		loc := v.InitialLoc
		v.InitialBook = nil
		v.InitialLoc = nil
		v.Book = b
		if v.w <= 0 {
			v.w = 1040
		}
		if v.h <= 0 {
			v.h = 780
		}
		v.openInline(b, loc)
	}
	if v.Router != nil {
		v.Router.View(func(r *ui.Route) {
			if r.Match("/read") {
				r.HideTabs(true)
				r.KeepAlive(false)
			}
			v.mountRoot(r)
		}).Style(fill)
		ui.Watch(v.Router.Path, func(path, prev string) {
			if path == "/" && prev == "/read" && v.Reader != nil {
				v.finish()
				v.Refresh()
			}
		})
	} else {
		v.mountRoot(nil)
	}
}

func (v *View) syncLayoutAndPal() {
	size := v.Context.Size().Get()
	v.w, v.h = size.Width, size.Height
	v.contentW = max(320, v.w)
	v.narrow = v.contentW < 760
	v.pad = max(20, min(32, v.contentW*.032))
	v.pal = design.Light
	if v.Dark.Get() {
		v.pal = design.Dark
	}
	if v.Reader != nil || v.ReaderOnly {
		v.pal = design.Paper(v.preferences.Surface)
	}
}

// mountRoot keeps a persistent themed container so overlays (detail sheets,
// ⌘K command palette, category popover) get true native GPU Enter/Exit transitions
// instead of being recreated from scratch on every state update.
func (v *View) mountRoot(route *ui.Route) {
	themeFor := func() *ui.Theme {
		dark := v.Dark.Get()
		if v.themeDarkSig != nil {
			_ = v.themeDarkSig.Get()
		}
		if v.Reader != nil || v.ReaderOnly {
			dark = design.Paper(v.preferences.Surface).Dark
		}
		if dark {
			return ui.DarkTheme()
		}
		return ui.LightTheme()
	}

	ui.Themed(themeFor).Style(fill, s.Direction(s.Vertical), s.Overflow(s.Clip)).OnFileDrop(v.Import).Children(func() {
		ui.Dynamic(func() {
			if route != nil && !route.Active() {
				return
			}
			v.renderMain()
		})
		ui.Dynamic(func() {
			if route != nil && !route.Active() {
				return
			}
			if v.detailSig.Get() == "" || v.detail == nil {
				return
			}
			v.syncLayoutAndPal()
			v.details(*v.detail)
		})
		ui.Dynamic(func() {
			if route != nil && !route.Active() {
				return
			}
			if v.magDetailSig.Get() == "" || v.magDetail == nil {
				return
			}
			v.syncLayoutAndPal()
			v.magDetails(*v.magDetail)
		})
		ui.Dynamic(func() {
			if route != nil && !route.Active() {
				return
			}
			if !v.catPickerSig.Get() {
				return
			}
			v.syncLayoutAndPal()
			v.homeCategoryPopover()
		})
		ui.Dynamic(func() {
			if route != nil && !route.Active() {
				return
			}
			if !v.cmdSig.Get() {
				return
			}
			v.syncLayoutAndPal()
			v.cmdk()
		})
	})
}

func (v *View) ToggleSidebar() {
	v.sidebarCollapsed = !v.sidebarCollapsed
	v.changed()
}

func parseIconStyle(raw string) design.IconStyle {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "outline":
		return design.IconOutline
	case "line-duo", "lineduo":
		return design.IconLineDuo
	case "solid-tint", "solidtint":
		return design.IconSolidTint
	case "duotone":
		return design.IconDuotone
	case "layered":
		return design.IconLayered
	default:
		return design.IconLayered
	}
}

func (v *View) SetIconStyle(st design.IconStyle) {
	v.IconStyle = st
	v.changed()
}

func (v *View) ToggleTheme() {
	v.ThemeLocked = true
	v.Dark.Set(!v.Dark.Peek())
	v.changed()
}

func (v *View) renderMain() {
	v.dirty.Get()
	v.syncLayoutAndPal()
	ui.Column().Style(fill, s.Background(v.pal.Base), s.Overflow(s.Clip)).Children(func() {
		if v.Reader != nil {
			v.reading()
		} else if v.ReaderOnly {
			ui.Column().Style(wide, grow, middle, s.Justify(s.Center), s.Gap(10), s.Background(v.pal.Base)).Children(func() {
				title := "正在打开图书…"
				if v.Book.Title != "" {
					title = "正在打开《" + v.Book.Title + "》…"
				}
				txt(title, 16, v.pal.Muted).Style(s.Font(design.Serif))
			})
		} else {
			if v.Router == nil {
				v.topNavBar()
			}
			ui.Column().Style(
				wide, grow, s.MinHeight(0),
				s.Background(v.pal.Base), s.Overflow(s.Clip),
			).Children(func() {
				switch v.Space {
				case Home:
					v.home()
				case Store:
					v.store()
				case Shelf:
					v.shelf()
				case Notes:
					v.notes()
				case Settings:
					v.settings()
				}
			})
		}
	})
}

func (v *View) Navigate(space int) {
	v.openSeq++
	if v.Reader != nil {
		v.finish()
		v.Refresh()
	}
	v.Space = space
	v.detail = nil
	v.magDetail = nil
	v.categoryPickerOpen = false
	v.command = false
	v.creatingFolder = false
	if space != Shelf {
		v.folderID = ""
	}
	v.changed()
}

func (v *View) OpenSettings(tab int) {
	v.settingsTab = tab
	v.Navigate(Settings)
}

// Studio keeps compatibility with older callers that open Settings directly.
func (v *View) Studio() { v.OpenSettings(0) }

func (v *View) Back() {
	switch {
	case v.command:
		v.command = false
	case v.categoryPickerOpen:
		v.categoryPickerOpen = false
	case v.magDetail != nil:
		v.magDetail = nil
	case v.detail != nil:
		v.detail = nil
	case v.creatingFolder:
		v.creatingFolder = false
	case v.panel != "":
		v.panel = ""
	case v.Reader != nil:
		if v.Reader.Selection.End > 0 {
			v.Reader.Clear()
		} else if v.Reader.HUDVisible() {
			v.Reader.ToggleHUD()
			v.overlay()
			return
		} else if v.ReaderOnly {
			if v.Window != nil {
				v.Window.Close()
				return
			}
			v.finish()
		} else if v.Router != nil {
			v.Router.Back()
			return
		} else {
			v.finish()
			v.Refresh()
		}
	case v.Space == Shelf && v.folderID != "":
		v.folderID = ""
	}
	v.changed()
}

func (v *View) arrow(d int) {
	if v.Reader == nil || v.panel != "" || v.command {
		return
	}
	if v.preferences.PageMode == model.PageModeVertical {
		d = -d
	}
	v.turn(d)
}

func (v *View) find(id string) (model.Book, bool) {
	for _, b := range v.Books {
		if b.ID == id {
			return b, true
		}
	}
	return model.Book{}, false
}

func (v *View) findCollection(id string) (model.Collection, bool) {
	for _, c := range v.Collections {
		if c.ID == id {
			return c, true
		}
	}
	return model.Collection{}, false
}

// topNavBar renders the unified 52px macOS titlebar navigation strip:
//   - Left: macOS native traffic-light safe inset + 4 animated Kubai space tabs (首页 / 书架 / 笔记 / 设置).
//   - Center: Draggable window titlebar area.
//   - Right: Global ⌘K search bar + quiet ranking rail toggle & Z-Library status dot.
func (v *View) topNavBar() {
	p := v.pal
	bar := v.Context.TitleBar().Get()
	barH := max(bar.Height, float32(52))
	leftPad := float32(20)
	if bar.Left > 0 {
		leftPad = max(float32(84), bar.Left+12)
	}
	rightPad := max(float32(20), bar.Right+14)

	ui.Column().Style(wide, s.NoShrink(true), s.Background(p.Base)).Children(func() {
		ui.Row().DragWindow().Style(
			wide, s.Height(barH), s.NoShrink(true), middle,
			s.Padding(0, rightPad, 0, leftPad),
			s.Gap(10),
		).Children(func() {
			// Subtle vertical divider separating macOS traffic lights from app navigation
			if bar.Left > 0 {
				ui.Box().Style(s.Width(1), s.Height(16), s.Background(p.Line), s.NoShrink(true))
			}

			// Primary space tabs: 首页 / 书库 / 书架 / 笔记 / 设置 with shared-element gliding pill
			ui.Row().Style(middle, s.Gap(4)).Children(func() {
				activeBg := p.Layer
				if p.Dark {
					activeBg = p.Elevated
				}
				hoverBg := p.Layer
				if p.Dark {
					hoverBg = p.Elevated.Alpha(.65)
				}
				for i, label := range Spaces {
					idx := i
					active := v.Space == idx
					fg := p.Muted
					w := s.Regular
					icColor := p.Subtle
					if active {
						fg = p.Ink
						w = s.Semibold
						icColor = p.AccentInk
					}
					icSize := float32(16)
					if v.IconStyle == design.IconLayered {
						icSize = 18
					}
					el := action(label, func() { v.Navigate(idx) }).Style(
						s.Height(32), s.PaddingX(11), s.Radius(9), middle, s.Gap(6),
						s.Background(s.Transparent),
					)
					if !active {
						el = el.Style(s.Hover(s.Background(hoverBg)))
					}
					el.Children(func() {
						if active {
							ui.Box().IgnoreInput(true).Style(
								s.Position(s.Absolute), s.Insets(0), s.Radius(9),
								s.Background(activeBg),
								ui.Animate(&ui.Transition{Animation: glideSpring, Match: navPillMatch{}}),
							)
						}
						v.icon(spaceIcons[idx], icSize, icColor)
						txt(label, 13, fg).Style(s.FontWeight(w))
					})
				}
			})

			ui.Spacer()

			// Global ⌘K search accessible from every space
			searchW := min(float32(264), max(float32(176), v.w*.21))
			searchHint := "搜索书名、正文、笔记"
			if v.multiSourceActive() {
				searchHint = "搜索书名、正文、全部书源"
			} else if _, hasZlib := v.zlibraryPlugin(); hasZlib {
				searchHint = "搜索书名、正文、Z-Library"
			} else if v.enabledExternalSourceCount() > 0 {
				searchHint = "搜索书名、正文、外部书源"
			}
			searchBg := p.Layer.Alpha(.72)
			if p.Dark {
				searchBg = p.Layer
			}
			action("全局搜索", v.Commands).Style(
				s.Width(searchW), s.Height(30), s.Radius(8), s.PaddingX(10), s.Gap(7), middle,
				s.Background(searchBg), s.BorderWidth(1), s.BorderColor(p.Line),
				s.Hover(s.Background(p.Elevated.Alpha(.7)), s.BorderColor(p.LineStrong)),
			).Children(func() {
				v.icon("search", 13, p.Subtle)
				txt(searchHint, 11.5, p.Subtle).Style(grow)
				txt("⌘K", 10.5, p.Subtle).Style(s.Font(design.Roman), s.FontWeight(s.Medium))
			})

			// Subtle right ranking panel toggle in Store (⌘B)
			if v.Space == Store && !v.narrow {
				tip := "隐藏排行榜  ⌘B"
				if v.sidebarCollapsed {
					tip = "显示排行榜  ⌘B"
				}
				v.iconButton(tip, "panel-right", v.ToggleSidebar)
			}
		})
		line(p)
	})
}

func (v *View) backdrop(close func()) {
	ui.Box().Style(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(s.RGBA(0, 0, 0, .48)),
		s.Enter(s.Opacity(0)),
		s.Exit(s.Opacity(0)),
		backdropTr,
	).OnClick(close)
}

func (v *View) modalBackdrop(close func()) {
	ui.Box().Style(
		s.Position(s.Absolute), s.Insets(0),
		s.Background(s.RGBA(0, 0, 0, .48)),
		s.Enter(s.Opacity(0)),
		modalBackdropTr,
	).OnClick(close)
}

func (v *View) heading(name string, sub string) {
	ui.Column().Style(s.Gap(3)).Children(func() {
		txt(name, 22, v.pal.Ink).Style(s.FontWeight(s.Semibold))
		if sub != "" {
			txt(sub, 12.5, v.pal.Muted)
		}
	})
}

func by(b model.Book) string { return strings.Join(b.Authors, " · ") }

func percent(b model.Book) float64 {
	if b.Progress != nil {
		return b.Progress.Percent
	}
	return 0
}

func progress(b model.Book) string {
	if b.Progress == nil {
		return "未读"
	}
	return fmt.Sprintf("已读 %.0f%%", percent(b))
}

func primaryFormat(b model.Book) string {
	if len(b.Files) > 0 && b.Files[0].Format != "" {
		return strings.ToUpper(b.Files[0].Format)
	}
	return "EPUB"
}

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

var Spaces = []string{"首页", "书架", "笔记", "设置"}
var spaceIcons = []string{"home", "library", "notebook-text", "settings"}

type View struct {
	Client      *data.Client
	Window      *mygo.Window
	Router      *ui.Router
	Space       int
	Dark        *ui.Signal[bool]
	ThemeLocked bool
	IconStyle   design.IconStyle
	Context     *ui.Context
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
	homeChannel                   string // "", "publish", "webnovel"
	homeCategory                  string
	categoryPickerOpen            bool
	homeTheme                     string
	homeSource                    string
	featuredPage                  int
	rankTab                       int // 0: 热门, 1: 推荐, 2: 新书, 3: 口碑
	zlibPage                      int
	folderID                      string
	shelfStatus                   string
	shelfListMode                 bool
	creatingFolder                bool
	bookFilter, color             string
	detail                        *model.Book
	magDetail                     *magBook
	magSearchHits                 []model.SourceBook
	magSearching                  bool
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
		IconStyle: parseIconStyle(os.Getenv("NOCTUA_ICONS")),
		dirty:     ui.NewSignal(0), Dark: ui.NewSignal(false),
		filter: ui.NewSignal(""), query: ui.NewSignal(""), text: ui.NewSignal(""),
		fields:       map[string]*ui.Signal[string]{},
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
	if v.Reader != nil {
		v.finish()
	}
	if v.server != nil {
		v.server.close()
	}
	v.Cancel()
	v.jobs.Wait()
}

func (v *View) changed() {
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

func (v *View) Build() {
	v.Context = ui.Current()
	v.hud = ui.NewAnimated(0, ui.Animation{Duration: 170 * time.Millisecond})
	ui.Shortcut(ui.Cmd, ui.KeyK, v.Commands)
	ui.Shortcut(ui.Cmd, ui.KeyO, v.Pick)
	ui.Shortcut(ui.Cmd, ui.KeyB, v.ToggleSidebar)
	ui.Shortcut(0, ui.KeyEscape, v.Back)
	ui.Shortcut(0, ui.KeyLeft, func() { v.arrow(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { v.arrow(1) })
	v.loadZLibraryStatus()
	v.loadHomeSources()
	if v.Router != nil {
		v.Router.View(func(r *ui.Route) {
			if r.Match("/read") {
				r.HideTabs(true)
				r.KeepAlive(false)
			}
			ui.Dynamic(func() {
				if r.Active() {
					v.render()
				}
			})
		}).Style(fill)
		ui.Watch(v.Router.Path, func(path, prev string) {
			if path == "/" && prev == "/read" && v.Reader != nil {
				v.finish()
				v.Refresh()
			}
		})
	} else {
		ui.Dynamic(v.render)
	}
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

func (v *View) sidebarWidth() float32 {
	if v.Router != nil || v.w < 680 || v.sidebarCollapsed {
		return 0
	}
	bar := v.Context.TitleBar().Get()
	if bar.Left > 0 {
		return max(float32(76), bar.Left)
	}
	return 68
}

func (v *View) render() {
	v.dirty.Get()
	size := v.Context.Size().Get()
	v.w, v.h = size.Width, size.Height
	sbW := v.sidebarWidth()
	v.contentW = max(320, v.w-sbW)
	if sbW > 0 {
		v.contentW = max(320, v.contentW-1)
	}
	v.narrow = v.contentW < 700
	v.pad = max(20, min(32, v.contentW*.032))
	v.pal = design.Light
	if v.Dark.Get() {
		v.pal = design.Dark
	}
	if v.Reader != nil {
		v.pal = design.Paper(v.preferences.Surface)
	}
	theme := ui.LightTheme()
	if v.pal.Dark {
		theme = ui.DarkTheme()
	}
	shellBg := v.pal.Chrome
	if v.Reader != nil {
		shellBg = v.pal.Base
	}
	ui.Themed(theme).Style(fill, s.Direction(s.Vertical), s.Background(shellBg), s.Overflow(s.Clip)).OnFileDrop(v.Import).Children(func() {
		if v.Reader != nil {
			v.reading()
		} else {
			// When the left dock is collapsed on desktop, expose a minimal traffic-light-safe
			// restore & navigation strip; otherwise the floating sheets rise seamlessly to the top.
			if v.sidebarCollapsed && v.Router == nil && v.w >= 680 {
				v.collapsedNavBar()
			}
			topPad := float32(10)
			if v.sidebarCollapsed && v.Router == nil && v.w >= 680 {
				topPad = 0
			}
			ui.Row().Style(wide, grow, s.MinHeight(0), s.Padding(topPad, 10, 10, 0)).Children(func() {
				if sbW > 0 {
					v.sidebar(sbW)
				}
				leftPad := float32(0)
				if sbW == 0 {
					leftPad = 10
				}
				if v.Space == Home {
					ui.Column().Style(grow, s.Height(s.Fill), s.MinHeight(0), s.Padding(0, 0, 0, leftPad)).Children(func() {
						v.home()
					})
				} else {
					sheetShadow := s.BoxShadow{Y: 2, Blur: 14, Color: s.RGBA(0, 0, 0, .05)}
					if v.pal.Dark {
						sheetShadow = s.BoxShadow{Y: 4, Blur: 20, Color: s.RGBA(0, 0, 0, .28)}
					}
					ui.Column().Style(
						grow, s.Height(s.Fill), s.MinHeight(0), s.MarginLeft(leftPad),
						s.Radius(16), s.Overflow(s.Clip),
						s.Background(v.pal.Base), s.BorderWidth(1), s.BorderColor(v.pal.Line),
						s.Shadow(sheetShadow),
					).Children(func() {
						switch v.Space {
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
		if v.detail != nil {
			v.details(*v.detail)
		}
		if v.magDetail != nil {
			v.magDetails(*v.magDetail)
		}
		if v.categoryPickerOpen && v.Space == Home && v.Reader == nil {
			v.homeCategoryPopover()
		}
		if v.command {
			v.cmdk()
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

// collapsedNavBar renders a minimal traffic-light-safe navigation strip ONLY when
// the left dock is collapsed via ⌘B, keeping normal full-height sheets free of top chrome.
func (v *View) collapsedNavBar() {
	p := v.pal
	bar := v.Context.TitleBar().Get()
	barH := max(bar.Height, float32(44))
	leftPad := float32(14)
	if bar.Left > 0 {
		leftPad = bar.Left + 10
	}
	rightPad := max(float32(14), bar.Right+10)

	ui.Row().DragWindow().Style(
		wide, s.Height(barH), s.NoShrink(true), middle,
		s.Background(p.Chrome),
		s.Padding(0, rightPad, 0, leftPad),
		s.Gap(8),
	).Children(func() {
		v.iconButton("展开侧边栏  ⌘B", "panel-left-open", v.ToggleSidebar)
		ui.Row().Style(middle, s.Gap(4)).Children(func() {
			for i, label := range Spaces {
				idx := i
				active := v.Space == idx
				fg := p.Muted
				bg := s.Transparent
				w := s.Regular
				if active {
					fg = p.Ink
					bg = p.Base
					if p.Dark {
						bg = p.Elevated
					}
					w = s.Semibold
				}
				action(label, func() { v.Navigate(idx) }).Style(
					s.Height(28), s.PaddingX(11), s.Radius(14), middle,
					s.Background(bg), s.Hover(s.Background(p.Layer)),
				).Children(func() {
					txt(label, 12.5, fg).Style(s.FontWeight(w))
				})
			}
		})
	})
}

// sidebar renders a full-height macOS left dock column whose upper zone safely
// houses the native traffic lights (🔴 🟡 🟢), followed by animated Kubai squircle tabs.
func (v *View) sidebar(width float32) {
	p := v.pal
	bar := v.Context.TitleBar().Get()
	// Reserve the top macOS TitleBarHiddenInset traffic-light zone inside the dock column
	// (compensating for the outer 10px top padding of the row).
	trafficZoneH := max(float32(34), bar.Height-10)

	ui.Column().Style(
		s.Width(width), s.Height(s.Fill), s.NoShrink(true),
		s.Background(p.Chrome), s.Padding(0, 0, 10, 0), s.Gap(8), middle,
	).Children(func() {
		// Draggable macOS traffic-light sanctuary at top of dock
		ui.Box().DragWindow().Style(wide, s.Height(trafficZoneH), s.NoShrink(true))

		for i, label := range Spaces {
			idx := i
			active := v.Space == idx
			icColor := p.Subtle
			if active {
				icColor = p.Ink
				if v.IconStyle == design.IconDuotone || v.IconStyle == design.IconLayered || v.IconStyle == design.IconSolidTint {
					icColor = p.AccentInk
				}
			}
			icSize := float32(19)
			switch v.IconStyle {
			case design.IconDuotone:
				icSize = 20
			case design.IconLayered:
				icSize = 24
			}
			btnBg := s.Transparent
			btnBorder := s.Transparent
			hoverBg := p.Base.Alpha(.65)
			if p.Dark {
				hoverBg = p.Elevated.Alpha(.65)
			}
			if active {
				btnBg = p.Base
				btnBorder = p.Line
				sh := s.BoxShadow{Y: 2, Blur: 8, Color: s.RGBA(0, 0, 0, .07)}
				if p.Dark {
					btnBg = p.Elevated
					btnBorder = p.LineStrong
					sh = s.BoxShadow{Y: 2, Blur: 10, Color: s.RGBA(0, 0, 0, .32)}
				}
				action(label, func() { v.Navigate(idx) }).Tooltip(label).Style(
					s.Size(42), s.Radius(13), middle, s.Justify(s.Center),
					s.Background(btnBg), s.BorderWidth(1), s.BorderColor(btnBorder),
					s.Shadow(sh),
					s.Hover(s.Background(hoverBg), s.Scale(1.04)),
				).Children(func() {
					v.icon(spaceIcons[idx], icSize, icColor)
				})
				continue
			}
			action(label, func() { v.Navigate(idx) }).Tooltip(label).Style(
				s.Size(42), s.Radius(13), middle, s.Justify(s.Center),
				s.Background(btnBg), s.BorderWidth(1), s.BorderColor(btnBorder),
				s.Hover(s.Background(hoverBg), s.Scale(1.04)),
			).Children(func() {
				v.icon(spaceIcons[idx], icSize, icColor)
			})
		}

		ui.Spacer()

		// Quiet dock collapse control + Z-Library live status dot at bottom of dock
		v.iconButton("收起侧边栏  ⌘B", "panel-left-close", v.ToggleSidebar)

		pl, ok := v.zlibraryPlugin()
		dotCol := p.Accent
		tip := "Z-Library 插件已安装 · 点击登录"
		if !ok || !pl.Enabled {
			dotCol = p.Subtle
			tip = "Z-Library 插件设置"
		} else if v.zlibLoggedIn {
			dotCol = p.Green
			tip = "Z-Library 已连接"
		}
		action(tip, func() { v.OpenSettings(0) }).Tooltip(tip).Style(
			s.Size(34), s.Radius(10), middle, s.Justify(s.Center),
			s.Hover(s.Background(p.Elevated)),
		).Children(func() {
			ui.Box().Style(s.Size(8), s.Radius(4), s.Background(dotCol))
		})
	})
}

func (v *View) backdrop(close func()) {
	ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, .48))).OnClick(close)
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

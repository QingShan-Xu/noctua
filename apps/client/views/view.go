// Package views builds the retained MyGo tree. Each window owns its UI state.
package views

import (
	"context"
	"fmt"
	"strings"
	"sync"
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
)

const (
	Now = iota
	Library
	Thoughts
)

var Spaces = []string{"正在读", "书库", "思绪"}

type View struct {
	Client  *data.Client
	Window  *mygo.Window
	Router  *ui.Router
	Space   int
	Dark    *ui.Signal[bool]
	Context *ui.Context
	Cancel  context.CancelFunc
	ctx     context.Context
	jobs    sync.WaitGroup
	hud     *ui.Animated
	dirty   *ui.Signal[int]
	data.Snapshot
	w, h                          float32
	narrow                        bool
	pad                           float32
	pal                           design.Palette
	covers                        map[string]*ui.Signal[*ui.Bitmap]
	coverOrder                    []string
	coverSlots                    chan struct{}
	loadSeq, openSeq              int
	filter, query, text           *ui.Signal[string]
	collection, bookFilter, color string
	detail                        *model.Book
	command, studio               bool
	studioTab                     int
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
	web                           *mygo.WebView
	answer                        assist.Answer
	searchCancel                  context.CancelFunc
	searchSeq                     int
	results                       *ui.Signal[int]
	hits                          []model.OmniSearchHit
	cursor                        int
}

func New(c *data.Client, space int) (*View, error) {
	ctx, cancel := context.WithCancel(context.Background())
	v := &View{Client: c, ctx: ctx, Cancel: cancel, Space: space, dirty: ui.NewSignal(0), Dark: ui.NewSignal(false),
		filter: ui.NewSignal(""), query: ui.NewSignal(""), text: ui.NewSignal(""), fields: map[string]*ui.Signal[string]{},
		covers: map[string]*ui.Signal[*ui.Bitmap]{}, coverSlots: make(chan struct{}, 4), preferences: reader.Preset(model.PresetClassicSerif)}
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

func (v *View) changed() { v.dirty.Set(v.dirty.Peek() + 1) }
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
	ui.Shortcut(0, ui.KeyEscape, v.Back)
	ui.Shortcut(0, ui.KeyLeft, func() { v.arrow(-1) })
	ui.Shortcut(0, ui.KeyRight, func() { v.arrow(1) })
	ui.Shortcut(ui.Cmd, ui.KeyO, v.Pick)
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

func (v *View) render() {
	v.dirty.Get()
	size := v.Context.Size().Get()
	v.w, v.h = size.Width, size.Height
	v.narrow = v.w < 720
	v.pad = max(22, min(94, v.w*.075))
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
	ui.Themed(theme).Style(fill, s.Direction(s.Vertical), s.Background(v.pal.Base), s.Overflow(s.Clip)).OnFileDrop(v.Import).Children(func() {
		if v.Reader != nil {
			v.reading()
		} else {
			v.header()
			switch v.Space {
			case Now:
				v.readingNow()
			case Library:
				v.library()
			case Thoughts:
				v.thoughts()
			}
		}
		if v.detail != nil {
			v.details(*v.detail)
		}
		if v.studio {
			v.drawStudio()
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
	v.studio = false
	v.command = false
	v.changed()
}
func (v *View) Back() {
	switch {
	case v.command:
		v.command = false
	case v.studio:
		v.studio = false
	case v.detail != nil:
		v.detail = nil
	case v.panel != "":
		v.panel = ""
	case v.Reader != nil:
		if v.Reader.Selection.End > 0 {
			v.Reader.Clear()
		} else if v.Reader.HUDVisible() && v.web == nil {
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
	}
	v.changed()
}
func (v *View) arrow(d int) {
	if v.Reader == nil || v.panel != "" || v.command || v.studio {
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

func (v *View) header() {
	p := v.pal
	ui.Row().Style(s.Width(s.Fill), s.Height(76), s.NoShrink(true), s.Align(s.Center), s.PaddingX(min(46, v.pad)), s.Gap(12)).Children(func() {
		if !v.narrow || v.Router != nil {
			ui.Box().Style(s.Size(28)).Draw(func(painter *ui.Painter, r ui.Rect) {
				painter.Fill(r, p.Ink, 14)
				painter.Fill(ui.Rect{X: r.X + 10, Y: r.Y + 3, W: 14, H: 20}, p.Base, 10)
				painter.Fill(ui.Rect{X: r.X + 14, Y: r.Y + 2, W: 12, H: 18}, p.Ink, 9)
			})
			txt("Noctua", 25, p.Ink).Style(s.Font(design.Roman), s.FontWeight(s.Semibold), s.LetterSpacing(-.7))
		}
		if v.Router == nil {
			tabs := ui.Row().Style(s.Align(s.Center), s.Radius(22), s.Padding(4), s.Background(p.Layer))
			if !v.narrow {
				tabs.Style(s.Position(s.Absolute), s.Left((v.w-284)/2), s.Top(17))
			}
			tabs.Children(func() {
				for i, label := range Spaces {
					width := float32(92)
					if v.narrow {
						width = min(66, (v.w-142)/3)
					}
					fg, bg := p.Muted, s.Transparent
					if v.Space == i {
						fg, bg = p.Ink, p.Base
						if p.Dark {
							bg = p.Line
						}
					}
					a := action(label, func() { v.Navigate(i) }).Style(s.Width(width), s.Height(34), s.Radius(18), s.Background(bg), s.Hover(s.Background(p.Line.Alpha(.5))))
					if v.Space == i {
						a.Style(s.Shadow(s.BoxShadow{Y: 1, Blur: 5, Color: s.RGBA(0, 0, 0, .085)}))
					}
					a.Children(func() { txt(label, 14, fg).Style(s.FontWeight(s.Medium)) })
				}
			})
		}
		ui.Spacer()
		action("全局搜索", v.Commands).Style(s.Gap(9), s.PaddingX(9), s.Height(36), s.Radius(18), s.Hover(s.Background(p.Layer))).Children(func() {
			icon("search", 19, p.Ink)
			if !v.narrow {
				txt("⌘ K", 12, p.Muted).Style(s.FontWeight(s.Medium))
			}
		})
		v.iconButton("工作台", "sliders", v.Studio)
	})
	line(p)
}

func (v *View) backdrop(close func()) {
	ui.Box().Style(s.Position(s.Absolute), s.Insets(0), s.Background(s.RGBA(0, 0, 0, .19))).OnClick(close)
}

func (v *View) heading(name string, english string) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		kicker(english, v.pal.Muted)
		txt(name, design.Title, v.pal.Ink).Style(s.FontWeight(s.Semibold))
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

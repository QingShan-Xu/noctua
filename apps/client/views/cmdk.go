package views

import (
	"context"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/core/model"
)

var commands = map[string]string{"import": "导入书籍", "paper": "更换纸面", "export": "导出思绪", "studio": "打开工作台"}
var categories = map[string]string{"book": "书籍", "passage": "正文", "annotation": "思绪", "source_book": "书源", "command": "指令", "ai_ask": "问书"}

func (v *View) Commands() {
	v.command = !v.command
	v.query.Set("")
	if v.command {
		v.results = ui.NewSignal(0)
		v.search("")
	}
	v.changed()
}

func (v *View) search(q string) {
	if v.searchCancel != nil {
		v.searchCancel()
	}
	ctx, cancel := context.WithCancel(v.ctx)
	v.searchCancel = cancel
	v.searchSeq++
	seq := v.searchSeq
	id := ""
	if v.Reader != nil {
		id = v.Book.ID
	}
	apply := func(hits []model.OmniSearchHit, err error) {
		if seq != v.searchSeq || !v.command || ctx.Err() != nil {
			return
		}
		v.fail(err)
		v.hits = hits
		v.cursor = 0
		v.results.Set(v.results.Peek() + 1)
	}
	if q == "" && v.Client.Local != nil {
		apply(v.Client.Search(ctx, q, id))
		return
	}
	v.hits = nil
	v.results.Set(v.results.Peek() + 1)
	post := v.Context.Post
	v.jobs.Go(func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(75 * time.Millisecond):
		}
		h, e := v.Client.Search(ctx, q, id)
		if ctx.Err() == nil {
			post(func() { apply(h, e) })
		}
	})
}

func (v *View) choose(h model.OmniSearchHit) {
	v.command = false
	v.changed()
	switch h.Kind {
	case "command":
		switch h.ID {
		case "import":
			v.Pick()
		case "paper":
			if v.Reader == nil && len(v.Books) > 0 {
				v.Open(v.Books[0], nil)
			}
			if v.Reader != nil {
				v.panel = "paper"
			}
		case "export":
			v.Navigate(Thoughts)
		case "studio":
			v.Studio()
		}
	case "source_book":
		v.work(func(ctx context.Context) error { return v.Client.Article(ctx, h.ID) }, v.Refresh)
	case "ai_ask":
		v.ask("ask", v.query.Peek())
	default:
		if b, ok := v.find(h.BookID); ok {
			v.Open(b, h.Locator)
		}
	}
}
func (v *View) cmdk() {
	p := v.pal
	v.backdrop(v.Back)
	w := min(740, v.w-26)
	v.glass(ui.Column(), 25).Style(s.Position(s.Absolute), s.Top(v.h*.19), s.Width(w), s.Left((v.w-w)/2), s.Background(p.Base.Alpha(.92)), s.Padding(12), s.Gap(10)).Children(func() {
		ui.Row().Style(wide, middle, s.Height(54), s.PaddingX(12), s.Gap(14)).Children(func() {
			icon("search", 24, p.Muted)
			field := ui.TextInputBase(v.query).Placeholder("搜索书名、正文、批注或指令")
			field.OnSubmit(func() {
				if v.cursor < len(v.hits) {
					v.choose(v.hits[v.cursor])
				}
			})
			field.OnTextKey(func(key ui.TextKey) bool {
				if key.Key == ui.KeyEscape {
					v.Back()
					return true
				}
				if key.Key != ui.KeyDown && key.Key != ui.KeyUp {
					return false
				}
				if key.Key == ui.KeyDown {
					v.cursor = min(len(v.hits)-1, v.cursor+1)
				} else {
					v.cursor = max(0, v.cursor-1)
				}
				v.cursor = max(0, v.cursor)
				v.results.Set(v.results.Peek() + 1)
				return true
			})
			field.Style(grow, s.Height(38), s.FontSize(21), s.TextColor(p.Ink), s.PlaceholderColor(p.Muted)).Label("搜索与指令").AutoFocus()
			v.chip("esc", false, v.Back)
		})
		line(p)
		ui.Watch(v.query.Get, func(q, _ string) { v.search(q) })
		ui.Dynamic(func() {
			v.results.Get()
			maxRows := max(1, int((v.h*.7-150)/66))
			start := v.cursor / maxRows * maxRows
			if len(v.hits) == 0 {
				txt("没有匹配的结果", 15, p.Muted).Style(s.Padding(18))
			}
			ui.Column().Style(wide, s.Gap(2)).Children(func() {
				for i := start; i < min(len(v.hits), start+maxRows); i++ {
					h := v.hits[i]
					bg := s.Transparent
					if v.cursor == i {
						bg = p.Ink.Alpha(.075)
					}
					action(h.Title, func() { v.choose(h) }).Style(wide, s.Height(61), s.PaddingX(15), s.Gap(14), s.Justify(s.Start), s.Radius(13), s.Background(bg), s.Hover(s.Background(p.Line.Alpha(.6)))).Children(func() {
						name := map[string]string{"book": "book", "passage": "toc", "annotation": "note", "source_book": "globe", "command": "next", "ai_ask": "search"}[h.Kind]
						icon(name, 19, p.Muted)
						ui.Column().Style(grow, s.Gap(4)).Children(func() {
							title, sub := h.Title, h.Subtitle
							if h.Kind == "command" {
								title = commands[h.ID]
							}
							if h.Kind == "ai_ask" {
								title = "向这本书提问"
							}
							if h.Snippet != "" {
								sub = strings.Join(strings.Fields(h.Snippet), " ")
							}
							txt(title, 16, p.Ink).Style(wide, s.FontWeight(s.Medium))
							if sub != "" {
								txt(sub, 13, p.Muted).Style(wide)
							}
						})
						txt(categories[h.Kind], 12, p.Muted)
					})
				}
			})
			if len(v.hits) > maxRows {
				ui.Row().Style(wide, middle, s.Justify(s.End)).Children(func() {
					move := func(i int) { v.cursor = i; v.results.Set(v.results.Peek() + 1) }
					if start > 0 {
						v.chip("上一组", false, func() { move(start - maxRows) })
					}
					if start+maxRows < len(v.hits) {
						v.chip("下一组", false, func() { move(start + maxRows) })
					}
				})
			}
		})
		line(p)
		txt("↑ ↓   选择          ↵   打开          esc   关闭", 12, p.Muted).Style(s.Margin(4, 14, 6))
	})
}

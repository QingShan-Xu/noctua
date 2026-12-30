package views

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
)

var commands = map[string]string{
	"import": "导入图书",
	"paper":  "切换背景",
	"export": "查看笔记",
	"studio": "打开设置",
}

var categories = map[string]string{
	"book":        "书籍",
	"passage":     "正文",
	"annotation":  "笔记",
	"source_book": "书源",
	"command":     "指令",
	"ai_ask":      "AI",
}

type cmdScopeDef struct {
	id, label, ic string
}

var cmdScopes = []cmdScopeDef{
	{"", "全部", "compass"},
	{"book", "书籍", "book-open"},
	{"source_book", "Z-Library", "globe"},
	{"passage", "正文", "align-left"},
	{"annotation", "笔记", "notebook-text"},
	{"actions", "AI 与指令", "sparkles"},
}

func (v *View) externalSourceScopeLabel() string {
	if v.enabledExternalSourceCount() >= 2 {
		return "全部书源"
	}
	for _, src := range v.homeSources {
		if src.Enabled && !src.ChartOnly && src.Name != "" {
			return src.Name
		}
	}
	for _, pl := range v.Plugins {
		if pl.Enabled && slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) && pl.Manifest.Name != "" {
			if len(pl.Methods) == 0 || slices.Contains(pl.Methods, "search") {
				return pl.Manifest.Name
			}
		}
	}
	for _, src := range v.Sources {
		if src.Enabled && src.Name != "" {
			return src.Name
		}
	}
	return "书源"
}

func (v *View) canSearchExternalSources() bool {
	if len(v.homeSources) > 0 {
		for _, src := range v.homeSources {
			if !src.Enabled || src.ChartOnly {
				continue
			}
			if src.ID != zlibraryPluginID || v.zlibLoggedIn {
				return true
			}
		}
		return false
	}
	for _, src := range v.Sources {
		if src.Enabled {
			return true
		}
	}
	for _, pl := range v.Plugins {
		if pl.Enabled && slices.Contains(pl.Manifest.Capabilities, model.PluginCapContentSource) {
			if len(pl.Methods) > 0 && !slices.Contains(pl.Methods, "search") {
				continue
			}
			if pl.Manifest.ID != zlibraryPluginID || v.zlibLoggedIn {
				return true
			}
		}
	}
	return false
}

func mergedSourceBadge(mb model.MergedBook) string {
	primary := sourceBookDisplayName(mb.Primary)
	if len(mb.Sources) > 1 {
		return fmt.Sprintf("%s +%d 源", primary, len(mb.Sources)-1)
	}
	return primary
}

func (v *View) findCmdMergedHit(h model.OmniSearchHit) (model.MergedBook, bool) {
	for _, mb := range v.cmdMergedHits {
		if mb.Primary.BookURL == h.ID && (h.BookID == "" || mb.Primary.SourceID == h.BookID) {
			return mb, true
		}
	}
	return model.MergedBook{}, false
}

func (v *View) Commands() {
	v.command = !v.command
	v.query.Set("")
	v.cmdScope = ""
	v.cmdMergedHits = nil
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
	v.cmdMergedHits = nil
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
	searchExternal := q != "" && v.canSearchExternalSources()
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
		if searchExternal && ctx.Err() == nil {
			sctx, scancel := context.WithTimeout(ctx, 8*time.Second)
			merged, merr := v.Client.SearchAllSources(sctx, q, 1)
			scancel()
			if merr == nil && len(merged) > 0 && ctx.Err() == nil {
				post(func() {
					if seq != v.searchSeq || !v.command || ctx.Err() != nil {
						return
					}
					limit := min(12, len(merged))
					v.cmdMergedHits = merged[:limit]
					// Replace any unmerged source_book hits from OmniSearch with the deduped multi-source hits.
					filtered := v.hits[:0]
					for _, existing := range v.hits {
						if existing.Kind != "source_book" {
							filtered = append(filtered, existing)
						}
					}
					v.hits = filtered
					for _, mb := range v.cmdMergedHits {
						pb := mb.Primary
						sub := strings.Join(pb.Authors, " · ")
						if pb.Format != "" || pb.WordCount != "" {
							meta := strings.TrimSpace(strings.ToUpper(pb.Format) + " " + pb.WordCount)
							if sub != "" {
								sub += "  ·  " + meta
							} else {
								sub = meta
							}
						}
						badge := mergedSourceBadge(mb)
						hint := badge + " · 回车直接下载入库"
						if len(mb.Sources) > 1 {
							hint = fmt.Sprintf("%s · 回车查看 %d 个可用书源", badge, len(mb.Sources))
						}
						v.hits = append(v.hits, model.OmniSearchHit{
							Kind:     "source_book",
							ID:       pb.BookURL,
							BookID:   pb.SourceID,
							Title:    pb.Title,
							Subtitle: sub,
							Snippet:  hint,
							Score:    0.72,
						})
					}
					v.results.Set(v.results.Peek() + 1)
				})
			}
		}
	})
}

func matchCmdScope(scope string, h model.OmniSearchHit) bool {
	switch scope {
	case "":
		return true
	case "book":
		return h.Kind == "book"
	case "source_book":
		return h.Kind == "source_book"
	case "passage":
		return h.Kind == "passage"
	case "annotation":
		return h.Kind == "annotation"
	case "actions":
		return h.Kind == "command" || h.Kind == "ai_ask"
	default:
		return true
	}
}

func (v *View) scopedHits() []model.OmniSearchHit {
	var out []model.OmniSearchHit
	for _, h := range v.hits {
		if matchCmdScope(v.cmdScope, h) {
			out = append(out, h)
		}
	}
	return out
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
			v.Navigate(Notes)
		case "studio":
			v.OpenSettings(0)
		}
	case "source_book":
		if mb, ok := v.findCmdMergedHit(h); ok {
			if len(mb.Sources) > 1 {
				v.openMagBook(mergedToMag(mb, 0))
			} else {
				v.acquireSourceBook(mb.Primary)
			}
			return
		}
		if h.BookID != "" && v.isPluginSource(h.BookID) {
			v.acquireFromSource(h.BookID, h.ID, h.Title)
			return
		}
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
	v.modalBackdrop(v.Back)
	w := min(float32(700), v.w-32)
	modalBg := p.Base
	railBg := s.Hex("#FAF9F6")
	if p.Dark {
		modalBg = s.Hex("#16161B")
		railBg = s.Hex("#121216")
	}
	ui.Column().Style(
		s.Position(s.Absolute), s.Top(v.h*.14), s.Width(w), s.Left((v.w-w)/2),
		s.Background(modalBg), s.Radius(16), s.Overflow(s.Clip),
		s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.Shadow(s.BoxShadow{Blur: 44, Y: 18, Color: s.RGBA(0, 0, 0, .54)}),
		s.Enter(s.Scale(0.98), s.Y(-6), s.Opacity(0)),
		s.Exit(s.Scale(0.985), s.Y(-4), s.Opacity(0)),
		modalTr,
	).Children(func() {
		// Top search input bar
		ui.Row().Style(wide, middle, s.Height(54), s.PaddingX(18), s.Gap(12), s.Background(modalBg)).Children(func() {
			v.icon("search", 17, p.Muted)
			field := ui.TextInputBase(v.query).Placeholder("搜索书名、正文、笔记或指令")
			field.OnSubmit(func() {
				list := v.scopedHits()
				if v.cursor < len(list) {
					v.choose(list[v.cursor])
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
				list := v.scopedHits()
				if key.Key == ui.KeyDown {
					v.cursor = min(len(list)-1, v.cursor+1)
				} else {
					v.cursor = max(0, v.cursor-1)
				}
				v.cursor = max(0, v.cursor)
				v.results.Set(v.results.Peek() + 1)
				return true
			})
			field.Style(grow, s.Height(34), s.FontSize(16), s.TextColor(p.Ink), s.PlaceholderColor(p.Subtle)).Label("搜索与指令").AutoFocus()
			action("关闭", v.Back).Style(
				s.Height(22), s.PaddingX(7), s.Radius(6), middle, s.Justify(s.Center),
				s.Background(p.Elevated), s.BorderWidth(1), s.BorderColor(p.Line),
				s.Hover(s.BorderColor(p.LineStrong)),
			).Children(func() {
				txt("ESC", 10.5, p.Muted).Style(s.Font(design.Roman), s.FontWeight(s.Semibold))
			})
		})

		line(p)
		ui.Watch(v.query.Get, func(q, _ string) { v.search(q) })

		// OpenSea-style two-pane body: left scope rail + right grouped results
		ui.Dynamic(func() {
			v.results.Get()
			list := v.scopedHits()
			ui.Row().Style(wide, s.Height(min(float32(330), max(float32(220), v.h*.46)))).Children(func() {
				// Left scope filter rail
				ui.Column().Style(
					s.Width(152), s.Height(s.Fill), s.NoShrink(true),
					s.Background(railBg), s.Padding(10), s.Gap(3),
				).Children(func() {
					for _, sc := range cmdScopes {
						scope := sc
						if scope.id == "source_book" {
							scope.label = v.externalSourceScopeLabel()
						}
						count := 0
						for _, h := range v.hits {
							if matchCmdScope(scope.id, h) {
								count++
							}
						}
						active := v.cmdScope == scope.id
						bg, icCol, txCol := s.Transparent, p.Subtle, p.Muted
						fw := s.Regular
						if active {
							bg, icCol, txCol = p.Layer, p.AccentInk, p.Ink
							if p.Dark {
								bg = p.Elevated
							}
							fw = s.Semibold
						}
						action(scope.label, func() {
							v.cmdScope = scope.id
							v.cursor = 0
							v.results.Set(v.results.Peek() + 1)
						}).Style(
							wide, s.Height(32), s.PaddingX(10), s.Radius(8), s.Gap(8),
							middle, s.Justify(s.Start), s.Background(bg),
							s.Hover(s.Background(p.Elevated.Alpha(.65))),
						).Children(func() {
							v.icon(scope.ic, 14, icCol)
							txt(scope.label, 12.5, txCol).Style(grow, s.FontWeight(fw))
							if count > 0 {
								txt(fmt.Sprintf("%d", count), 11, p.Subtle)
							}
						})
					}
				})

				vline(p)

				// Right hits column
				ui.ScrollView().Style(grow, s.Height(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(wide, s.Padding(10), s.Gap(3)).Children(func() {
						if len(list) == 0 {
							ui.Row().Style(wide, s.Padding(36, 16), s.Justify(s.Center)).Children(func() {
								txt("当前分类没有匹配结果", 13.5, p.Muted)
							})
							return
						}
						for i, hit := range list {
							h := hit
							idx := i
							selected := v.cursor == idx
							bg, border := s.Transparent, s.Transparent
							if selected {
								bg, border = p.Active, p.LineStrong
							}
							action(h.Title, func() { v.choose(h) }).Style(
								wide, s.Height(52), s.PaddingX(12), s.Gap(12),
								middle, s.Justify(s.Start), s.Radius(9),
								s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
								s.Hover(s.Background(p.Elevated)),
							).Children(func() {
								icName := map[string]string{
									"book":        "book-open",
									"passage":     "align-left",
									"annotation":  "notebook-text",
									"source_book": "globe",
									"command":     "command",
									"ai_ask":      "sparkles",
								}[h.Kind]
								if icName == "" {
									icName = "book-open"
								}
								icBg := p.Elevated
								icCol := p.Muted
								if selected {
									icBg = p.Accent.Alpha(.18)
									icCol = p.AccentInk
								}
								ui.Box().Style(s.Size(30), s.Radius(7), s.Background(icBg), middle, s.Justify(s.Center), s.NoShrink(true)).Children(func() {
									v.icon(icName, 14.5, icCol)
								})

								ui.Column().Style(grow, s.Gap(2)).Children(func() {
									title, sub := h.Title, h.Subtitle
									if h.Kind == "command" {
										if mapped, ok := commands[h.ID]; ok {
											title = mapped
										}
									}
									if h.Kind == "ai_ask" {
										title = "向这本书提问"
									}
									if h.Snippet != "" {
										sub = strings.Join(strings.Fields(h.Snippet), " ")
									}
									ui.Row().Style(wide, middle, s.Gap(6)).Children(func() {
										txt(title, 13.5, p.Ink).Style(s.FontWeight(s.Semibold))
										cat := categories[h.Kind]
										if h.Kind == "source_book" {
											if mb, ok := v.findCmdMergedHit(h); ok {
												cat = mergedSourceBadge(mb)
											}
										}
										if cat != "" {
											pillBadge(cat, 10, 19, 7, p.Elevated, p.Muted)
										}
									})
									if sub != "" {
										txt(sub, 11.5, p.Muted).Style(wide)
									}
								})

								if selected {
									v.icon("corner-down-left", 13.5, p.AccentInk)
								}
							})
						}
					})
				})
			})
		})

		line(p)
		ui.Row().Style(wide, s.Padding(8, 16), s.Background(railBg), middle).Children(func() {
			txt("↑ ↓ 选择   ·   ↵ 打开   ·   ESC 关闭", 11.5, p.Subtle)
		})
	})
}

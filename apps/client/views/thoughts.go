package views

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	native "github.com/heartleo/zlib/apps/client/native"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
	"github.com/heartleo/zlib/core/service"
)

func (v *View) saveFile(name string, raw []byte) {
	path, e := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: v.Window, DefaultPath: name})
	if v.fail(e) || path == "" {
		return
	}
	if !v.fail(os.WriteFile(path, raw, 0600)) {
		v.Context.Toast("已导出")
	}
}

func (v *View) export(id, kind string) {
	raw, e := v.Client.Export(v.ctx, id, kind)
	if !v.fail(e) {
		v.saveFile("Noctua."+kind, raw)
	}
}

func (v *View) vault() {
	dir := v.fieldValue("vault", "").Peek()
	if dir == "" {
		paths, e := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Directory: true, Title: "选择 Obsidian Vault"})
		if v.fail(e) || len(paths) == 0 {
			return
		}
		dir = paths[0]
		v.fields["vault"].Set(dir)
	}
	notes := v.Notes
	v.work(func(ctx context.Context) error {
		a, e := service.Open(service.Config{DataDir: v.Client.Dir, ObsidianDir: dir})
		if e != nil {
			return e
		}
		defer a.Close()
		seen := map[string]bool{}
		for _, n := range notes {
			if !seen[n.BookID] {
				if _, e = a.SyncVault(n.BookID); e != nil {
					return e
				}
				seen[n.BookID] = true
			}
		}
		return nil
	}, func() { v.Context.Toast("已同步至 Obsidian") })
}

// notes renders the "笔记" page as a borderless macOS split view:
//   - Left flush rail with reading stats, highlight color filter, and per-book counts.
//   - Right borderless serif highlights stream separated by 1px hairlines.
func (v *View) notes() {
	p := v.pal
	railBg := s.Hex("#FAF9F6")
	if p.Dark {
		railBg = s.Hex("#131317")
	}

	bookCounts := map[string]int{}
	var bookOrder []struct{ id, title string }
	for _, n := range v.Notes {
		if bookCounts[n.BookID] == 0 {
			bookOrder = append(bookOrder, struct{ id, title string }{n.BookID, n.BookTitle})
		}
		bookCounts[n.BookID]++
	}

	renderRail := func() {
		ui.Column().Style(wide, s.Gap(20)).Children(func() {
			// Typographic reading stats (no boxed card)
			ui.Column().Style(wide, s.Gap(6)).Children(func() {
				kicker("阅读统计", p.Subtle)
				txt(fmt.Sprintf("%d 分钟", v.Stats.TodaySeconds/60), 28, p.Ink).Style(s.Font(design.Serif), s.FontWeight(s.Semibold))
				txt(fmt.Sprintf("今日专注 · 本周 %d 分钟", v.Stats.WeekSeconds/60), 12, p.Muted)
				txt(fmt.Sprintf("%d 条笔记 · %d 本读完", v.Stats.AnnotationCount, v.Stats.BooksFinished), 12, p.Subtle)
			})

			line(p)

			// Color swatch filter
			ui.Column().Style(wide, s.Gap(10)).Children(func() {
				kicker("按颜色筛选", p.Subtle)
				ui.Row().Style(s.Gap(8), middle, s.Wrap(true)).Children(func() {
					v.chip("全部", v.color == "", func() { v.color = ""; v.changed() })
					for _, c := range design.Colors {
						colName := c
						dotColor := s.Hex(reader.SurfaceFor(model.SurfacePurePaper).Multiply[colName])
						a := action(colName, func() {
							if v.color == colName {
								v.color = ""
							} else {
								v.color = colName
							}
							v.changed()
						}).Style(s.Size(20), s.Background(dotColor), s.Radius(10))
						if colName == v.color {
							a.Style(s.BorderWidth(2), s.BorderColor(p.Ink))
						}
					}
				})
			})

			line(p)

			// Book filter list with live counts
			ui.Column().Style(wide, s.Gap(6)).Children(func() {
				kicker("按书籍筛选", p.Subtle)
				ui.Column().Style(wide, s.Gap(2)).Children(func() {
					v.noteBookFilterRow("所有书籍", len(v.Notes), v.bookFilter == "", func() { v.bookFilter = ""; v.changed() })
					for _, bk := range bookOrder {
						bid, title := bk.id, bk.title
						v.noteBookFilterRow(title, bookCounts[bid], v.bookFilter == bid, func() { v.bookFilter = bid; v.changed() })
					}
				})
			})
		})
	}

	renderStream := func() {
		ui.Column().Style(wide, s.MaxWidth(820), s.Padding(24, 36, 52, 36), s.Gap(18)).Children(func() {
			ui.Row().DragWindow().Style(wide, middle, s.Gap(8), s.Wrap(true)).Children(func() {
				v.heading("笔记", fmt.Sprintf("%d 条划线与想法", len(v.Notes)))
				ui.Spacer()
				if v.Client.Local != nil {
					v.compactButton("同步 Obsidian", "sync", false, v.vault)
				}
				v.compactButton("导出 Markdown", "download", false, func() { v.export(v.bookFilter, "md") })
				v.compactButton("JSON", "export", false, func() { v.export(v.bookFilter, "json") })
			})
			line(p)

			shown := 0
			ui.Column().Style(wide).Children(func() {
				for _, n := range v.Notes {
					if v.bookFilter != "" && v.bookFilter != n.BookID || v.color != "" && v.color != n.StyleColor {
						continue
					}
					if shown > 0 {
						line(p)
					}
					shown++
					v.noteCard(n)
				}
			})

			if shown == 0 {
				ui.Column().Style(wide, s.Padding(132, 24, 72, 24), middle, s.Justify(s.Center)).Children(func() {
					v.emptyState(wireNotes, 182, 112, "暂无笔记", "在阅读页选中正文后点击「划线」或「想法」即可归档。", nil)
				})
			}
		})
	}

	if v.narrow {
		ui.ScrollView().Style(grow, wide, s.MinHeight(0), s.Background(p.Base)).Children(func() {
			ui.Column().Style(wide, s.Padding(18, v.pad, 36, v.pad), s.Gap(20)).Children(func() {
				renderRail()
				line(p)
				renderStream()
			})
		})
		return
	}

	ui.Row().Style(wide, grow, s.MinHeight(0)).Children(func() {
		// Left flush stats & filter rail
		ui.Column().Style(
			s.Width(248), s.Height(s.Fill), s.NoShrink(true),
			s.Background(railBg), s.Padding(24, 18, 24, 18),
		).Children(func() {
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderRail)
		})

		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(p.Line), s.NoShrink(true))

		// Right borderless highlights stream
		ui.Column().Style(grow, s.Height(s.Fill), s.MinHeight(0), s.Background(p.Base)).Children(func() {
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(renderStream)
		})
	})
}

func (v *View) noteBookFilterRow(title string, count int, active bool, fn func()) {
	p := v.pal
	activeBg := p.Base
	if p.Dark {
		activeBg = p.Elevated
	}
	fg := p.Muted
	w := s.Regular
	hoverBg := p.Base.Alpha(.85)
	if p.Dark {
		hoverBg = p.Elevated.Alpha(.65)
	}
	if active {
		fg = p.Ink
		w = s.Semibold
	}
	el := action(title, fn).Style(
		wide, s.Height(34), s.PaddingX(10), s.Radius(8), middle, s.Gap(8), s.Justify(s.Start),
		s.Background(s.Transparent),
	)
	if !active {
		el = el.Style(s.Hover(s.Background(hoverBg)))
	}
	el.Children(func() {
		if active {
			ui.Box().IgnoreInput(true).Style(
				s.Position(s.Absolute), s.Insets(0), s.Radius(8),
				s.Background(activeBg),
				ui.Animate(&ui.Transition{Animation: glideSpring, Match: noteBookNavMatch{}}),
			)
		}
		txt(title, 12.5, fg).Style(grow, s.FontWeight(w))
		if count > 0 {
			txt(fmt.Sprintf("%d", count), 11, p.Subtle).Style(s.Font(design.Roman))
		}
	})
}

func (v *View) noteCard(n model.Annotation) {
	p := v.pal
	open := func() {
		if b, ok := v.find(n.BookID); ok {
			v.Open(b, &n.Locator)
		}
	}
	accent, err := s.ParseHex(reader.SurfaceFor(model.SurfacePurePaper).Multiply[n.StyleColor])
	if err != nil {
		accent = p.Accent
	}

	ui.Row().Style(
		wide, s.Padding(18, 8), s.Radius(10), s.Gap(16), s.Align(s.Stretch),
		s.Hover(s.Background(p.Layer.Alpha(.55))), microTr,
	).Children(func() {
		ui.Box().Style(s.Width(3), s.Height(s.Fill), s.Radius(2), s.Background(accent), s.NoShrink(true))
		ui.Column().Style(grow, s.Gap(9)).Children(func() {
			ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
				txt(n.BookTitle, 13, p.Ink).Style(s.FontWeight(s.Semibold)).OnClick(open)
				txt("·  "+time.UnixMilli(n.CreatedAt).Format("2006.01.02"), 11.5, p.Subtle).Style(s.Font(design.Roman))
				ui.Spacer()
				v.iconButton("跳转原文", "arrow-up-right", open)
				v.iconButton("导出书摘卡片", "image", func() { v.export(n.ID, "svg") })
				if v.Window != nil {
					v.iconButton("分享", "share", func() {
						share, e := native.NewNativeShare()
						if !v.fail(e) {
							v.fail(share.Share(v.Window, n.SelectedText+"\n—— "+n.BookTitle))
						}
					})
				}
			})
			ui.Text(n.SelectedText).Style(wide, s.Font(design.Serif), s.TextColor(p.Ink), s.FontSize(17.5), s.LineHeight(1.66)).OnClick(open)
			if n.NoteMarkdown != "" {
				ui.Text(n.NoteMarkdown).Style(
					wide, s.FontSize(13.5), s.LineHeight(1.58), s.TextColor(p.Muted),
					s.Padding(8, 12), s.Radius(8), s.Background(p.Layer),
				)
			}
		})
	})
}

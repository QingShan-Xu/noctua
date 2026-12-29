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

// notes renders the "笔记" page with reading stats, color & book filters,
// export actions, and obsidian highlight cards.
func (v *View) notes() {
	p := v.pal
	ui.ScrollView().Style(grow, wide, s.MinHeight(0)).Children(func() {
		ui.Column().Style(wide, s.Padding(20, v.pad, 36, v.pad), s.Gap(20)).Children(func() {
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

			body := ui.Row().Style(wide, s.Gap(22), s.Align(s.Start))
			if v.narrow {
				body.Style(s.Direction(s.Vertical))
			}
			body.Children(func() {
				// Left compact filter & reading journal column
				leftW := float32(236)
				if v.narrow {
					leftW = v.contentW - 2*v.pad
				}
				ui.Column().Style(s.Width(leftW), s.NoShrink(true), s.Gap(14)).Children(func() {
					ui.Column().Style(
						wide, s.Padding(16), s.Radius(14), s.Gap(8),
						s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						kicker("阅读统计", p.Muted)
						txt(fmt.Sprintf("%d 分钟", v.Stats.TodaySeconds/60), 26, p.Ink).Style(s.Font(design.Serif), s.FontWeight(s.Semibold))
						txt(fmt.Sprintf("今日专注  ·  本周 %d 分钟", v.Stats.WeekSeconds/60), 12, p.Muted)
						gap(2)
						line(p)
						gap(2)
						txt(fmt.Sprintf("%d 条笔记  ·  %d 本读完", v.Stats.AnnotationCount, v.Stats.BooksFinished), 12.5, p.Muted)
					})

					ui.Column().Style(
						wide, s.Padding(14), s.Radius(14), s.Gap(12),
						s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
					).Children(func() {
						kicker("按颜色筛选", p.Muted)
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

						line(p)

						kicker("按书籍筛选", p.Muted)
						ui.Column().Style(wide, s.Gap(4)).Children(func() {
							v.noteBookFilterRow("所有书籍", v.bookFilter == "", func() { v.bookFilter = ""; v.changed() })
							seen := map[string]bool{}
							for _, n := range v.Notes {
								if seen[n.BookID] {
									continue
								}
								seen[n.BookID] = true
								bid, title := n.BookID, n.BookTitle
								v.noteBookFilterRow(title, v.bookFilter == bid, func() { v.bookFilter = bid; v.changed() })
							}
						})
					})
				})

				// Right highlight & notes cards stream
				ui.Column().Style(grow, s.Gap(12)).Children(func() {
					shown := 0
					for _, n := range v.Notes {
						if v.bookFilter != "" && v.bookFilter != n.BookID || v.color != "" && v.color != n.StyleColor {
							continue
						}
						shown++
						v.noteCard(n)
					}
					if shown == 0 {
						ui.Column().Style(
							wide, s.Padding(44, 24), s.Radius(14), middle, s.Gap(10),
							s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
						).Children(func() {
							v.icon("notebook-text", 30, p.Subtle)
							txt("还没有笔记", 18, p.Ink).Style(s.Font(design.Serif), s.FontWeight(s.Semibold))
							txt("在阅读页双击选词或拖选正文，点按「划线」或「想法」即可保存。", 13, p.Muted)
						})
					}
				})
			})
		})
	})
}

func (v *View) noteBookFilterRow(title string, active bool, fn func()) {
	p := v.pal
	bg := s.Transparent
	fg := p.Muted
	if active {
		bg = p.Active
		fg = p.Ink
	}
	action(title, fn).Style(
		wide, s.Height(30), s.PaddingX(10), s.Radius(8), middle, s.Justify(s.Start),
		s.Background(bg), s.Hover(s.Background(p.Elevated)),
	).Children(func() {
		txt(title, 12.5, fg).Style(wide, s.FontWeight(s.Medium))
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
		wide, s.Padding(16, 18), s.Radius(14), s.Gap(14),
		s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
		s.Hover(s.BorderColor(p.LineStrong)),
	).Children(func() {
		ui.Box().Style(s.Width(3), s.Height(s.Fill), s.Radius(2), s.Background(accent), s.NoShrink(true))
		ui.Column().Style(grow, s.Gap(10)).Children(func() {
			ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
				txt(n.BookTitle, 13, p.Ink).Style(s.FontWeight(s.Semibold)).OnClick(open)
				txt("·  "+time.UnixMilli(n.CreatedAt).Format("2006.01.02"), 12, p.Subtle)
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
			ui.Text(n.SelectedText).Style(wide, s.Font(design.Serif), s.TextColor(p.Ink), s.FontSize(17.5), s.LineHeight(1.65)).OnClick(open)
			if n.NoteMarkdown != "" {
				ui.Text(n.NoteMarkdown).Style(
					wide, s.FontSize(13.5), s.LineHeight(1.55), s.TextColor(p.Muted),
					s.Padding(8, 10), s.Radius(8), s.Background(p.Chrome),
				)
			}
		})
	})
}

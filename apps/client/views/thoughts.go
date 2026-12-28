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
func (v *View) thoughts() {
	p := v.pal
	ui.ScrollView().Style(grow, wide, s.MinHeight(0)).Children(func() {
		ui.Column().Style(wide, s.Padding(40, v.pad), s.Gap(27)).Children(func() {
			ui.Row().Style(wide, middle, s.Gap(8), s.Wrap(true)).Children(func() {
				v.heading("思绪", "THOUGHTS")
				ui.Spacer()
				if v.Client.Local != nil {
					v.button("同步 Obsidian", "", false, v.vault)
				}
				v.button("Markdown", "download", false, func() { v.export(v.bookFilter, "md") })
				v.button("JSON", "", false, func() { v.export(v.bookFilter, "json") })
			})
			line(p)
			ui.Row().Style(wide, s.Wrap(true), s.Gap(24)).Children(func() {
				ui.Column().Style(s.Width(min(230, v.w-2*v.pad)), s.Gap(18)).Children(func() {
					kicker("READING JOURNAL", p.Muted)
					txt(fmt.Sprintf("%d 分钟", v.Stats.TodaySeconds/60), 28, p.Ink).Style(s.Font(design.Serif))
					txt(fmt.Sprintf("今日专注    /    本周 %d 分钟", v.Stats.WeekSeconds/60), 13, p.Muted)
					line(p)
					txt(fmt.Sprintf("%d 条摘录     %d 本读完", v.Stats.AnnotationCount, v.Stats.BooksFinished), 14, p.Muted)
					ui.Row().Style(s.Gap(10), middle).Children(func() {
						v.chip("全部", v.color == "", func() { v.color = ""; v.changed() })
						for _, c := range design.Colors {
							color := s.Hex(reader.SurfaceFor(model.SurfacePurePaper).Multiply[c])
							a := action(c, func() { v.color = c; v.changed() }).Style(s.Size(20), s.Background(color), s.Radius(10))
							if c == v.color {
								a.Style(s.BorderWidth(1.5), s.BorderColor(p.Ink))
							}
						}
					})
					ui.Column().Style(s.Gap(5), s.Align(s.Start)).Children(func() {
						v.chip("所有书籍", v.bookFilter == "", func() { v.bookFilter = ""; v.changed() })
						seen := map[string]bool{}
						for _, n := range v.Notes {
							if seen[n.BookID] {
								continue
							}
							seen[n.BookID] = true
							v.chip(n.BookTitle, v.bookFilter == n.BookID, func() { v.bookFilter = n.BookID; v.changed() })
						}
					})
				})
				width := v.w - 2*v.pad
				if !v.narrow {
					width -= 255
				}
				ui.Column().Style(s.Width(width), s.Gap(25), s.PaddingX(min(40, v.w*.03))).Children(func() {
					shown := 0
					for _, n := range v.Notes {
						if v.bookFilter != "" && v.bookFilter != n.BookID || v.color != "" && v.color != n.StyleColor {
							continue
						}
						shown++
						v.thought(n)
					}
					if shown == 0 {
						gap(34)
						txt("让喜欢的句子留在这里", 23, p.Ink).Style(s.Font(design.Serif))
						ui.Text("双击选词，或在正文中拖选一段文字，选择「划线」或「想法」。").Style(wide, s.TextColor(p.Muted), s.FontSize(15))
					}
				})
			})
		})
	})
}

func (v *View) thought(n model.Annotation) {
	p := v.pal
	open := func() {
		if b, ok := v.find(n.BookID); ok {
			v.Open(b, &n.Locator)
		}
	}
	ui.Column().Style(wide, s.Gap(15)).Children(func() {
		ui.Row().Style(wide, middle, s.Gap(12)).Children(func() {
			c, _ := s.ParseHex(reader.SurfaceFor(model.SurfacePurePaper).Multiply[n.StyleColor])
			ui.Box().Style(s.Size(10), s.Background(c), s.Radius(5))
			txt(n.BookTitle, 15, p.Ink).Style(grow, s.FontWeight(s.Medium)).OnClick(open)
			txt(time.UnixMilli(n.CreatedAt).Format("2006.01.02"), 12, p.Muted)
			v.iconButton("导出书摘卡片", "card", func() { v.export(n.ID, "svg") })
			if v.Window != nil {
				v.iconButton("分享", "next", func() {
					share, e := native.NewNativeShare()
					if !v.fail(e) {
						v.fail(share.Share(v.Window, n.SelectedText+"\n—— "+n.BookTitle))
					}
				})
			}
		})
		ui.Text(n.SelectedText).Style(wide, s.Font(design.Serif), s.TextColor(p.Ink), s.FontSize(23), s.LineHeight(1.65)).OnClick(open)
		if n.NoteMarkdown != "" {
			ui.Text(n.NoteMarkdown).Style(wide, s.FontSize(15), s.LineHeight(1.6), s.TextColor(p.Muted))
		}
		gap(7)
		line(p)
	})
}

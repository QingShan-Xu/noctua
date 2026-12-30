package views

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/library"
	"github.com/heartleo/zlib/core/model"
	"golang.org/x/image/draw"
)

func (v *View) Pick() {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Title: "导入图书", Multiple: true})
	if !v.fail(err) {
		v.Import(paths)
	}
}

func (v *View) Import(files []string) {
	if len(files) == 0 {
		return
	}
	v.work(func(ctx context.Context) error {
		for _, path := range files {
			if err := v.Client.Import(ctx, path); err != nil {
				return err
			}
		}
		return nil
	}, v.Refresh)
}

func (v *View) coverSignal(b model.Book) *ui.Signal[*ui.Bitmap] {
	signal, ok := v.covers[b.CoverHash]
	if !ok {
		signal = ui.NewSignal[*ui.Bitmap](nil)
		v.covers[b.CoverHash] = signal
		v.coverOrder = append(v.coverOrder, b.CoverHash)
		if len(v.coverOrder) > 48 {
			delete(v.covers, v.coverOrder[0])
			v.coverOrder = v.coverOrder[1:]
		}
		var img image.Image
		load := func(ctx context.Context) error {
			select {
			case v.coverSlots <- struct{}{}:
				defer func() { <-v.coverSlots }()
			case <-ctx.Done():
				return ctx.Err()
			}
			raw, err := v.Client.Cover(ctx, b)
			if err != nil {
				return nil
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
			if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 32000000/cfg.Height {
				return nil
			}
			img, _, err = image.Decode(bytes.NewReader(raw))
			if err != nil {
				img = nil
				return nil
			}
			if max(cfg.Width, cfg.Height) > 960 {
				ratio := 960 / float64(max(cfg.Width, cfg.Height))
				dst := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(cfg.Width)*ratio)), max(1, int(float64(cfg.Height)*ratio))))
				draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), draw.Src, nil)
				img = dst
			}
			return nil
		}
		show := func() {
			if img != nil {
				signal.Set(ui.NewBitmap(img))
			}
		}
		if v.Client.Local == nil || len(v.Books) > 8 {
			v.work(load, show)
		} else if load(v.ctx) == nil {
			show()
		}
	}
	return signal
}

func (v *View) cover(b model.Book, w float32, fn func()) {
	if b.CoverHash == "" {
		v.jacket(b, w, nil, fn)
		return
	}
	signal := v.coverSignal(b)
	ui.Dynamic(func() { v.jacket(b, w, signal.Get(), fn) })
}

func (v *View) jacket(b model.Book, w float32, bm *ui.Bitmap, fn func()) {
	width, height := w, w*1.5
	if bm != nil {
		x, y := bm.Size()
		ratio := float32(x) / float32(y)
		height = min(height, w/ratio)
		width = height * ratio
	}
	action(b.Title, fn).Style(
		s.Width(width), s.Height(height), s.Radius(4),
		s.Shadow(
			s.BoxShadow{Y: w * .06, Blur: w * .14, Spread: -w * .03, Color: s.RGBA(0, 0, 0, .34)},
			s.BoxShadow{Y: 2, Blur: 5, Color: s.RGBA(0, 0, 0, .18)},
		),
		s.Hover(
			s.Y(-3),
			s.Shadow(
				s.BoxShadow{Y: w * .09, Blur: w * .20, Spread: -w * .03, Color: s.RGBA(0, 0, 0, .42)},
				s.BoxShadow{Y: 4, Blur: 8, Color: s.RGBA(0, 0, 0, .22)},
			),
		),
		s.Pressed(s.Y(-1), s.Scale(0.99)),
		coverLiftTr,
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 4, func() {
			if bm != nil {
				p.Image(bm, r, ui.Contain)
			} else {
				p.FillGradient(r, ui.LinearGradient{From: design.Ambient(b), To: s.Hex("#242327"), Angle: 164}, 4)
				title := p.ShapeText(b.Title, s.Of(s.Font(design.Serif), s.FontSize(max(10, w*.13)), s.MaxLines(4)), w*.78)
				p.Text(title, r.X+w*.11, r.Y+w*.17, design.Light.Base)
			}
			r.W *= .065
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: s.RGBA(0, 0, 0, .24)},
				{At: .22, Color: s.RGBA(255, 255, 255, .12)},
				{At: .46, Color: s.RGBA(0, 0, 0, .14)},
				{At: 1, Color: s.Transparent},
			}}, 0)
		})
	})
}

func (v *View) folderBooks(id string) []model.Book {
	var list []model.Book
	for _, b := range v.Books {
		if slices.Contains(b.Collections, id) {
			list = append(list, b)
		}
	}
	return list
}

// shelf renders "书架" containing both book folders (collections with 2x2 cover previews)
// and individual books in a unified grid or list view.
func (v *View) shelf() {
	p := v.pal
	inFolder := v.folderID != ""
	var activeCol model.Collection
	if inFolder {
		var ok bool
		activeCol, ok = v.findCollection(v.folderID)
		if !ok {
			v.folderID = ""
			inFolder = false
		}
	}

	ui.Column().Style(wide, grow, s.MinHeight(0)).Children(func() {
		// Shelf toolbar: accent-blue underline status tabs + inline filter + layout switch + folder/import
		ui.Row().DragWindow().Style(wide, s.Padding(12, v.pad), middle, s.Gap(12), s.Wrap(true)).Children(func() {
			if inFolder {
				action("全部书架", func() { v.folderID = ""; v.changed() }).Style(
					s.Height(28), s.PaddingX(9), s.Radius(8), middle, s.Gap(5),
					s.Background(p.Layer), s.Hover(s.Background(p.Elevated)),
				).Children(func() {
					v.icon("chevron-left", 13.5, p.Ink)
					txt("全部书架", 12.5, p.Ink).Style(s.FontWeight(s.Medium))
				})
				txt(activeCol.Name, 14.5, p.Ink).Style(s.FontWeight(s.Semibold))
				ui.Box().Style(s.Width(1), s.Height(14), s.Background(p.Line))
			}

			ui.Row().Style(middle, s.Gap(14)).Children(func() {
				for _, item := range []struct{ id, name string }{{"", "全部"}, {"reading", "在读"}, {"unread", "未读"}, {"finished", "读完"}} {
					it := item
					active := v.shelfStatus == it.id
					fg := p.Muted
					w := s.Regular
					if active {
						fg, w = p.Ink, s.Semibold
					}
					action(it.name, func() { v.shelfStatus = it.id; v.changed() }).Style(
						s.Direction(s.Vertical), s.Align(s.Center), s.Padding(4, 2, 0, 2), s.Gap(5),
					).Children(func() {
						txt(it.name, 13.5, fg).Style(s.FontWeight(w))
						ui.Box().Style(s.Width(18), s.Height(2)).Children(func() {
							if active {
								ui.Box().Style(
									s.Width(18), s.Height(2), s.Radius(1), s.Background(p.AccentInk),
									ui.Animate(&ui.Transition{Animation: glideSpring, Match: shelfTabBarMatch{}}),
								)
							}
						})
					})
				}
			})

			ui.Spacer()

			// Whisper-light inline shelf filter
			ui.Row().Style(
				s.Width(min(float32(210), max(float32(130), v.contentW*.20))),
				s.Height(30), middle, s.Gap(7), s.PaddingX(10), s.Radius(8),
				s.Background(p.Layer.Alpha(.72)), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				v.icon("search", 13, p.Subtle)
				ui.TextInputBase(v.filter).Placeholder("筛选书架").Style(
					grow, s.Height(22), s.FontSize(12.5), s.TextColor(p.Ink), s.PlaceholderColor(p.Subtle),
				).Label("筛选书架")
			})

			// Grid / List switcher
			ui.Row().Style(
				s.Padding(2), s.Gap(2), s.Radius(8),
				s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
			).Children(func() {
				v.layoutToggle("网格视图", "layout-grid", !v.shelfListMode, func() { v.shelfListMode = false; v.changed() })
				v.layoutToggle("列表视图", "list", v.shelfListMode, func() { v.shelfListMode = true; v.changed() })
			})

			if !inFolder && v.Client.Local != nil {
				v.compactButton("新建文件夹", "folder-plus", false, func() {
					v.creatingFolder = !v.creatingFolder
					v.changed()
				})
			}
			v.compactButton("导入图书", "plus", true, v.Pick)
		})

		// Inline new-folder creation bar
		if v.creatingFolder && v.Client.Local != nil {
			nameSig := v.fieldValue("new_folder", "")
			create := func() {
				name := strings.TrimSpace(nameSig.Peek())
				if name == "" {
					return
				}
				col := model.Collection{Name: name}
				if !v.fail(v.Client.Local.Store.SaveCollection(&col)) {
					nameSig.Set("")
					v.creatingFolder = false
					v.Refresh()
				}
			}
			line(p)
			ui.Row().Style(
				wide, s.Padding(10, v.pad), middle, s.Gap(10),
				s.Background(p.Layer.Alpha(.65)),
			).Children(func() {
				v.icon("folder-plus", 16, p.AccentInk)
				ui.Column().Style(s.Width(min(float32(280), v.contentW-220))).Children(func() {
					v.field(nameSig, "输入文件夹名称，按回车创建", false).OnSubmit(create).AutoFocus()
				})
				v.compactButton("创建", "check", true, create)
				v.compactButton("取消", "", false, func() { v.creatingFolder = false; v.changed() })
			})
		}

		line(p)

		// Dynamic filtered books & folders
		ui.Dynamic(func() {
			q := strings.TrimSpace(strings.ToLower(v.filter.Get()))
			var books []model.Book
			for _, b := range v.Books {
				if inFolder && !slices.Contains(b.Collections, v.folderID) {
					continue
				}
				if v.shelfStatus != "" && string(b.Status) != v.shelfStatus {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(b.Title+" "+by(b)+" "+strings.Join(b.Tags, " ")), q) {
					continue
				}
				books = append(books, b)
			}

			var folders []model.Collection
			if !inFolder && v.shelfStatus == "" {
				for _, col := range v.Collections {
					if q == "" || strings.Contains(strings.ToLower(col.Name), q) {
						folders = append(folders, col)
					}
				}
			}

			if len(books) == 0 && len(folders) == 0 {
				msg := "书架为空"
				caption := "拖入 EPUB / TXT / PDF 本地文件即可导入书架。"
				if q != "" || v.shelfStatus != "" {
					msg = "没有符合筛选条件的书或文件夹"
					caption = ""
				}
				ui.Column().Style(wide, grow, middle, s.Justify(s.Center)).Children(func() {
					v.emptyState(wireShelf, 176, 114, msg, caption, func() {
						if q != "" || v.shelfStatus != "" {
							v.compactButton("重置筛选", "", false, func() {
								v.filter.Set("")
								v.shelfStatus = ""
								v.changed()
							})
						} else {
							v.button("导入图书", "plus", true, v.Pick)
						}
					})
				})
				return
			}

			if v.shelfListMode {
				v.shelfList(folders, books)
				return
			}

			availW := v.contentW - 2*v.pad
			cols := max(2, int((availW+24)/190))
			gutter := float32(24)
			cardW := (availW - float32(cols-1)*gutter) / float32(cols)

			// Large collections without folders use virtualized ui.List for 120Hz scrolling.
			if len(folders) == 0 && len(books) > cols*4 {
				rows := slices.Collect(slices.Chunk(books, cols))
				ui.List(rows, func(row []model.Book) string { return row[0].ID }, func(row []model.Book, _ ui.ListRow) {
					v.bookCardGrid(row, availW)
				}).RowHeight(274).RowStyle(s.Padding(10, v.pad)).Style(wide, grow, s.MinHeight(0))
				return
			}

			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
				ui.Column().Style(wide, s.Padding(24, v.pad, 44, v.pad), s.Gap(24)).Children(func() {
					// Borderless Shelf Grid: tactile 2×2 folder collages + bare physical book covers
					ui.Row().Style(wide, s.Gap(gutter-.1), s.Wrap(true), s.Align(s.Start)).Children(func() {
						for _, col := range folders {
							v.folderCard(col, cardW)
						}
						for _, b := range books {
							v.shelfBookCard(b, cardW)
						}
					})
					line(p)
					txt(fmt.Sprintf("%d 个文件夹  ·  %d 本书  ·  拖入 EPUB / TXT / PDF 即可导入", len(folders), len(books)), 12, p.Subtle)
				})
			})
		})
	})
}

func (v *View) layoutToggle(tip, ic string, active bool, fn func()) {
	p := v.pal
	bg := s.Transparent
	fg := p.Muted
	if active {
		bg = p.Active
		fg = p.Ink
	}
	action(tip, fn).Tooltip(tip).Style(
		s.Size(26), s.Radius(6), middle, s.Justify(s.Center), s.Background(bg),
	).Children(func() {
		v.icon(ic, 14, fg)
	})
}

func (v *View) coverThumb(b model.Book, w float32) {
	if b.CoverHash == "" {
		v.jacketThumb(b, w, nil)
		return
	}
	signal := v.coverSignal(b)
	ui.Dynamic(func() { v.jacketThumb(b, w, signal.Get()) })
}

func (v *View) jacketThumb(b model.Book, w float32, bm *ui.Bitmap) {
	width, height := w, w*1.5
	if bm != nil {
		x, y := bm.Size()
		ratio := float32(x) / float32(y)
		height = min(height, w/ratio)
		width = height * ratio
	}
	ui.Box().Style(
		s.Width(width), s.Height(height), s.Radius(3),
		s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, .28)}),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 3, func() {
			if bm != nil {
				p.Image(bm, r, ui.Contain)
			} else {
				p.FillGradient(r, ui.LinearGradient{From: design.Ambient(b), To: s.Hex("#242327"), Angle: 164}, 3)
			}
		})
	})
}

func (v *View) folderCard(col model.Collection, cardW float32) {
	p := v.pal
	members := v.folderBooks(col.ID)
	openFolder := func() {
		v.folderID = col.ID
		v.changed()
	}
	stageW := min(float32(142), cardW-8)
	miniW := min(float32(46), (stageW-30)/2)

	ui.Column().Style(
		s.Width(cardW), s.Gap(10), s.Padding(4, 2, 12, 2), s.Cursor(s.CursorPointer),
	).OnClick(openFolder).Children(func() {
		// Tactile macOS folder container holding 2×2 miniature book covers (matches book cover height)
		ui.Column().Style(
			s.Width(stageW), s.Height(196), middle, s.Justify(s.Center),
			s.Radius(14), s.Background(p.Layer), s.BorderWidth(1), s.BorderColor(p.Line),
			s.Padding(12),
			s.Hover(s.Background(p.Elevated.Alpha(.85)), s.BorderColor(p.LineStrong), s.Y(-2)),
			coverLiftTr, microTr,
		).Children(func() {
			if len(members) == 0 {
				v.icon("folder", 34, p.Subtle)
			} else {
				ui.Column().Style(s.Gap(8), middle).Children(func() {
					ui.Row().Style(s.Gap(8), middle).Children(func() {
						for i := 0; i < min(2, len(members)); i++ {
							v.coverThumb(members[i], miniW)
						}
					})
					if len(members) > 2 {
						ui.Row().Style(s.Gap(8), middle).Children(func() {
							for i := 2; i < min(4, len(members)); i++ {
								v.coverThumb(members[i], miniW)
							}
						})
					}
				})
			}
		})

		// Borderless folder label directly beneath
		ui.Column().Style(s.Width(stageW), s.Gap(3)).Children(func() {
			ui.Row().Style(wide, middle, s.Gap(6)).Children(func() {
				fSize := float32(14.5)
				if v.IconStyle == design.IconLayered {
					fSize = 17
				}
				v.icon("folder", fSize, p.AccentInk)
				txt(col.Name, 13.5, p.Ink).Style(grow, s.Font(design.Serif), s.FontWeight(s.Semibold))
				v.icon("chevron-right", 12.5, p.Subtle)
			})
			txt(fmt.Sprintf("文件夹 · %d 本书", len(members)), 11.5, p.Muted)
		})
	})
}

func (v *View) shelfBookCard(book model.Book, cardW float32) {
	p := v.pal
	coverW := min(float32(130), cardW-12)
	prog := percent(book)
	openDetail := func() { v.detail = &book; v.changed() }

	ui.Column().Style(
		s.Width(cardW), s.Gap(10), s.Padding(4, 2, 12, 2), s.Cursor(s.CursorPointer),
	).OnClick(openDetail).Children(func() {
		// Bare physical book cover floating directly on p.Base (zero outer gray box)
		ui.Box().Style(s.Width(coverW), s.Height(196), s.Align(s.End), s.Justify(s.Start)).Children(func() {
			v.cover(book, coverW, openDetail)
		})

		ui.Column().Style(s.Width(coverW), s.Gap(3)).Children(func() {
			txt(book.Title, 14, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
			txt(by(book), 11.5, p.Muted).Style(wide)
			gap(2)
			ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
				ui.Box().Style(grow, s.Height(2.5)).Draw(func(pa *ui.Painter, r ui.Rect) {
					pa.Fill(r, p.Ink.Alpha(.11), 1.5)
					if prog > 0 {
						r.W *= float32(min(100, prog) / 100)
						r.W = max(5, r.W)
						pa.Fill(r, p.Accent, 1.5)
					}
				})
				label := "未读"
				if book.Progress != nil {
					label = fmt.Sprintf("%.0f%%", prog)
				}
				txt(label, 10.5, p.Subtle).Style(s.Font(design.Roman))
			})
		})
	})
}

func (v *View) shelfList(folders []model.Collection, books []model.Book) {
	p := v.pal
	ui.Column().Style(wide, grow, s.MinHeight(0)).Children(func() {
		ui.Row().Style(wide, s.Padding(9, v.pad), s.Background(p.Chrome), s.Gap(12), middle).Children(func() {
			txt("名称与作者", 11.5, p.Muted).Style(grow, s.FontWeight(s.Semibold))
			txt("类型", 11.5, p.Muted).Style(s.Width(68), s.FontWeight(s.Semibold))
			txt("进度", 11.5, p.Muted).Style(s.Width(130), s.FontWeight(s.Semibold))
			ui.Box().Style(s.Width(64))
		})
		line(p)
		ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
			ui.Column().Style(wide).Children(func() {
				for _, col := range folders {
					c := col
					members := v.folderBooks(c.ID)
					action(c.Name, func() { v.folderID = c.ID; v.changed() }).Style(
						wide, s.Height(52), s.PaddingX(v.pad), s.Gap(12), middle,
						s.Hover(s.Background(p.Layer)),
					).Children(func() {
						ui.Box().Style(s.Size(32), s.Radius(8), s.Background(p.Elevated), middle, s.Justify(s.Center)).Children(func() {
							v.icon("folder", 16, p.AccentInk)
						})
						ui.Column().Style(grow, s.Gap(2)).Children(func() {
							txt(c.Name, 13.5, p.Ink).Style(s.FontWeight(s.Semibold))
							txt(fmt.Sprintf("%d 本书", len(members)), 11.5, p.Muted)
						})
						txt("文件夹", 11.5, p.Muted).Style(s.Width(68))
						txt("—", 11.5, p.Subtle).Style(s.Width(130))
						ui.Row().Style(s.Width(64), s.Justify(s.End)).Children(func() {
							v.icon("chevron-right", 14, p.Subtle)
						})
					})
					line(p)
				}
				for _, b := range books {
					book := b
					prog := percent(book)
					ui.Row().Style(
						wide, s.Height(58), s.PaddingX(v.pad), s.Gap(12), middle,
						s.Hover(s.Background(p.Layer)), microTr,
					).OnClick(func() { v.detail = &book; v.changed() }).Children(func() {
						v.cover(book, 30, func() { v.Open(book, nil) })
						ui.Column().Style(grow, s.Gap(2)).Children(func() {
							txt(book.Title, 13.5, p.Ink).Style(wide, s.FontWeight(s.Semibold))
							txt(by(book), 11.5, p.Muted).Style(wide)
						})
						ui.Row().Style(s.Width(68), middle).Children(func() {
							pillBadge(primaryFormat(book), 10.5, 20, 7, p.Elevated, p.Muted, s.Radius(5))
						})
						ui.Row().Style(s.Width(130), middle, s.Gap(8)).Children(func() {
							ui.Box().Style(s.Width(68), s.Height(3.5)).Draw(func(pa *ui.Painter, r ui.Rect) {
								pa.Fill(r, p.Ink.Alpha(.10), 2)
								if prog > 0 {
									r.W *= float32(min(100, prog) / 100)
									r.W = max(5, r.W)
									pa.Fill(r, p.Accent, 2)
								}
							})
							txt(progress(book), 11.5, p.Muted)
						})
						ui.Row().Style(s.Width(64), s.Justify(s.End)).Children(func() {
							v.compactButton("阅读", "", false, func() { v.Open(book, nil) })
						})
					})
					line(p)
				}
			})
		})
	})
}

func (v *View) details(initial model.Book) {
	v.sheet(420, func() {
		ui.Dynamic(func() {
			v.dirty.Get()
			v.syncLayoutAndPal()
			b := initial
			if v.detail != nil {
				b = *v.detail
			}
			p := v.pal
			ui.Column().Style(wide, s.Gap(18)).Children(func() {
				ui.Row().Style(wide, middle).Children(func() {
					kicker("图书详情", p.Muted)
					ui.Spacer()
					v.iconButton("关闭", "x", v.Back)
				})
				ui.Row().Style(wide, middle, s.Gap(16)).Children(func() {
					v.cover(b, 86, func() { v.Open(b, nil) })
					ui.Column().Style(grow, s.Gap(6)).Children(func() {
						txt(b.Title, 20, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
						txt(by(b), 13.5, p.Muted).Style(wide)
						txt(progress(b)+"  ·  "+primaryFormat(b), 12, p.AccentInk)
					})
				})
				if b.Description != "" {
					ui.Text(b.Description).Style(wide, s.FontSize(13.5), s.TextColor(p.Muted), s.LineHeight(1.55))
				}
				v.button("打开阅读器", "book-open", true, func() { v.Open(b, nil) })
				line(p)
				ui.Column().Style(wide, s.Gap(6)).Children(func() {
					kicker("文件与版本", p.Muted)
					for _, f := range b.Files {
						txt(fmt.Sprintf("%s  ·  %.1f KB", strings.ToUpper(f.Format), float64(f.FileSize)/1024), 12.5, p.Muted)
					}
				})
				reload := func() {
					v.Refresh()
					if book, ok := v.find(b.ID); ok {
						v.detail = &book
						v.changed()
					}
				}
				ui.Row().Style(s.Gap(8), s.Wrap(true)).Children(func() {
					v.compactButton("转为 EPUB", "sync", false, func() {
						v.work(func(ctx context.Context) error { return v.Client.Convert(ctx, b.ID) }, reload)
					})
					if a := v.Client.Local; a != nil {
						v.compactButton("补全元数据", "sparkles", false, func() {
							v.work(func(ctx context.Context) error {
								_, e := a.Store.EnrichMetadata(ctx, b.ID, library.EnrichConfig{FetchCover: true})
								return e
							}, reload)
						})
					}
				})
				if v.Client.Local != nil {
					ui.Row().Style(middle).Children(func() {
						v.compactButton("发送至微信读书或 Kindle", "arrow-right", false, func() {
							bCopy := b
							v.sendTarget = &bCopy
							v.detail = nil
							v.OpenSettings(2)
						})
					})
					line(p)
					v.folderMembership(b, reload)
				}
			})
		})
	})
}

func (v *View) folderMembership(b model.Book, reload func()) {
	p := v.pal
	store := v.Client.Local.Store
	kicker("所属文件夹", p.Muted)
	if len(v.Collections) > 0 {
		ui.Row().Style(wide, s.Wrap(true), s.Gap(8)).Children(func() {
			for _, col := range v.Collections {
				c := col
				in := slices.Contains(b.Collections, c.ID)
				v.chip(c.Name, in, func() {
					update := store.AddToCollection
					if in {
						update = store.RemoveFromCollection
					}
					if !v.fail(update(b.ID, c.ID)) {
						reload()
					}
				})
			}
		})
	}
	name := v.fieldValue("shelf", "")
	add := func() {
		col := model.Collection{Name: strings.TrimSpace(name.Peek())}
		if col.Name == "" || v.fail(store.SaveCollection(&col)) {
			return
		}
		name.Set("")
		v.fail(store.AddToCollection(b.ID, col.ID))
		reload()
	}
	ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
		ui.Column().Style(grow).Children(func() { v.field(name, "新建文件夹并加入", false).OnSubmit(add) })
		v.iconButton("创建并加入文件夹", "plus", add)
	})
}

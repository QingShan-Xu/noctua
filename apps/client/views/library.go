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
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: v.Window, Title: "导入书籍", Multiple: true})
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
func (v *View) cover(b model.Book, w float32, fn func()) {
	if b.CoverHash == "" {
		v.jacket(b, w, nil, fn)
		return
	}
	signal, ok := v.covers[b.CoverHash]
	if !ok {
		signal = ui.NewSignal[*ui.Bitmap](nil)
		v.covers[b.CoverHash] = signal
		v.coverOrder = append(v.coverOrder, b.CoverHash)
		if len(v.coverOrder) > 32 {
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
	action(b.Title, fn).Style(s.Width(width), s.Height(height), s.Radius(4),
		s.Shadow(s.BoxShadow{Y: w * .058, Blur: w * .12, Spread: -w * .03, Color: s.RGBA(0, 0, 0, .21)}, s.BoxShadow{Y: 2, Blur: 4, Color: s.RGBA(0, 0, 0, .12)}),
		s.Hover(s.Translate(0, -2))).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Clip(r, 4, func() {
			if bm != nil {
				p.Image(bm, r, ui.Contain)
			} else {
				p.FillGradient(r, ui.LinearGradient{From: design.Ambient(b), To: s.Hex("#242327"), Angle: 164}, 4)
				title := p.ShapeText(b.Title, s.Of(s.Font(design.Serif), s.FontSize(w*.13), s.MaxLines(4)), w*.78)
				p.Text(title, r.X+w*.11, r.Y+w*.17, design.Light.Base)
			}
			r.W *= .065
			p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{{Color: s.RGBA(0, 0, 0, .22)}, {At: .22, Color: s.RGBA(255, 255, 255, .12)}, {At: .46, Color: s.RGBA(0, 0, 0, .14)}, {At: 1, Color: s.Transparent}}}, 0)
		})
	})
}

func (v *View) library() {
	p := v.pal
	ui.Column().Style(wide, grow, s.MinHeight(0), s.Padding(40, v.pad, 0), s.Gap(24)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			v.heading("书库", "LIBRARY")
			ui.Spacer()
			v.button("导入书籍", "plus", true, v.Pick)
		})
		ui.Row().Style(wide, middle, s.Gap(6), s.Wrap(true)).Children(func() {
			v.chip("全部", v.collection == "", func() { v.collection = ""; v.changed() })
			for _, col := range v.Collections {
				v.chip(col.Name, col.ID == v.collection, func() { v.collection = col.ID; v.changed() })
			}
			for _, item := range []struct{ id, name string }{{"reading", "在读"}, {"unread", "未读"}, {"finished", "读完"}} {
				v.chip(item.name, item.id == v.collection, func() { v.collection = item.id; v.changed() })
			}
			if !v.narrow {
				ui.Spacer()
			}
			ui.Row().Style(s.Width(min(v.w-2*v.pad, 236)), middle, s.Gap(8), s.Background(p.Layer), s.Radius(20), s.PaddingX(14), s.Height(38)).Children(func() {
				icon("search", 16, p.Muted)
				ui.TextInputBase(v.filter).Placeholder("书名、作者或标签").Style(grow, s.Height(26), s.FontSize(14), s.TextColor(p.Ink), s.PlaceholderColor(p.Muted)).Label("筛选书库")
			})
		})
		line(p)
		ui.Dynamic(func() {
			q := strings.TrimSpace(strings.ToLower(v.filter.Get()))
			books := []model.Book{}
			for _, b := range v.Books {
				if v.collection != "" && string(b.Status) != v.collection && !slices.Contains(b.Collections, v.collection) {
					continue
				}
				if q != "" && !strings.Contains(strings.ToLower(b.Title+" "+by(b)+" "+strings.Join(b.Tags, " ")), q) {
					continue
				}
				books = append(books, b)
			}
			space := v.w - 2*v.pad
			cols := max(2, int(space/207))
			gutter := min(float32(42), space*.06)
			w := (space - float32(cols-1)*gutter) / float32(cols)
			grid := func(row []model.Book) {
				ui.Row().Style(wide, s.Gap(gutter-.1), s.Wrap(true)).Children(func() {
					for _, b := range row {
						ui.Column().Style(s.Width(w), s.Gap(6)).Children(func() {
							ui.Column().Style(s.Width(w), s.Height(1.5*w), s.Align(s.Center), s.Justify(s.End)).Children(func() { v.cover(b, w, func() { v.detail = &b; v.changed() }) })
							gap(8)
							txt(b.Title, 17, p.Ink).Style(wide, s.FontWeight(s.Medium)).OnClick(func() { v.detail = &b; v.changed() })
							txt(by(b), 14, p.Muted).Style(wide)
						})
					}
				})
			}
			if len(books) > cols*3 {
				rows := slices.Collect(slices.Chunk(books, cols))
				ui.List(rows, func(row []model.Book) string { return row[0].ID }, func(row []model.Book, _ ui.ListRow) {
					grid(row)
				}).RowHeight(1.5*w+112).RowStyle(s.Padding(12, 0)).Style(wide, grow, s.MinHeight(0))
				return
			}
			ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
				ui.Column().Style(wide, s.Gap(26), s.Padding(12, 0, 38)).Children(func() {
					grid(books)
					txt(fmt.Sprintf("%d 本书     ·     拖放文件到此处即可导入", len(books)), 13, p.Muted)
				})
			})
		})
	})
}

func (v *View) details(b model.Book) {
	p := v.pal
	v.sheet(470, func() {
		ui.Row().Style(wide, middle).Children(func() { kicker("BOOK DETAILS", p.Muted); ui.Spacer(); v.iconButton("关闭", "close", v.Back) })
		ui.Column().Style(wide, middle, s.PaddingY(16)).Draw(func(pa *ui.Painter, r ui.Rect) {
			pa.FillRadialGradient(r, design.Wash(design.Ambient(b), .5, .48, 165), 0)
		}).Children(func() { v.cover(b, 148, func() { v.Open(b, nil) }) })
		txt(b.Title, 28, p.Ink).Style(wide, s.Font(design.Serif), s.FontWeight(s.Semibold))
		txt(by(b)+"    /    "+progress(b), 15, p.Muted).Style(wide)
		v.button("打开阅读器", "book", true, func() { v.Open(b, nil) })
		line(p)
		for _, f := range b.Files {
			txt(fmt.Sprintf("%s      %.1f KB", f.Format, float64(f.FileSize)/1024), 14, p.Muted)
		}
		reload := func() {
			v.Refresh()
			if book, ok := v.find(b.ID); ok {
				v.detail = &book
				v.changed()
			}
		}
		ui.Row().Style(s.Gap(6), s.Wrap(true)).Children(func() {
			v.button("转为 EPUB", "", false, func() { v.work(func(ctx context.Context) error { return v.Client.Convert(ctx, b.ID) }, reload) })
			if a := v.Client.Local; a != nil {
				v.button("补全元数据", "", false, func() {
					v.work(func(ctx context.Context) error {
						_, e := a.Store.EnrichMetadata(ctx, b.ID, library.EnrichConfig{FetchCover: true})
						return e
					}, reload)
				})
			}
		})
		if v.Client.Local != nil {
			v.button("发送至微信读书或 Kindle", "next", false, func() { v.Studio(); v.studioTab = 4 })
			line(p)
			v.shelves(b, reload)
		}
	})
}

func (v *View) shelves(b model.Book, reload func()) {
	store := v.Client.Local.Store
	txt("书架", 17, v.pal.Ink).Style(s.FontWeight(s.Medium))
	if len(v.Collections) > 0 {
		ui.Row().Style(wide, s.Wrap(true), s.Gap(8)).Children(func() {
			for _, col := range v.Collections {
				in := slices.Contains(b.Collections, col.ID)
				v.chip(col.Name, in, func() {
					update := store.AddToCollection
					if in {
						update = store.RemoveFromCollection
					}
					if !v.fail(update(b.ID, col.ID)) {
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
		ui.Column().Style(grow).Children(func() { v.field(name, "新建书架", false).OnSubmit(add) })
		v.iconButton("创建并加入书架", "plus", add)
	})
}

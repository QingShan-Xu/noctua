package views

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/design"
	"github.com/heartleo/zlib/core/model"
)

func (v *View) readingNow() {
	p := v.pal
	books := slices.Clone(v.Books)
	slices.SortStableFunc(books, func(a, b model.Book) int {
		rank := func(b model.Book) int64 {
			if b.Status == model.BookStatusFinished {
				return -1
			}
			if b.Progress != nil {
				return b.Progress.UpdatedAt
			}
			return 0
		}
		return int(rank(b) - rank(a))
	})
	if len(books) == 0 {
		ui.Column().Style(wide, grow, middle, s.Justify(s.Center), s.Gap(20)).Children(func() {
			txt("阅读从这里开始", 26, p.Ink).Style(s.Font(design.Serif))
			v.button("导入书籍", "plus", true, v.Pick)
		})
		return
	}
	b := books[0]
	open := func() { v.Open(b, nil) }
	details := func() { v.detail = &b; v.changed() }
	coverW := min(float32(265), v.w*.235, max(196, v.h*.304))
	heroH := coverW*1.5 + 128
	if v.narrow {
		coverW = min(178, v.w*.45)
		heroH = coverW*1.5 + 326
	}
	ui.ScrollView().Style(wide, grow, s.MinHeight(0)).Children(func() {
		ui.Column().Style(wide).Children(func() {
			hero := ui.Row()
			if v.narrow {
				hero.Style(s.Direction(s.Vertical))
			}
			hero.Style(wide, s.Height(heroH), middle, s.Justify(s.Center), s.Gap(min(116, v.w*.085))).Draw(func(pa *ui.Painter, box ui.Rect) {
				x, y := float32(.32), float32(.5)
				if v.narrow {
					x = .5
					y = .26
				}
				pa.FillRadialGradient(box, design.Wash(design.Ambient(b), x, y, heroH*.76), 0)
			}).Children(func() {
				v.cover(b, coverW, open)
				width := min(346, v.w*.34)
				if v.narrow {
					width = min(340, v.w-2*v.pad)
				}
				ui.Column().Style(s.Width(width)).Children(func() {
					kicker("READING NOW     /     正在读", p.Muted)
					gap(18)
					title := float32(47)
					if v.narrow {
						title = 32
					}
					txt(b.Title, title, p.Ink).Style(s.Font(design.Serif), s.FontWeight(s.Semibold), wide).TooltipTruncated()
					gap(8)
					txt(by(b), 16, p.Muted).Style(wide)
					if b.Description != "" && !v.narrow {
						gap(22)
						ui.Text(b.Description).Style(wide, s.FontSize(17), s.Font(design.Serif), s.TextColor(p.Ink), s.LineHeight(1.6), s.MaxLines(2))
					}
					gap(30)
					ui.Row().Style(wide, middle, s.Gap(16)).Children(func() {
						ui.Box().Style(grow, s.Height(3)).Draw(func(pa *ui.Painter, r ui.Rect) {
							pa.Fill(r, p.Ink.Alpha(.13), 2)
							r.W *= float32(percent(b) / 100)
							if r.W > 0 {
								pa.Fill(r, p.Ink, 2)
							}
						})
						txt(fmt.Sprintf("%.0f%%", percent(b)), 13, p.Muted)
					})
					gap(26)
					ui.Row().Style(middle, s.Gap(14)).Children(func() {
						label := "继续阅读"
						if b.Progress == nil {
							label = "开始阅读"
						}
						v.button(label, "book", true, open)
						v.iconButton("图书详情", "more", details)
					})
				})
			})
			ui.Column().Style(wide, s.Padding(0, v.pad, 38), s.Gap(22)).Children(func() {
				line(p)
				ui.Row().Style(wide, middle).Children(func() {
					txt("接着读", 21, p.Ink).Style(s.FontWeight(s.Semibold))
					ui.Spacer()
					v.chip("查看书库  ›", false, func() { v.Navigate(Library) })
				})
				ui.Row().Style(wide, s.Gap(32), s.Wrap(true)).Children(func() {
					for _, next := range books[1:min(len(books), 4)] {
						ui.Row().Style(s.Gap(18), middle).Children(func() {
							v.cover(next, 68, func() { v.Open(next, nil) })
							ui.Column().Style(s.Gap(7), s.Width(min(180, v.w-155))).OnClick(func() { v.Open(next, nil) }).Children(func() {
								txt(next.Title, 18, p.Ink).Style(wide, s.FontWeight(s.Medium))
								txt(by(next), 14, p.Muted).Style(wide)
								txt(progress(next), 12, p.Muted)
							})
						})
					}
					if len(books) == 1 {
						v.button("导入书籍", "plus", false, v.Pick)
					}
				})
			})
		})
	})
}

package views

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/canvas"
	"github.com/heartleo/zlib/apps/client/design"
	native "github.com/heartleo/zlib/apps/client/native"
	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/model"
	"github.com/heartleo/zlib/core/reader"
)

func (v *View) Open(b model.Book, loc *model.Locator) {
	if v.OpenBookWindow != nil {
		v.detail = nil
		v.magDetail = nil
		v.command = false
		v.changed()
		v.OpenBookWindow(b, loc)
		return
	}
	v.openInline(b, loc)
}

func (v *View) openInline(b model.Book, loc *model.Locator) {
	v.openSeq++
	seq := v.openSeq
	var ir *model.BookIR
	load := func(ctx context.Context) error {
		var err error
		ir, err = v.Client.Read(ctx, b)
		return err
	}
	show := func() {
		if seq == v.openSeq {
			v.openIR(b, loc, ir)
		}
	}
	if v.Client.Local == nil || len(b.Files) > 0 && b.Files[0].FileSize > 2<<20 {
		v.work(load, show)
		return
	}
	if !v.fail(load(v.ctx)) {
		show()
	}
}

func (v *View) openIR(b model.Book, loc *model.Locator, ir *model.BookIR) {
	if len(ir.Chapters) == 0 {
		v.fail(errors.New("没有可阅读的章节"))
		return
	}
	if v.Reader != nil {
		v.finish()
	}
	v.Book = b
	v.detail = nil
	v.command = false
	v.panel = ""
	if v.Window != nil {
		if display, e := native.NewEInkDisplay(); e == nil && display.LowRefresh() {
			v.preferences.Surface = model.SurfaceEInk
		}
	}
	// Pure MyGo GPU reader: never spawns a WebView.
	r := canvas.New(ir, v.preferences, float64(v.w), float64(v.h))
	if loc != nil {
		r.Jump(*loc)
	} else if b.Progress != nil {
		r.Jump(b.Progress.Locator)
	}
	v.Reader = r
	v.started = time.Now()
	v.hud.Jump(0)
	v.updateNotes()
	r.Overlay = v.overlay
	r.Moved = func() {
		v.panel = ""
		if v.cancelSave != nil {
			v.cancelSave()
		}
		v.cancelSave = v.Context.After(350*time.Millisecond, func() {
			v.cancelSave = nil
			if v.Reader == r {
				v.save()
			}
		})
		v.overlay()
	}
	if v.Router != nil && v.Router.Path() != "/read" {
		v.Router.Push("/read")
	}
	v.changed()
}

func (v *View) overlay() {
	if v.Reader.HUDVisible() {
		v.hud.Set(1)
	} else {
		v.hud.Set(0)
	}
	v.changed()
}

func (v *View) save() {
	if v.Reader == nil {
		return
	}
	l := v.Reader.Locator()
	if !v.fail(v.Client.Progress(v.ctx, model.ReadingProgress{BookID: v.Book.ID, Locator: l, Percent: l.TotalProgression * 100})) {
		if v.OnBookSync != nil {
			v.OnBookSync()
		}
	}
}

func (v *View) finish() {
	if v.cancelSave != nil {
		v.cancelSave()
		v.cancelSave = nil
	}
	v.stopAudio()
	if v.Reader == nil {
		v.panel = ""
		return
	}
	v.save()
	v.fail(v.Client.Record(v.ctx, model.ReadingSession{BookID: v.Book.ID, StartedAt: v.started.UnixMilli(), EndedAt: time.Now().UnixMilli()}))
	v.Reader = nil
	v.panel = ""
	if v.OnBookSync != nil {
		v.OnBookSync()
	}
}

func (v *View) turn(d int) {
	v.Reader.Turn(d)
}

func (v *View) updateNotes() {
	if v.Reader == nil {
		return
	}
	var notes []model.Annotation
	for _, n := range v.Notes {
		if n.BookID == v.Book.ID {
			notes = append(notes, n)
		}
	}
	v.Reader.SetNotes(notes)
}

func (v *View) reading() {
	r := v.Reader
	r.Resize(v.preferences, float64(v.w), float64(v.h))
	r.View()

	// Invisible drag strip along the top edge so the macOS window stays draggable in reading mode.
	bar := v.Context.TitleBar().Get()
	dragH := max(bar.Height, float32(28))
	ui.Box().DragWindow().Style(s.Position(s.Absolute), s.Top(0), s.Left(bar.Left), s.Right(bar.Right), s.Height(dragH))

	if v.panel == "" && r.Selection.End > 0 {
		v.pill()
	} else if v.panel == "" && v.audio != nil {
		v.capsule()
	} else if v.panel == "" {
		ui.Show(func() bool { return v.hud.Get() > 0 || r.HUDVisible() }, v.bars)
	}
	switch v.panel {
	case "paper":
		v.paper()
	case "toc":
		v.toc()
	case "note", "ask", "gloss", "recap":
		v.margin()
	}
}

func (v *View) bars() {
	r, p := v.Reader, v.pal
	bar := v.Context.TitleBar().Get()
	pg, _ := r.CurrentPage()
	page, count := pg.Index+1, r.PageCount()

	topSafe := max(float32(16), bar.Bottom+10)
	leftSafe := max(float32(16), bar.Left+12)
	w := min(v.w-leftSafe-16, float32(780))
	topLeft := max(leftSafe, (v.w-w)/2)

	// Top floating glass bar (safely clear of macOS traffic lights)
	ui.Box().Style(s.Position(s.Absolute), s.Top(0), wide, s.Height(topSafe+68), s.Opacity(v.hud.Get)).Material(glass.ScrollEdge{Bottom: false, Background: p.Base}).IgnoreInput(true)
	v.glass(ui.Row(), 14).Style(
		s.Position(s.Absolute), s.Top(topSafe), s.Left(topLeft), s.Width(w), s.Height(48),
		middle, s.PaddingX(10), s.Gap(6), s.Opacity(v.hud.Get),
	).Children(func() {
		v.iconButton("退出阅读", "chevron-left", func() {
			if v.ReaderOnly {
				if v.Window != nil {
					v.Window.Close()
				}
				return
			}
			if v.Router != nil {
				v.Router.Back()
			} else {
				v.finish()
				v.Refresh()
			}
		})
		txt(v.Book.Title, 14.5, p.Ink).Style(grow, s.FontWeight(s.Semibold), s.MarginLeft(4))
		if !v.narrow {
			v.chip("30 秒回顾", false, func() { v.ask("recap", "") })
		}
		v.iconButton("搜索", "search", v.Commands)
		v.iconButton("听书", "headphones", v.listen)
		v.iconButton("目录", "table-of-contents", func() { v.panel = "toc"; v.changed() })
	})

	// Bottom floating glass bar
	bw := min(v.w-32, float32(780))
	ui.Box().Style(s.Position(s.Absolute), s.Bottom(0), wide, s.Height(82), s.Opacity(v.hud.Get)).Material(glass.ScrollEdge{Bottom: true, Background: p.Base}).IgnoreInput(true)
	v.glass(ui.Row(), 14).Style(
		s.Position(s.Absolute), s.Bottom(18), s.Left((v.w-bw)/2), s.Width(bw), s.Height(48),
		middle, s.PaddingX(10), s.Gap(6), s.Opacity(v.hud.Get),
	).Children(func() {
		v.iconButton("上一页", "chevron-left", func() { v.turn(-1) })
		txt(fmt.Sprintf("%d / %d", page, count), 12.5, p.Ink)
		ui.Box().Style(grow, s.Height(3), s.MarginX(8)).Draw(func(pa *ui.Painter, b ui.Rect) {
			pa.Fill(b, p.Line, 1.5)
			b.W *= float32(page) / float32(max(1, count))
			pa.Fill(b, p.Accent, 1.5)
		})
		v.iconButton("下一页", "chevron-right", func() { v.turn(1) })
		v.chip("Aa", false, func() { v.panel = "paper"; v.changed() })
		v.chip("问书", false, func() { v.ask("ask", "") })
	})
}

func (v *View) apply(p model.ReaderPreferences) {
	r := v.Reader
	v.preferences = p
	if v.OnPrefsChanged != nil {
		v.OnPrefsChanged(p)
	}
	r.Resize(p, float64(v.w), float64(v.h))
	if !r.HUDVisible() {
		r.ToggleHUD()
	}
	v.panel = ""
	v.overlay()
}

func (v *View) paper() {
	p := v.pal
	v.backdrop(v.Back)
	width := min(float32(428), v.w-28)
	v.glass(ui.Column(), 18).Style(
		s.Position(s.Absolute), s.Bottom(28), s.Left((v.w-width)/2), s.Width(width),
		s.Padding(20), s.Gap(16), s.Background(p.Layer.Alpha(.96)),
	).Children(func() {
		ui.Row().Style(wide, middle).Children(func() {
			txt("阅读设置", 16.5, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			v.iconButton("关闭", "x", v.Back)
		})
		ui.Row().Style(wide, s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			for i, id := range design.Papers {
				surf := id
				ink := design.Paper(surf)
				name := []string{"Pure Paper", "Soft Ivory", "Quiet Slate", "True Night"}[i]
				border := p.Line
				if v.preferences.Surface == surf {
					border = p.Accent
				}
				action(name, func() {
					pref := v.preferences
					pref.Surface = surf
					v.apply(pref)
				}).Style(
					grow, s.Height(48), s.Radius(10),
					s.Background(ink.Base), s.BorderColor(border), s.BorderWidth(1.5),
					middle, s.Justify(s.Center),
				).Children(func() {
					if v.preferences.Surface == surf {
						v.icon("check", 16, ink.Ink)
					} else {
						txt([]string{"纯白", "米黄", "浅灰", "纯黑"}[i], 13, ink.Ink)
					}
				})
			}
		})
		line(p)
		ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
			for i, id := range design.Presets {
				presetID := id
				v.chip([]string{"宋体", "黑体", "竖排"}[i], v.preferences.Preset == presetID, func() {
					pref := reader.Preset(presetID)
					pref.Surface = v.preferences.Surface
					v.apply(pref)
				})
			}
		})
		ui.Row().Style(wide, middle, s.Wrap(true), s.Gap(6)).Children(func() {
			for i, id := range []model.PageMode{model.PageModeSingle, model.PageModeDual, model.PageModeScroll} {
				if i == 1 && v.w < 640 {
					continue
				}
				mode := id
				v.chip([]string{"单页", "双页", "滚动"}[i], v.preferences.PageMode == mode, func() {
					pref := v.preferences
					if pref.Preset == model.PresetVertical {
						pref = reader.Preset(model.PresetClassicSerif)
						pref.Surface = v.preferences.Surface
					}
					pref.PageMode = mode
					v.apply(pref)
				})
			}
			ui.Spacer()
			for _, d := range []int{-1, 1} {
				delta := d
				label := "A−"
				if delta > 0 {
					label = "A+"
				}
				v.chip(label, false, func() {
					pref := v.preferences
					pref.FontSize = max(12, min(36, pref.FontSize+float64(delta)))
					v.apply(pref)
					v.panel = "paper"
					v.changed()
				})
			}
		})
	})
}

func (v *View) toc() {
	r := v.Reader
	p := v.pal
	v.sheet(360, func() {
		ui.Row().Style(wide, middle).Children(func() {
			v.heading("目录", fmt.Sprintf("%d 章", len(r.IR.Chapters)))
			ui.Spacer()
			v.iconButton("关闭", "x", v.Back)
		})
		v.compactButton("30 秒防剧透回顾", "sparkles", false, func() { v.ask("recap", "") })
		line(p)
		cur := r.Locator().ChapterIndex
		for i, ch := range r.IR.Chapters {
			idx := i
			title := ch.Title
			if title == "" {
				title = fmt.Sprintf("第 %d 章", idx+1)
			}
			active := idx == cur
			bg := s.Transparent
			fg := p.Ink
			if active {
				bg = p.Active
				fg = p.AccentInk
			}
			action(title, func() {
				r.Seek(idx, 0)
				r.Jump(r.Locator())
			}).Style(
				wide, s.Height(36), s.PaddingX(10), s.Radius(8),
				middle, s.Justify(s.Start), s.Background(bg),
				s.Hover(s.Background(p.Elevated)),
			).Children(func() {
				txt(title, 14, fg).Style(wide, s.FontWeight(s.Medium))
			})
		}
		line(p)
		v.compactButton("导出本页 SVG", "download", false, func() { v.saveFile("page.svg", []byte(r.SVG())) })
	})
}

func (v *View) pill() {
	r := v.Reader
	width := min(float32(316), v.w-12)
	left := min(v.w-width-6, max(6, r.Anchor.X-width/2))
	top := r.Anchor.Y - 68
	if top < 8 {
		top = r.Anchor.Y + 38
	}
	v.glass(ui.Row(), 24).Style(
		s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(width), s.Height(46),
		s.Justify(s.Center), middle, s.Gap(4),
	).Children(func() {
		v.chip("划线", false, func() { v.mark("amber", "") })
		v.chip("想法", false, func() { v.panel = "note"; v.text.Set(""); v.changed() })
		v.chip("释义", false, func() { v.ask("gloss", r.Selected()) })
		v.chip("问 AI", false, func() { v.ask("ask", r.Selected()) })
	})
}

func (v *View) mark(color, note string) {
	r := v.Reader
	n, err := r.Annotate(v.Book.ID, r.Selection.Start, r.Selection.End, color, note)
	if v.fail(err) || v.fail(v.Client.Annotate(v.ctx, n)) {
		return
	}
	r.Clear()
	v.panel = ""
	v.Refresh()
	if v.OnBookSync != nil {
		v.OnBookSync()
	}
}

func (v *View) ask(kind, q string) {
	v.text.Set(q)
	v.panel = kind
	v.answer = assist.Answer{}
	if kind != "ask" {
		v.submit()
	}
	v.changed()
}

func (v *View) submit() {
	r, kind, q, id, ai := v.Reader, v.panel, v.text.Peek(), v.Book.ID, v.AI
	ch, end := r.Locator().ChapterIndex, r.End()
	v.answer = assist.Answer{Text: "正在阅读…"}
	v.changed()
	var answer assist.Answer
	v.work(func(ctx context.Context) error {
		var e error
		answer, e = v.Client.Answer(ctx, kind, id, q, ch, end, ai)
		if e != nil {
			answer = assist.Answer{Text: "暂时无法回答，请在「设置 → AI 模型」检查配置。"}
		}
		return nil
	}, func() {
		if v.Reader == r && v.panel == kind {
			v.answer = answer
			v.changed()
		}
	})
}

func (v *View) margin() {
	r, p := v.Reader, v.pal
	titles := map[string]string{"note": "写笔记", "ask": "AI 问书", "recap": "30 秒回顾", "gloss": "释义"}
	v.backdrop(v.Back)
	width := min(float32(380), v.w-32)
	ui.Column().Style(
		s.Position(s.Absolute), s.Top(min(92, v.h*.12)), s.Right(16), s.Width(width),
		s.MaxHeight(v.h*.8), s.Padding(20), s.Gap(14),
		s.Background(p.Layer), s.Radius(16), s.BorderWidth(1), s.BorderColor(p.LineStrong),
		s.Shadow(s.BoxShadow{Y: 16, Blur: 42, Color: s.RGBA(0, 0, 0, .42)}),
	).Children(func() {
		ui.Row().Style(wide, middle, s.Gap(8)).Children(func() {
			if v.panel != "note" {
				v.icon("sparkles", 16, p.AccentInk)
			}
			txt(titles[v.panel], 17, p.Ink).Style(s.FontWeight(s.Semibold))
			ui.Spacer()
			v.iconButton("关闭", "x", v.Back)
		})
		if r.Selection.End > 0 {
			ui.Text(r.Selected()).Style(s.Font(design.Serif), s.FontSize(15), s.MaxLines(3), s.TextColor(p.Muted))
		}
		if v.panel == "note" {
			v.field(v.text, "写下你的想法", false).AutoFocus()
			ui.Row().Style(s.Gap(10)).Children(func() {
				for _, name := range design.Colors {
					colName := name
					c := s.Hex(reader.SurfaceFor(v.preferences.Surface).Multiply[colName])
					action("保存 "+colName, func() { v.mark(colName, v.text.Peek()) }).Style(s.Size(26), s.Radius(13), s.Background(c)).Tooltip("用此颜色保存")
				}
			})
			v.compactButton("保存想法", "check", true, func() { v.mark("sage", v.text.Peek()) })
			return
		}
		txt("防剧透边界 · 仅参考当前阅读进度之前的内容", 12, p.Muted)
		if v.panel == "ask" {
			v.field(v.text, "想问这本书什么？", false).OnSubmit(v.submit).AutoFocus()
			v.compactButton("提问", "arrow-right", true, v.submit)
		}
		if v.answer.Text != "" {
			ui.ScrollView().Style(wide, s.MaxHeight(v.h*.32)).Children(func() {
				ui.Text(v.answer.Text).Style(wide, s.TextColor(p.Ink), s.FontSize(14.5), s.LineHeight(1.6)).Selectable()
			})
			ui.Row().Style(s.Wrap(true), s.Gap(6)).Children(func() {
				for i, cite := range v.answer.Citations {
					c := cite
					v.chip(fmt.Sprintf("原文 %d", i+1), false, func() { r.Jump(c) })
				}
			})
			if v.panel == "gloss" && len(v.answer.Citations) > 0 {
				v.compactButton("收入笔记", "notebook-text", false, func() { v.mark("sky", v.answer.Text) })
			}
		}
	})
}

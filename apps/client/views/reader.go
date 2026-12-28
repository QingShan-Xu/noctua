package views

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo"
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
	if ir.ComplexLayout && v.Window != nil {
		var err error
		v.web, err = v.Window.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}})
		if !v.fail(err) {
			v.web.Page().LoadHTML(r.WebDocument(), "")
			r.ToggleHUD()
			v.hud.Jump(1)
		}
	}
	r.Overlay = v.overlay
	r.Moved = func() {
		v.panel = ""
		// A trackpad may send hundreds of samples in a gesture. Commit
		// its final position, and flush synchronously if the book closes.
		if v.cancelSave != nil {
			v.cancelSave()
		}
		v.cancelSave = v.Context.After(350*time.Millisecond, func() {
			v.cancelSave = nil
			if v.Reader == r {
				v.save()
			}
		})
		if v.web != nil {
			v.web.Page().LoadHTML(r.WebDocument(), "")
			if !r.HUDVisible() {
				r.ToggleHUD()
			}
		}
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
	l := v.Reader.Locator()
	v.fail(v.Client.Progress(v.ctx, model.ReadingProgress{BookID: v.Book.ID, Locator: l, Percent: l.TotalProgression * 100}))
}
func (v *View) finish() {
	if v.cancelSave != nil {
		v.cancelSave()
		v.cancelSave = nil
	}
	v.stopAudio()
	if v.web != nil {
		v.web.Destroy()
		v.web = nil
	}
	v.save()
	v.fail(v.Client.Record(v.ctx, model.ReadingSession{BookID: v.Book.ID, StartedAt: v.started.UnixMilli(), EndedAt: time.Now().UnixMilli()}))
	v.Reader = nil
	v.panel = ""
}
func (v *View) turn(d int) {
	r := v.Reader
	if v.web == nil {
		r.Turn(d)
		return
	}
	if r.Seek(r.Locator().ChapterIndex+d, 0) {
		r.Jump(r.Locator())
	}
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
	if v.web != nil {
		ui.WebView(v.web).Style(fill)
	} else {
		r.View()
	}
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
	pg, _ := r.CurrentPage()
	page, count := pg.Index+1, r.PageCount()
	if v.web != nil {
		page, count = pg.ChapterIndex+1, len(r.IR.Chapters)
	}
	w := min(v.w-32, float32(794))
	row := func(bottom bool, content func()) {
		pos := s.Top(18)
		edge := s.Top(0)
		if bottom {
			pos = s.Bottom(18)
			edge = s.Bottom(0)
		}
		ui.Box().Style(s.Position(s.Absolute), edge, wide, s.Height(85), s.Opacity(v.hud.Get)).Material(glass.ScrollEdge{Bottom: bottom, Background: p.Base}).IgnoreInput(true)
		v.glass(ui.Row(), 28).Style(s.Position(s.Absolute), pos, s.Left((v.w-w)/2), s.Width(w), s.Height(54), middle, s.PaddingX(10), s.Gap(4), s.Opacity(v.hud.Get)).Children(content)
	}
	row(false, func() {
		v.iconButton("退出阅读", "left", func() {
			if v.Router != nil {
				v.Router.Back()
			} else {
				v.finish()
				v.Refresh()
			}
		})
		txt(v.Book.Title, 15, p.Ink).Style(grow, s.FontWeight(s.Semibold), s.MarginLeft(5))
		if !v.narrow {
			v.chip("30 秒回顾", false, func() { v.ask("recap", "") })
		}
		v.iconButton("搜索", "search", v.Commands)
		v.iconButton("听书", "audio", v.listen)
		v.iconButton("目录", "toc", func() { v.panel = "toc"; v.changed() })
	})
	row(true, func() {
		v.iconButton("上一页", "left", func() { v.turn(-1) })
		txt(fmt.Sprintf("%d  /  %d", page, count), 13, p.Ink)
		ui.Box().Style(grow, s.Height(3), s.MarginX(8)).Draw(func(pa *ui.Painter, b ui.Rect) {
			pa.Fill(b, p.Line, 1.5)
			b.W *= float32(page) / float32(max(1, count))
			pa.Fill(b, p.Ink, 1.5)
		})
		v.iconButton("下一页", "right", func() { v.turn(1) })
		v.chip("Aa", false, func() { v.panel = "paper"; v.changed() })
		v.chip("问书", false, func() { v.ask("ask", "") })
	})
}

func (v *View) apply(p model.ReaderPreferences) {
	r := v.Reader
	v.preferences = p
	r.Resize(p, float64(v.w), float64(v.h))
	if v.web != nil {
		v.web.Page().LoadHTML(r.WebDocument(), "")
	}
	if !r.HUDVisible() {
		r.ToggleHUD()
	}
	v.panel = ""
	v.overlay()
}
func (v *View) paper() {
	p := v.pal
	v.backdrop(v.Back)
	width := min(428, v.w-28)
	v.glass(ui.Column(), 25).Style(s.Position(s.Absolute), s.Bottom(32), s.Left((v.w-width)/2), s.Width(width), s.Padding(22), s.Gap(16), s.Background(p.Base.Alpha(.9))).Children(func() {
		ui.Row().Style(wide, middle).Children(func() { txt("阅读设置", 19, p.Ink); ui.Spacer(); v.iconButton("关闭", "close", v.Back) })
		ui.Row().Style(wide, s.Justify(s.SpaceBetween)).Children(func() {
			for i, id := range design.Papers {
				ink := design.Paper(id)
				name := []string{"Pure Paper", "Soft Ivory", "Quiet Slate", "True Night"}[i]
				action(name, func() { pref := v.preferences; pref.Surface = id; v.apply(pref) }).Style(s.Background(ink.Base), s.Width((width-72)/4), s.Height(52), s.Radius(11), s.BorderColor(p.Line), s.BorderWidth(1)).Children(func() {
					if v.preferences.Surface == id {
						icon("check", 18, ink.Ink)
					} else {
						txt([]string{"晴空", "象牙", "静灰", "深黑"}[i], 14, ink.Ink)
					}
				})
			}
		})
		line(p)
		ui.Row().Style(s.Wrap(true)).Children(func() {
			for i, id := range design.Presets {
				v.chip([]string{"经典文学", "现代精读", "典籍竖排"}[i], v.preferences.Preset == id, func() {
					pref := reader.Preset(id)
					pref.Surface = v.preferences.Surface
					v.apply(pref)
				})
			}
		})
		ui.Row().Style(wide, middle, s.Wrap(true)).Children(func() {
			for i, id := range []model.PageMode{model.PageModeSingle, model.PageModeDual, model.PageModeScroll} {
				if i == 1 && v.w < 640 {
					continue
				}
				v.chip([]string{"单页", "双页", "滚动"}[i], v.preferences.PageMode == id, func() {
					pref := v.preferences
					if pref.Preset == model.PresetVertical {
						pref = reader.Preset(model.PresetClassicSerif)
						pref.Surface = v.preferences.Surface
					}
					pref.PageMode = id
					v.apply(pref)
				})
			}
			ui.Spacer()
			for _, d := range []int{-1, 1} {
				label := "A−"
				if d > 0 {
					label = "A+"
				}
				v.chip(label, false, func() {
					pref := v.preferences
					pref.FontSize = max(12, min(36, pref.FontSize+float64(d)))
					v.apply(pref)
					v.panel = "paper"
					v.changed()
				})
			}
		})
		if v.web != nil {
			v.button("切换至排印视图", "book", false, func() { v.web.Destroy(); v.web = nil; v.Back() })
		}
	})
}

func (v *View) toc() {
	r := v.Reader
	v.sheet(370, func() {
		ui.Row().Style(wide, middle).Children(func() { v.heading("目录", "CONTENTS"); ui.Spacer(); v.iconButton("关闭", "close", v.Back) })
		v.chip("30 秒回顾", false, func() { v.ask("recap", "") })
		line(v.pal)
		for i, ch := range r.IR.Chapters {
			title := ch.Title
			if title == "" {
				title = fmt.Sprintf("第 %d 章", i+1)
			}
			action(title, func() {
				r.Seek(i, 0)
				r.Jump(r.Locator())
			}).Style(wide, s.Height(36), s.Justify(s.Start)).Children(func() { txt(title, 16, v.pal.Ink).Style(wide) })
		}
		v.button("导出本页 SVG", "download", false, func() { v.saveFile("page.svg", []byte(r.SVG())) })
	})
}
func (v *View) pill() {
	r := v.Reader
	width := min(float32(312), v.w-12)
	left := min(v.w-width-6, max(6, r.Anchor.X-width/2))
	top := r.Anchor.Y - 70
	if top < 8 {
		top = r.Anchor.Y + 38
	}
	v.glass(ui.Row(), 26).Style(s.Position(s.Absolute), s.Left(left), s.Top(top), s.Width(width), s.Height(50), s.Justify(s.Center), middle).Children(func() {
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
			answer = assist.Answer{Text: "暂时无法回答，请在工作台检查模型设置。"}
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
	titles := map[string]string{"note": "写下想法", "ask": "问书", "recap": "30 秒回顾", "gloss": "页边释义"}
	v.backdrop(v.Back)
	width := min(float32(385), v.w-32)
	ui.Column().Style(s.Position(s.Absolute), s.Top(min(102, v.h*.12)), s.Right(16), s.Width(width), s.MaxHeight(v.h*.8), s.Padding(24), s.Gap(17), s.Background(p.Base), s.Radius(20), s.BorderWidth(1), s.BorderColor(p.Line)).Children(func() {
		ui.Row().Style(wide, middle).Children(func() { txt(titles[v.panel], 21, p.Ink); ui.Spacer(); v.iconButton("关闭", "close", v.Back) })
		if r.Selection.End > 0 {
			ui.Text(r.Selected()).Style(s.Font(design.Serif), s.FontSize(17), s.MaxLines(3), s.TextColor(p.Muted))
		}
		if v.panel == "note" {
			v.field(v.text, "你的想法", false).AutoFocus()
			ui.Row().Style(s.Gap(12)).Children(func() {
				for _, name := range design.Colors {
					c := s.Hex(reader.SurfaceFor(v.preferences.Surface).Multiply[name])
					action("保存 "+name, func() { v.mark(name, v.text.Peek()) }).Style(s.Size(28), s.Radius(14), s.Background(c)).Tooltip("用此颜色保存")
				}
			})
			v.button("保存想法", "", true, func() { v.mark("sage", v.text.Peek()) })
			return
		}
		txt("仅参考当前阅读进度之前的内容", 13, p.Muted)
		if v.panel == "ask" {
			v.field(v.text, "想问这本书什么？", false).OnSubmit(v.submit).AutoFocus()
			v.button("提问", "next", true, v.submit)
		}
		if v.answer.Text != "" {
			ui.ScrollView().Style(wide, s.MaxHeight(v.h*.31)).Children(func() {
				ui.Text(v.answer.Text).Style(wide, s.TextColor(p.Ink), s.FontSize(16), s.LineHeight(1.6)).Selectable()
			})
			ui.Row().Style(s.Wrap(true)).Children(func() {
				for i, cite := range v.answer.Citations {
					v.chip(fmt.Sprintf("原文 %d", i+1), false, func() { r.Jump(cite) })
				}
			})
			if v.panel == "gloss" && len(v.answer.Citations) > 0 {
				v.button("收入批注", "note", false, func() { v.mark("sky", v.answer.Text) })
			}
		}
	})
}

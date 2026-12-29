package views

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/heartleo/zlib/apps/client/canvas"
	native "github.com/heartleo/zlib/apps/client/native"
	"github.com/heartleo/zlib/core/assist"
	"github.com/heartleo/zlib/core/reader"
)

type audio struct {
	player                 native.NativeAudioPlayer
	lines                  []assist.Sentence
	index, chapter, serial int
	paused                 bool
	off                    func()
}

func (v *View) listen() {
	player, err := native.Audio()
	if v.fail(err) {
		return
	}
	loc := v.Reader.Locator()
	a := &audio{player: player, chapter: loc.ChapterIndex}
	a.lines = assist.SplitSentences(reader.ChapterText(&v.Reader.IR.Chapters[a.chapter]))
	for a.index < len(a.lines) && a.lines[a.index].End <= loc.CharOffset {
		a.index++
	}
	v.audio = a
	a.off = mygo.NowPlaying.OnCommand(func(cmd mygo.MediaCommand, _ time.Duration) {
		if v.audio != a {
			return
		}
		switch cmd {
		case mygo.MediaPause:
			v.pause(true)
		case mygo.MediaPlay:
			v.pause(false)
		case mygo.MediaNext:
			v.speak(a.index + 1)
		case mygo.MediaPrevious:
			v.speak(max(0, a.index-1))
		case mygo.MediaStop:
			v.stopAudio()
			v.changed()
		}
	})
	v.speak(a.index)
}
func (v *View) stopAudio() {
	a := v.audio
	if a == nil {
		return
	}
	v.audio = nil
	a.off()
	a.player.Stop()
	v.Reader.Emphasize(canvas.Range{})
	mygo.NowPlaying.Clear()
}
func (v *View) pause(pause bool) {
	a := v.audio
	if !pause {
		v.speak(a.index)
		return
	}
	a.serial++
	a.player.Stop()
	a.paused = true
	mygo.NowPlaying.SetPlayback(mygo.PlaybackPaused, 0)
	v.changed()
}
func (v *View) speak(i int) {
	a, r := v.audio, v.Reader
	for i >= len(a.lines) && a.chapter+1 < len(r.IR.Chapters) {
		a.chapter++
		a.lines = assist.SplitSentences(reader.ChapterText(&r.IR.Chapters[a.chapter]))
		i = 0
	}
	if i >= len(a.lines) {
		v.stopAudio()
		v.changed()
		return
	}
	a.index = i
	a.serial++
	a.paused = false
	line := a.lines[i]
	pg, _ := r.CurrentPage()
	if pg.ChapterIndex != a.chapter || line.Start < pg.StartRune || line.Start >= r.End() {
		r.Seek(a.chapter, line.Start)
		r.Jump(r.Locator())
	}
	r.Emphasize(canvas.Range{Start: line.Start, End: line.End})
	if r.HUDVisible() {
		r.ToggleHUD()
		v.overlay()
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{Title: v.Book.Title, Artist: by(v.Book), Album: r.IR.Chapters[a.chapter].Title,
		Commands: mygo.MediaPause | mygo.MediaPlay | mygo.MediaStop | mygo.MediaNext | mygo.MediaPrevious})
	serial, post := a.serial, v.Context.Post
	err := a.player.Speak(line.Text, 1, func(ok bool) {
		post(func() {
			if v.audio != a || a.serial != serial {
				return
			}
			if ok {
				v.speak(i + 1)
			} else {
				v.stopAudio()
				v.Context.Toast("语音播放已中断")
				v.changed()
			}
		})
	})
	if v.fail(err) {
		v.stopAudio()
	}
	v.changed()
}
func (v *View) capsule() {
	a := v.audio
	w := min(v.w-24, float32(337))
	v.glass(ui.Row(), 24).Style(s.Position(s.Absolute), s.Bottom(24), s.Left((v.w-w)/2), s.Height(48), s.Width(w), s.Justify(s.Center), middle, s.Gap(6)).Children(func() {
		v.icon("audio-lines", 16, v.pal.Ink)
		txt(fmt.Sprintf("%d / %d", a.index+1, len(a.lines)), 12.5, v.pal.Muted)
		v.iconButton("上一句", "chevron-left", func() { v.speak(max(0, a.index-1)) })
		label := "暂停"
		if a.paused {
			label = "继续"
		}
		v.chip(label, false, func() { v.pause(!a.paused) })
		v.iconButton("下一句", "chevron-right", func() { v.speak(a.index + 1) })
		v.iconButton("停止听书", "x", func() { v.stopAudio(); v.changed() })
	})
}

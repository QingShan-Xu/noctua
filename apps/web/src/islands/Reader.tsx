import { DesktopNav } from "../components/Shelf"
import { BookIndex, TitleSpread, Rail, PaperMenu } from "../components/BookDesk"
import type { Bookmark } from "../lib/store"
import { useEffect, useState, useRef, type CSSProperties } from "react"
import {
  ArrowLeft,
  BookOpen,
  ChevronLeft,
  ChevronRight,
  Headphones,
  Highlighter,
  List,
  MessageCircle,
  NotebookPen,
  Pause,
  Play,
  Search,
  Settings2,
  X,
} from "lucide-react"
import { faces, PaperPicker } from "../components/Optics"
import type { Book, Note, Place, Quote } from "../lib/model"
import { paperProps, type Ink, type Stroke } from "../lib/optics"
import { StrokePicker } from "../components/Strokes"
import type { Preferences } from "../lib/store"
import { answer, evidence, type AI, type RequestKind, type Evidence } from "../lib/server"
import { Sheet } from "./Spaces"
import Folio, { type SelectionInfo } from "./Folio"

type Panel = "toc" | "notes" | "paper" | "settings" | "note" | RequestKind
type Props = {
  desktop: boolean
  intro: boolean
  tool?: string
  navigate: (space: number) => void
  bookmarks: Bookmark[]
  bookmark: (b: Bookmark) => void
  book: Book
  start: Place
  prefs: Preferences
  notes: Note[]
  server: string
  ai?: AI
  question?: string
  blocked: boolean
  exit: () => void
  commands: () => void
  configure: () => void
  save: (note: Note) => void
  update: (prefs: Preferences) => void
  progress: (p: Place) => void
}
function Appearance({ prefs, change }: { prefs: Preferences; change: (p: Preferences) => void }) {
  const { paper, face, size, line, mode } = prefs
  const set = (patch: Partial<Preferences>) => change({ ...prefs, ...patch })
  return (
    <div className="appearance">
      <h3>阅读纸面</h3>
      <PaperPicker value={paper} change={(paper) => set({ paper })} full />
      <h3>排版预设</h3>
      <div className="face-list">
        {faces.map((s, i) => (
          <button
            aria-pressed={face === i}
            key={s}
            onClick={() =>
              set({ face: i, mode: i === 2 ? "vertical" : mode === "vertical" ? "single" : mode })
            }
          >
            <span>{["文", "文", "文言"][i]}</span>
            {s}
          </button>
        ))}
      </div>
      <label>
        字号{" "}
        <input
          aria-label="字号"
          type="range"
          min="15"
          max="32"
          value={size}
          onChange={(e) => set({ size: +e.target.value })}
        />
        {size}
      </label>
      <label>
        行距{" "}
        <input
          aria-label="行距"
          type="range"
          min="1.4"
          max="2.5"
          step=".1"
          value={line}
          onChange={(e) => set({ line: +e.target.value })}
        />
        {line.toFixed(1)}
      </label>
      <h3>阅读方式</h3>
      <div className="segments">
        {(["single", "dual", "scroll", "vertical"] as const).map((v, i) => (
          <button
            key={v}
            aria-pressed={mode === v}
            onClick={() => set({ mode: v, face: v === "vertical" ? 2 : face === 2 ? 0 : face })}
          >
            {["单页", "双页", "滚动", "竖排"][i]}
          </button>
        ))}
      </div>
    </div>
  )
}
function Speech({
  text,
  start,
  follow,
  close,
}: {
  text: string
  start: number
  follow: (s?: { start: number; end: number }) => void
  close: () => void
}) {
  const [playing, play] = useState(false),
    [rate, speed] = useState(1),
    [fail, error] = useState("")
  const cursor = useRef(start),
    current = useRef<SpeechSynthesisUtterance | undefined>(undefined)
  function cancel() {
    current.current = undefined
    window.speechSynthesis?.cancel()
  }
  useEffect(
    () => () => {
      cancel()
      follow()
    },
    [],
  )
  function speak(at: number, r: number) {
    if (!window.speechSynthesis) {
      error("浏览器不支持朗读")
      return
    }
    cancel()
    const match = /[^。！？!?\n.]+[。！？!?\n.]*/u.exec(text.slice(at))
    if (!match) {
      play(false)
      follow()
      cursor.current = 0
      return
    }
    const sentence = match[0],
      offset = match.index + at
    cursor.current = offset
    const voice = new SpeechSynthesisUtterance(sentence)
    current.current = voice
    voice.rate = r
    voice.lang = /[\p{Script=Han}]/u.test(sentence) ? "zh-CN" : "en-US"
    voice.onend = () => {
      if (current.current === voice) speak(offset + sentence.length, r)
    }
    voice.onerror = () => {
      if (current.current === voice) {
        play(false)
        follow()
        error("请检查系统语音设置")
      }
    }
    follow({ start: offset, end: offset + sentence.length })
    play(true)
    window.speechSynthesis.speak(voice)
  }
  return (
    <div className="speech glass">
      {fail || (
        <>
          <button
            className="icon"
            title={playing ? "暂停" : "播放"}
            onClick={() => {
              if (playing) {
                window.speechSynthesis.pause()
                play(false)
              } else if (current.current && window.speechSynthesis?.paused) {
                window.speechSynthesis.resume()
                play(true)
              } else speak(cursor.current, rate)
            }}
          >
            {playing ? <Pause size={18} /> : <Play size={18} />}
          </button>
          <button
            title="调整语速"
            onClick={() => {
              const r = rate >= 2 ? 0.75 : rate + 0.25
              speed(r)
              if (playing) speak(cursor.current, r)
              else cancel()
            }}
          >
            {rate}×
          </button>
        </>
      )}
      <button className="icon" title="停止朗读" onClick={close}>
        <X size={16} />
      </button>
    </div>
  )
}

const definitions: Record<string, string> = {
  既望: "农历十五称“望”。既望，通常指农历十六日。",
  壬戌: "干支纪年。文中指宋神宗元丰五年（1082 年）。",
  属客: "属（zhǔ），劝请。这里指举杯劝客人饮酒。",
  斗牛: "斗宿与牛宿，古代二十八宿中的两宿。",
  徐来: "徐，缓慢。写江风轻轻吹拂的样子。",
  不兴: "兴，起。这里形容江面平静，没有波浪。",
  一苇: "以一片芦苇比喻漂浮在江上的小舟。",
}
function localGloss(text: string) {
  return Object.entries(definitions)
    .filter(([term]) => text.includes(term))
    .map(([term, d]) => term + "　" + d)
    .join("\n")
}
export default function Reader({
  desktop,
  intro,
  tool,
  navigate,
  bookmarks,
  bookmark,
  book,
  start,
  prefs,
  notes,
  server,
  ai,
  question,
  blocked,
  exit,
  commands,
  configure,
  save,
  update,
  progress,
}: Props) {
  const [titlePage, setTitle] = useState(intro)
  const cover = desktop && titlePage
  const dark = prefs.paper === 2 || prefs.paper === 3
  const [hud, show] = useState(false),
    [panel, display] = useState<Panel | undefined>(
      question !== undefined || tool === "ask" ? "ask" : tool === "notes" && desktop ? "notes" : undefined,
    )
  const [target, go] = useState(start),
    [range, bounds] = useState({ start: start.offset, end: start.offset })
  const [selected, select] = useState<SelectionInfo & { expanded?: boolean }>(),
    [quote, keep] = useState<Quote>()
  const [body, write] = useState(""),
    [style, paint] = useState<{ color: Ink; mode: Stroke }>({ color: "amber", mode: "multiply" }),
    [id, identify] = useState("")
  const [query, setQuery] = useState(question ?? ""),
    [result, setResult] = useState(""),
    [refs, cite] = useState<Evidence[]>([])
  const [tts, listen] = useState(tool === "speech"),
    [spoken, follow] = useState<{ start: number; end: number }>()
  const [finished, finish] = useState(start.percent === 100)
  useEffect(() => {
    if (!desktop) {
      setTitle(false)
      if (panel === "paper" || panel === "notes") display(undefined)
    }
  }, [desktop])
  const request = useRef(0)
  const { chapter } = target
  const section = book.chapters[chapter]
  const total = book.chapters.reduce((sum, c) => sum + c.text.length, 0)
  const before = book.chapters.slice(0, chapter).reduce((sum, c) => sum + c.text.length, 0)
  const percent = finished ? 100 : Math.floor(((before + range.start) / total) * 100)
  function clearSelection() {
    window.getSelection()?.removeAllRanges()
    select(undefined)
  }
  function hide() {
    show(false)
    display(undefined)
    clearSelection()
    finish(false)
  }
  function jump(chapter: number, offset = 0) {
    if (chapter < 0 || chapter >= book.chapters.length) {
      if (chapter >= book.chapters.length) {
        finish(true)
        show(true)
        progress({ chapter: target.chapter, offset: range.start, percent: 100 })
      }
      return
    }
    hide()
    setTitle(false)
    listen(false)
    go({ chapter, offset, percent: 0 })
  }
  const advance = useRef<((d: number) => void) | null>(null)
  function turnPage(d: number) {
    hide()
    listen(false)
    if (cover) {
      if (d > 0) {
        setTitle(false)
        go({ ...target, offset: range.start })
      } else exit()
    } else advance.current?.(d)
  }
  function turn(d: number) {
    if (desktop && chapter === 0 && d < 0) {
      setTitle(true)
      return
    }
    jump(chapter + d, d === 1 || prefs.mode === "scroll" ? 0 : Number.MAX_SAFE_INTEGER)
  }
  useEffect(() => {
    if (blocked) {
      hide()
      listen(false)
    }
  }, [blocked])
  useEffect(() => {
    function key(e: KeyboardEvent) {
      if (blocked || e.isComposing) return
      if (e.key === "Escape") {
        e.preventDefault()
        if (selected?.expanded) select({ ...selected, expanded: false })
        else if (panel || selected) hide()
        else if (tts) listen(false)
        else exit()
      } else if (!panel && !e.metaKey && !e.ctrlKey) {
        if (e.key === "ArrowRight" || e.key === "PageDown") turnPage(1)
        if (e.key === "ArrowLeft" || e.key === "PageUp") turnPage(-1)
      }
    }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  })
  function annotate(s: Quote, color: Ink, mode: Stroke, body = "", id = crypto.randomUUID() as string) {
    const { book, chapter, start, end, text } = s
    save({ book, chapter, start, end, text, id, color, mode, body })
    hide()
  }
  function note(s: Quote, body = "", existing?: Note) {
    hide()
    keep(s)
    write(body)
    paint({ color: existing?.color ?? "amber", mode: existing?.mode ?? "multiply" })
    identify(existing?.id ?? "")
    display("note")
  }
  function pick(s: SelectionInfo) {
    if (s.existing) {
      note(s, s.existing.body, s.existing)
      return
    }
    show(false)
    // Dragging can deliver another selectionchange after the palette opens.
    // Collapse only when the reader selects a different range.
    select((prev) =>
      prev?.start === s.start && prev.end === s.end ? { ...s, expanded: prev.expanded } : s,
    )
  }
  async function ask(kind: RequestKind, s?: Quote) {
    hide()
    display(kind)
    keep(s)
    setResult("正在查阅…")
    const seq = ++request.current
    const end = Math.max(range.end, s?.end ?? 0)
    const refs = evidence(
      book,
      chapter,
      end,
      kind === "recap" ? "" : kind === "gloss" ? s?.text || "" : query,
    )
    cite(refs)
    try {
      const result = await answer(kind, server, ai, book, chapter, end, s?.text || "", query, refs)
      if (seq !== request.current) return
      if (result?.citations?.length) cite(result.citations)
      const local = kind === "gloss" && book.id === "dongpo" ? localGloss(s?.text || "") : ""
      setResult(
        result?.text ||
          local ||
          (kind === "recap" ? "已读片段回顾" : "离线摘句 · 连接模型可获得语境解读。"),
      )
    } catch {
      if (seq === request.current) setResult("服务暂不可用，以下为本地已读片段。")
    }
  }
  function title() {
    hide()
    listen(false)
    setTitle(true)
  }
  function cycleMode() {
    hide()
    setTitle(false)
    const mode = prefs.mode === "dual" ? "scroll" : prefs.mode === "scroll" ? "vertical" : "dual"
    update({ ...prefs, mode, face: mode === "vertical" ? 2 : prefs.face === 2 ? 0 : prefs.face })
  }
  const glass = !desktop && hud && !panel && !selected && !blocked && !tts
  const expanded = !!selected?.expanded
  const pillHeight = expanded ? 192 : 50
  const margin =
    selected &&
    ({
      left: innerWidth < 350 ? "50%" : Math.min(innerWidth - 173, Math.max(173, selected.x)),
      top:
        selected.y >= pillHeight + 22
          ? selected.y - pillHeight - 14
          : Math.max(8, Math.min(innerHeight - pillHeight - 8, selected.bottom + 14)),
    } as CSSProperties)
  return (
    <div
      className={"reader" + (desktop ? " desk-reader" : "")}
      {...paperProps(prefs.paper)}
      onPointerMove={(e) => {
        if (
          !desktop &&
          e.pointerType === "mouse" &&
          !panel &&
          !blocked &&
          !selected &&
          (e.clientY < 32 || e.clientY > innerHeight - 32)
        )
          show(true)
      }}
      onClick={(e) => {
        if (e.target !== e.currentTarget || panel || desktop) return
        if (selected) {
          clearSelection()
          return
        }
        const x = e.clientX / innerWidth
        if (x < 0.25 || x > 0.75) turnPage(x < 0.25 ? -1 : 1)
        else show(!hud)
      }}
    >
      {desktop && (
        <header className="reader-nav">
          <button className="reader-title" title="扉页" onClick={title}>
            <img src="/mark.svg" alt="" width="22" height="22" />
            <span className="truncate">{book.title}</span>
          </button>
          <button className="icon" title="搜索与命令" onClick={commands}>
            <Search size={16} />
          </button>
          <DesktopNav visit={navigate} studio={configure} />
        </header>
      )}
      <div className={desktop ? "book-sheet" : "mobile-sheet"}>
        {cover ? (
          <TitleSpread book={book} total={total} start={() => turnPage(1)} />
        ) : (
          <>
            {desktop && (
              <div className="chapter-label">
                <button className="truncate" onClick={() => display("toc")}>
                  {section.title}
                </button>
              </div>
            )}
            <Folio
              desktop={desktop}
              key={chapter}
              hudVisible={glass}
              book={book}
              chapter={chapter}
              ref={advance}
              turnPage={turnPage}
              target={target}
              prefs={prefs}
              notes={notes}
              select={pick}
              spoken={spoken}
              toggle={() => {
                if (selected) clearSelection()
                else if (!desktop) show(!hud)
              }}
              turn={turn}
              position={(start, end) => {
                bounds({ start, end })
                progress({
                  chapter,
                  offset: start,
                  percent: finished ? 100 : Math.floor(((before + start) / total) * 100),
                })
              }}
            />
            {desktop && (
              <footer className="page-actions">
                <button className="page-btn" onClick={() => turnPage(-1)}>
                  <ChevronLeft size={15} />
                  上一页
                </button>
                <button className="page-btn" onClick={() => (finished ? exit() : turnPage(1))}>
                  {finished ? "返回书架" : "下一页"}
                  <ChevronRight size={15} />
                </button>
              </footer>
            )}
          </>
        )}
      </div>
      {desktop ? (
        <Rail
          dark={dark}
          readingMode={prefs.mode}
          toc={() => display("toc")}
          ask={() => {
            hide()
            keep(undefined)
            setResult("")
            cite([])
            setQuery("")
            display("ask")
          }}
          notes={() => display("notes")}
          listen={() => {
            hide()
            setTitle(false)
            listen(!tts)
          }}
          mode={cycleMode}
          settings={() => display("settings")}
          paper={() => display("paper")}
        />
      ) : (
        <div className="hud" aria-hidden={!glass} inert={!glass}>
          <div className="glass top-bar">
            <button className="icon" title="退出阅读" onClick={exit}>
              <ArrowLeft size={19} />
            </button>
            <span className="truncate">
              {book.title}　·　{section.title}
            </span>
            <button className="icon" title="搜索与命令" onClick={commands}>
              <Search size={18} />
            </button>
          </div>
          <div className="glass bottom-bar">
            <button className="icon" title="目录" onClick={() => display("toc")}>
              <List size={21} />
            </button>
            <button className="icon" title="上一页" onClick={() => turnPage(-1)}>
              <ChevronLeft size={21} />
            </button>
            <button className="percent" title="阅读进度" onClick={() => display("toc")}>
              {finished ? "已读完" : percent + "%"}
            </button>
            <button className="icon" title="下一页" onClick={() => turnPage(1)}>
              <ChevronRight size={21} />
            </button>
            <i />
            <button className="icon font-tool" title="排版设置" onClick={() => display("settings")}>
              Aa
            </button>
            <button
              className="icon"
              title="听书"
              onClick={() => {
                listen(true)
                show(false)
              }}
            >
              <Headphones size={19} />
            </button>
          </div>
        </div>
      )}
      {desktop && panel === "paper" && (
        <PaperMenu
          value={prefs.paper}
          close={hide}
          change={(paper) => {
            update({ ...prefs, paper })
            hide()
          }}
        />
      )}
      {desktop && (panel === "toc" || panel === "notes") && (
        <BookIndex
          book={book}
          chapter={chapter}
          offset={range.start}
          bookmarks={bookmarks}
          bookmark={bookmark}
          notes={notes}
          jump={jump}
          close={hide}
          recap={() => ask("recap")}
          titlePage={title}
          notebook={panel === "notes"}
          intro={cover}
        />
      )}
      {selected && (
        <div
          className="glass pill"
          data-expanded={expanded}
          style={margin}
          onMouseDown={(e) => e.preventDefault()}
        >
          <div className="pill-actions">
            <button aria-expanded={expanded} onClick={() => select({ ...selected, expanded: !expanded })}>
              <Highlighter />
              划线
            </button>
            <button onClick={() => note(selected)}>
              <NotebookPen />
              想法
            </button>
            <button onClick={() => ask("gloss", selected)}>
              <BookOpen />
              释义
            </button>
            <button
              onClick={() => {
                clearSelection()
                keep(selected)
                setResult("")
                cite([])
                display("ask")
              }}
            >
              <MessageCircle />问 AI
            </button>
          </div>
          {expanded && <StrokePicker pick={(color, mode) => annotate(selected, color, mode)} />}
        </div>
      )}
      {!desktop && panel === "toc" && (
        <Sheet title="目录" left close={hide}>
          <div className="toc-title">{book.title}</div>
          <button className="row w-full" onClick={() => ask("recap")}>
            前情提要 <ChevronRight size={16} />
          </button>
          {book.chapters.map((c, i) => (
            <button
              key={i}
              className="row w-full text-left"
              aria-current={chapter === i}
              onClick={() => jump(i)}
            >
              {c.title}
              <span>{String(i + 1).padStart(2, "0")}</span>
            </button>
          ))}
        </Sheet>
      )}
      {panel === "settings" && (
        <Sheet title="阅读设置" close={hide}>
          <Appearance prefs={prefs} change={update} />
        </Sheet>
      )}
      {panel === "note" && quote && (
        <Sheet title="想法" close={hide}>
          <blockquote>{quote.text}</blockquote>
          <textarea
            className="line-input"
            rows={7}
            autoFocus
            value={body}
            placeholder="记下此刻的想法…"
            onChange={(e) => write(e.target.value)}
          />
          <StrokePicker value={style} pick={(color, mode) => paint({ color, mode })} />
          <button
            className="btn primary w-full mt-4"
            onClick={() => annotate(quote, style.color, style.mode, body, id || undefined)}
          >
            保存
          </button>
        </Sheet>
      )}
      {(panel === "ask" || panel === "gloss" || panel === "recap") && (
        <Sheet title={{ ask: "问书", gloss: "页边释义", recap: "前情提要" }[panel]} close={hide}>
          <p className="mb-5">仅检索读至本页的文字</p>
          {quote && <blockquote>{quote.text}</blockquote>}
          {panel === "ask" && (
            <form
              onSubmit={(e) => {
                e.preventDefault()
                ask("ask", quote)
              }}
            >
              <textarea
                autoFocus
                required
                className="line-input"
                rows={4}
                placeholder="想了解什么？"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
              />
              <button className="btn primary w-full mt-4">提问</button>
            </form>
          )}
          <div className="result">{result}</div>
          {panel === "gloss" && quote && (
            <button className="btn mb-6" onClick={() => note(quote, result)}>
              收入批注
            </button>
          )}
          {refs.map((r, i) => (
            <button
              key={r.chapter + "-" + r.offset}
              className="snippet"
              onClick={() => jump(r.chapter, r.offset)}
            >
              [{i + 1}] {r.text.slice(0, 112)}
              <p>{book.chapters[r.chapter].title} ↗</p>
            </button>
          ))}
          <button className="btn mt-4" onClick={configure}>
            <Settings2 size={16} />
            工作台
          </button>
        </Sheet>
      )}
      {tts && (
        <Speech text={section.text} start={range.start} follow={follow} close={() => listen(false)} />
      )}
    </div>
  )
}

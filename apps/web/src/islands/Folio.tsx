import { strokeStyle } from "../components/Strokes"
import {
  useImperativeHandle,
  type Ref,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type CSSProperties,
} from "react"
import type { Book, Note, Quote, Place } from "../lib/model"
import type { Preferences } from "../lib/store"

export type SelectionInfo = Quote & { x: number; y: number; bottom: number; existing?: Note }
type Props = {
  desktop: boolean
  hudVisible: boolean
  book: Book
  chapter: number
  prefs: Preferences
  notes: Note[]
  target: Place
  ref: Ref<(d: number) => void>
  turnPage: (d: number) => void
  spoken?: { start: number; end: number }
  select: (s: SelectionInfo) => void
  position: (start: number, end: number) => void
  turn: (d: number) => void
  toggle: () => void
}
type Layout = { starts: number[]; step: number; vertical: boolean; scroll: boolean }
function paragraph(
  text: string,
  base: number,
  notes: Note[],
  spoken: Props["spoken"],
  edit: (n: Note, el: HTMLElement) => void,
) {
  const stop = base + text.length
  const ranges = notes.filter((n) => n.end > base && n.start < stop)
  const cuts = new Set([base, stop])
  for (const mark of [...ranges, spoken]) {
    if (!mark) continue
    if (mark.start > base && mark.start < stop) cuts.add(mark.start)
    if (mark.end > base && mark.end < stop) cuts.add(mark.end)
  }
  const parts = [...cuts].sort((a, b) => a - b)
  return (
    <p key={base} data-start={base}>
      {parts.slice(0, -1).map((a, i) => {
        const n = ranges.find((n) => a >= n.start && a < n.end),
          reading = spoken && a >= spoken.start && a < spoken.end
        const slice = text.slice(a - base, parts[i + 1] - base)
        return (
          <span key={a} className={reading ? "spoken" : ""}>
            {n ? (
              <mark
                data-color={n.color}
                data-stroke={n.mode}
                style={strokeStyle(n.color, n.mode)}
                onClick={(e) => {
                  e.stopPropagation()
                  edit(n, e.currentTarget)
                }}
              >
                {slice}
              </mark>
            ) : (
              slice
            )}
          </span>
        )
      })}
    </p>
  )
}

// Locate page boundaries in the browser's own line layout, in UTF-16 offsets.
function measure(
  content: HTMLElement,
  len: number,
  vertical: boolean,
  scroll: boolean,
  step: number,
): number[] {
  const root = content.getBoundingClientRect()
  const runs: { node: Text; start: number }[] = []
  content.querySelectorAll("p").forEach((p) => {
    const walk = document.createTreeWalker(p, NodeFilter.SHOW_TEXT)
    let start = Number(p.dataset.start),
      node
    while ((node = walk.nextNode())) {
      runs.push({ node: node as Text, start })
      start += node.textContent!.length
    }
  })
  const range = document.createRange()
  function distance(index: number) {
    let lo = 0,
      hi = runs.length
    while (lo + 1 < hi) {
      const k = (lo + hi) >> 1
      if (runs[k].start <= index) lo = k
      else hi = k
    }
    const { node, start } = runs[lo]
    const at = Math.min(node.length - 1, index - start)
    range.setStart(node, at)
    range.setEnd(node, at + 1)
    const rect = range.getBoundingClientRect()
    return scroll ? rect.top - root.top : vertical ? root.right - rect.right : rect.left - root.left
  }
  const starts = [0]
  if (!runs.length) return starts
  const last = distance(len - 1)
  for (let pos = step; pos <= last + 1; pos += step) {
    let left = starts.at(-1)! + 1,
      right = len
    while (left < right) {
      const mid = (left + right) >> 1
      if (distance(mid) < pos - 1) left = mid + 1
      else right = mid
    }
    if (left < len) starts.push(left)
  }
  return starts
}
export default function Folio({
  desktop,
  hudVisible,
  book,
  chapter,
  prefs,
  notes,
  target,
  ref,
  turnPage,
  spoken,
  select,
  position,
  turn,
  toggle,
}: Props) {
  const frame = useRef<HTMLDivElement>(null),
    content = useRef<HTMLElement>(null),
    finger = useRef(0)
  const [layout, setLayout] = useState<Layout>({ starts: [0], step: 0, vertical: false, scroll: false })
  const [page, setPage] = useState(0)
  const offset = useRef(target.offset)
  const { text, title } = book.chapters[chapter],
    len = text.length
  const { mode, size, line, face } = prefs
  const scroll = mode === "scroll",
    vertical = mode === "vertical"
  const paragraphs = useMemo(() => {
    let start = 0
    const local = notes.filter((n) => n.book === book.id && n.chapter === chapter && !n.sample)
    return text.split("\n").map((s) => {
      const p = paragraph(s, start, local, spoken, (n, el) => {
        const r = el.getBoundingClientRect()
        select({ ...n, x: r.left + r.width / 2, y: r.top, bottom: r.bottom, existing: n })
      })
      start += s.length + 1
      return p
    })
  }, [text, notes, spoken, chapter, book])
  useLayoutEffect(() => {
    const node = content.current!,
      box = frame.current!
    function resize() {
      const width = box.clientWidth,
        height = box.clientHeight
      const leading = size * line
      const dual = mode === "dual" && width > 650
      const step = scroll
        ? Math.max(1, height - 48)
        : vertical
          ? Math.max(1, Math.floor(width / leading)) * leading
          : width + 64
      node.style.width = (vertical ? step : width) + "px"
      node.style.height = scroll
        ? "auto"
        : (vertical ? height : Math.floor(height / leading) * leading) + "px"
      node.style.columnCount = dual ? "2" : "1"
      const starts = measure(node, len, vertical, scroll, step)
      const next = Math.max(
        0,
        starts.findLastIndex((v) => v <= offset.current),
      )
      setLayout({ starts, step, vertical, scroll })
      setPage(next)
      if (scroll) box.scrollTop = next * step
    }
    resize()
    const observer = new ResizeObserver(resize)
    observer.observe(box)
    return () => observer.disconnect()
  }, [text, mode, size, line, face, desktop])
  useLayoutEffect(() => {
    if (!layout.step) return
    const next = Math.max(
      0,
      layout.starts.findLastIndex((v) => v <= target.offset),
    )
    setPage(next)
    if (layout.scroll) frame.current!.scrollTop = next * layout.step
  }, [target, chapter])
  useLayoutEffect(() => {
    if (!layout.step) return
    const start = layout.starts[page] ?? 0
    offset.current = start
    position(start, layout.starts[page + 1] ?? len)
  }, [layout, page])
  useLayoutEffect(() => {
    if (!spoken) return
    const next = layout.starts.findLastIndex((v) => v <= spoken.start)
    setPage(next)
    if (scroll) frame.current!.scrollTo({ top: next * layout.step, behavior: "smooth" })
  }, [spoken])
  function advance(d: number) {
    const next = page + d
    if (next < 0 || next >= layout.starts.length) turn(d)
    else if (scroll) frame.current!.scrollBy({ top: d * layout.step, behavior: "smooth" })
    else setPage(next)
  }
  useImperativeHandle(ref, () => advance)
  useLayoutEffect(() => {
    const show = () => {
      const selection = window.getSelection()
      if (!selection?.rangeCount || selection.isCollapsed || !selection.toString().trim()) return
      const r = selection.getRangeAt(0)
      if (!content.current?.contains(r.commonAncestorContainer)) return
      function locate(node: Node, at: number) {
        const p = (node.nodeType === 3 ? node.parentElement : (node as HTMLElement))?.closest("p")
        if (!p) return -1
        const prefix = new Range()
        prefix.selectNodeContents(p)
        prefix.setEnd(node, at)
        return Number(p.dataset.start) + prefix.toString().length
      }
      const start = locate(r.startContainer, r.startOffset),
        end = locate(r.endContainer, r.endOffset)
      if (start < 0 || end <= start) return
      const rect = r.getBoundingClientRect()
      select({
        book: book.id,
        chapter,
        start,
        end,
        text: text.slice(start, end),
        x: rect.left + rect.width / 2,
        y: rect.top,
        bottom: rect.bottom,
      })
    }
    let timer: number
    const later = () => {
      clearTimeout(timer)
      timer = window.setTimeout(show, 80)
    }
    document.addEventListener("selectionchange", later)
    return () => {
      clearTimeout(timer)
      document.removeEventListener("selectionchange", later)
    }
  }, [chapter, text])
  return (
    <>
      <div
        ref={frame}
        className={"folio " + mode}
        style={{ "--size": size + "px", "--line": line } as CSSProperties}
        onTouchStart={(e) => {
          finger.current = e.touches[0].clientX
        }}
        onTouchEnd={(e) => {
          const dx = finger.current - e.changedTouches[0].clientX
          if (!scroll && Math.abs(dx) > 55 && window.getSelection()?.isCollapsed) turnPage(Math.sign(dx))
        }}
        onScroll={(e) => {
          if (!scroll || !layout.step) return
          const box = e.currentTarget
          setPage(
            box.scrollTop + box.clientHeight >= box.scrollHeight - 1
              ? layout.starts.length - 1
              : Math.max(0, Math.floor(box.scrollTop / layout.step)),
          )
        }}
        onClick={(e) => {
          if (!window.getSelection()?.isCollapsed) return
          const x = e.clientX / innerWidth
          if (!scroll && (x < 0.19 || x > 0.81)) turnPage(x < 0.19 ? -1 : 1)
          else toggle()
        }}
      >
        <article
          ref={content}
          className={"print " + (face === 1 ? "sans" : vertical ? "vertical" : "")}
          style={{
            transform: "translate3d(" + (scroll ? 0 : page * layout.step * (vertical ? 1 : -1)) + "px,0,0)",
          }}
        >
          {!desktop && (
            <header>
              <div aria-hidden={hudVisible}>
                {book.title}
                <span /> {book.author}
              </div>
              <h1>{title}</h1>
            </header>
          )}
          {paragraphs}
          {scroll && (
            <footer className="scroll-nav">
              <button
                disabled={chapter === 0}
                onClick={(e) => {
                  e.stopPropagation()
                  turn(-1)
                }}
              >
                上一章
              </button>
              <button
                onClick={(e) => {
                  e.stopPropagation()
                  turn(1)
                }}
              >
                {chapter === book.chapters.length - 1 ? "读完此书" : "下一章"}
              </button>
            </footer>
          )}
        </article>
      </div>
      <div className="folio-number">
        {page + 1}　/　{layout.starts.length}
      </div>
    </>
  )
}

import { useEffect, useState } from "react"
import {
  BookOpen,
  CornerDownLeft,
  Download,
  FilePlus2,
  Highlighter,
  Layers,
  MessageCircle,
  Search,
  Settings2,
  TextAlignStart,
} from "lucide-react"
import { api, list } from "../lib/server"
import type { Book, Note } from "../lib/model"

export function fuzzy(text: string, key: string) {
  let i = 0
  const value = text.toLowerCase()
  for (const c of key.toLowerCase().replace(/\s/g, "")) {
    i = value.indexOf(c, i) + 1
    if (!i) return false
  }
  return true
}
type Props = {
  close: () => void
  library: Book[]
  notes: Note[]
  server: string
  open: (b: Book, c?: number, offset?: number) => void
  ask: (q: string) => void
  studio: () => void
  pick: () => void
  paper: () => void
  download: () => void
}
export default function Commands({
  close,
  library,
  notes,
  server,
  open,
  ask,
  studio,
  pick,
  paper,
  download,
}: Props) {
  const [query, set] = useState(""),
    [index, select] = useState(0)
  const [remote, setRemote] = useState<
    { book_id: string; title?: string; snippet?: string; chapter_index?: number }[]
  >([])
  const key = query.trim()
  useEffect(() => {
    if (!key || !server) return
    const ctrl = new AbortController()
    const id = setTimeout(
      () =>
        api(server, "search?q=" + encodeURIComponent(key), undefined, ctrl.signal)
          .then((items) => {
            setRemote(list(items, "hits"))
          })
          .catch(() => setRemote([])),
      240,
    )
    return () => {
      clearTimeout(id)
      ctrl.abort()
    }
  }, [key, server])
  const commands = [
    { label: "切换纸面", run: paper, Icon: Layers },
    { label: "导出笔记", run: download, Icon: Download },
    { label: "打开工作台", run: studio, Icon: Settings2 },
    { label: "导入本地书籍", run: pick, Icon: FilePlus2 },
  ].filter((x) => fuzzy(x.label, key))
  const results = library
    .filter((b) => fuzzy(b.title + b.author, key))
    .slice(0, 6)
    .map((b) => ({ label: b.title, meta: b.author, Icon: BookOpen, run: () => open(b) }))
  if (key) {
    for (const n of notes) {
      const b = library.find((b) => b.id === n.book)
      if (b && fuzzy(n.body + n.text, key))
        results.push({
          label: n.body || n.text,
          meta: "摘录",
          Icon: Highlighter,
          run: () => open(b, n.chapter, n.start),
        })
      if (results.length >= 9) break
    }
    outer: for (const b of library)
      for (const [i, c] of b.chapters.entries()) {
        for (const line of c.text.split("\n")) {
          const at = line.toLowerCase().indexOf(key.toLowerCase())
          if (at < 0 && !fuzzy(line, key)) continue
          results.push({
            label: line.slice(Math.max(0, at - 18)),
            meta: c.title,
            Icon: TextAlignStart,
            run: () => open(b, i, c.text.indexOf(line) + Math.max(0, at)),
          })
          if (results.length >= 13) break outer
          break
        }
      }
    for (const hit of remote) {
      const b = library.find((b) => b.remote === hit.book_id)
      if (b)
        results.push({
          label: hit.snippet || hit.title || b.title,
          meta: "服务器",
          Icon: BookOpen,
          run: () => open(b, hit.chapter_index),
        })
    }
  }
  const rows = [
    ...[...commands].map((c) => ({ ...c, meta: "指令" })),
    ...results,
    {
      label: key ? "问书 · " + key : "向当前书籍提问",
      meta: "问 AI",
      Icon: MessageCircle,
      run: () => ask(key),
    },
  ]
  return (
    <div
      className="dialog-back"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <section role="dialog" aria-label="命令栏" className="commands glass">
        <label>
          <Search size={21} />
          <input
            autoFocus
            value={query}
            placeholder="搜索书籍、正文、摘录，或输入指令…"
            onChange={(e) => {
              set(e.target.value)
              setRemote([])
              select(0)
            }}
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return
              if (e.key === "Enter") rows[index]?.run()
              if (["ArrowUp", "ArrowDown"].includes(e.key)) {
                e.preventDefault()
                const next = (index + (e.key === "ArrowUp" ? -1 : 1) + rows.length) % rows.length
                select(next)
                document.getElementById("option-" + next)?.scrollIntoView({ block: "nearest" })
              }
            }}
          />
          <button onClick={close}>
            <kbd>esc</kbd>
          </button>
        </label>
        <div>
          {rows.map(({ label, run, meta, Icon }, i) => (
            <button
              id={"option-" + i}
              key={i}
              onMouseMove={() => select(i)}
              data-active={index === i}
              onClick={run}
            >
              <Icon size={18} />
              <span className="truncate">{label}</span>
              <small className="truncate">{meta}</small>
              {i === index && <CornerDownLeft size={14} />}
            </button>
          ))}
        </div>
      </section>
    </div>
  )
}

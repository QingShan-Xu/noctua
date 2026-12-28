import { inkKeys, inks } from "../lib/optics"
import { QuoteCard } from "../components/QuoteCard"
import { useState, type ReactNode } from "react"
import {
  ArrowRight,
  ArrowUpRight,
  BookOpen,
  ChevronRight,
  Download,
  Image,
  Plus,
  Search,
  Trash2,
  X,
} from "lucide-react"
import { Cover, tint } from "../components/Optics"
import { dateKey, exportNotes, initial, type Book, type Note, type Place } from "../lib/model"
import type { Data } from "../lib/store"

export function Sheet({
  title,
  children,
  close,
  left = false,
}: {
  title: string
  children: ReactNode
  close: () => void
  left?: boolean
}) {
  return (
    <div
      className={"shade " + (left ? "left" : "")}
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <aside role="dialog" aria-modal="true" aria-label={title} className="sheet">
        <div className="flex items-center justify-between mb-7">
          <h2>{title}</h2>
          <button className="icon" title="关闭" onClick={close}>
            <X size={19} />
          </button>
        </div>
        {children}
      </aside>
    </div>
  )
}
type Common = { library: Book[]; data: Data; open: (book: Book, chapter?: number, offset?: number) => void }
type ShelfProps = Common & { pick: () => void; detail: (book: Book) => void }
export function Now({
  library,
  data,
  book,
  open,
  pick,
  detail,
  all,
}: { book: Book; all: () => void } & ShelfProps) {
  const place = data.places[book.id] || initial
  return (
    <div className="space">
      <div className="space-title">
        <h1>正在读</h1>
      </div>
      <section className="current" style={tint(book)}>
        <button title={"阅读 " + book.title} className="main-cover" onClick={() => open(book)}>
          <Cover book={book} />
        </button>
        <div className="current-copy">
          <button className="text-left" onClick={() => detail(book)}>
            <h2>{book.title}</h2>
          </button>
          <p>{book.author}</p>
          <div className="progress">
            <div className="flex items-center justify-between gap-4">
              <span className="truncate">{book.chapters[place.chapter]?.title}</span>
              {place.percent}%
            </div>
            <div>
              <span style={{ width: place.percent + "%" }} />
            </div>
          </div>
          <button className="btn primary" onClick={() => open(book)}>
            {data.places[book.id] ? "继续阅读" : "开始阅读"}
            <ArrowRight size={17} />
          </button>
        </div>
      </section>
      <div className="flex justify-between items-center mt-12 mb-6">
        <h3>我的藏书</h3>
        <button className="muted inline-flex items-center gap-1" onClick={all}>
          全部书库 <ChevronRight size={15} />
        </button>
      </div>
      <div className="mini-list grid sm:grid-cols-2 lg:grid-cols-3">
        {library
          .filter((b) => b !== book)
          .concat(book)
          .slice(0, 2)
          .map((b) => (
            <button className="mini flex items-center text-left" key={b.id} onClick={() => detail(b)}>
              <div>
                <Cover book={b} />
              </div>
              <div className="min-w-0">
                <h4 className="truncate">{b.title}</h4>
                <p>{b.author}</p>
              </div>
            </button>
          ))}
        <button className="add-book flex items-center justify-center gap-2" onClick={pick}>
          <Plus size={17} /> 导入本地书籍
        </button>
      </div>
    </div>
  )
}
export function Library({ library, data, pick, detail }: ShelfProps) {
  const [query, search] = useState(""),
    [filter, set] = useState("")
  const groups = [...new Set(library.flatMap((b) => [b.source, ...(b.collections ?? [])]))]
  const items = library.filter(
    (b) =>
      (b.title + " " + b.author).toLowerCase().includes(query.trim().toLowerCase()) &&
      (!filter ||
        filter === b.source ||
        b.collections?.includes(filter) ||
        (filter === "最近读过" && data.places[b.id])),
  )
  return (
    <div className="space">
      <div className="space-title">
        <h1>书库</h1>
        <button className="btn primary" onClick={pick}>
          <Plus size={18} />
          导入书籍
        </button>
      </div>
      <div className="library-search flex items-center justify-between gap-4">
        <select aria-label="馆藏筛选" value={filter} onChange={(e) => set(e.target.value)}>
          <option value="">全部藏书</option>
          <option>最近读过</option>
          {groups.map((g) => (
            <option key={g}>{g}</option>
          ))}
        </select>
        <label className="search-field">
          <Search size={16} />
          <input
            type="search"
            placeholder="搜索书名或作者"
            value={query}
            onChange={(e) => search(e.target.value)}
          />
        </label>
      </div>
      <div className="gallery">
        {items.map((b) => (
          <button className="tile" key={b.id} onClick={() => detail(b)}>
            <Cover book={b} />
            <h4>{b.title}</h4>
            <p>{b.author}</p>
          </button>
        ))}
      </div>
      {!items.length && <p className="muted my-10 text-center">没有找到这本书</p>}
      <button className="drop-info" onClick={pick}>
        <Plus size={18} />
        拖放或选择 EPUB、TXT、Markdown 文件
      </button>
    </div>
  )
}
export function Detail({
  book,
  place,
  read,
  close,
}: {
  book: Book
  place?: Place
  read: () => void
  close: () => void
}) {
  return (
    <Sheet title="书籍详情" close={close}>
      <div className="detail" style={tint(book)}>
        <div>
          <Cover book={book} />
        </div>
        <h2>{book.title}</h2>
        <p>{book.author}</p>
        <button className="btn primary" onClick={read}>
          <BookOpen size={16} />
          {place ? "继续阅读" : "开始阅读"}
        </button>
      </div>
      <div className="row">
        馆藏<span>{book.source}</span>
      </div>
      <div className="row">
        格式<span>{book.formats.join("　")}</span>
      </div>
      <div className="row">
        章节
        <span>
          {book.chapters.length} {book.id === "pride" ? "章 · 节选" : "篇"}
        </span>
      </div>
      {place && (
        <div className="row">
          上次读到
          <span>
            {book.chapters[place.chapter]?.title} · {place.percent}%
          </span>
        </div>
      )}
    </Sheet>
  )
}
export function Thoughts({
  library,
  data,
  open,
  remove,
  close,
  preview,
  card,
}: Common & { remove: (n: Note) => void; close: () => void; preview?: Note; card: (n: Note) => void }) {
  const [id, book] = useState(""),
    [color, set] = useState("")
  const notes = data.notes.filter(
    (n) => (!id || n.book === id) && (!color || n.color === color) && library.some((b) => b.id === n.book),
  )
  const samples = notes.filter((n) => n.sample).length
  const days = Array.from({ length: 7 }, (_, i) => {
    const date = new Date()
    date.setDate(date.getDate() - 6 + i)
    return { label: "日一二三四五六"[date.getDay()], value: data.seconds[dateKey(date)] || 0 }
  })
  const seconds = days.reduce((a, d) => a + d.value, 0)
  return (
    <div className="space">
      <div className="space-title">
        <h1>思绪</h1>
        <div className="flex gap-2">
          <button className="btn" onClick={() => exportNotes(notes, library)}>
            <Download size={15} /> Markdown
          </button>
          <button className="btn" onClick={() => exportNotes(notes, library, true)}>
            JSON
          </button>
        </div>
      </div>
      <div className="thoughts-grid">
        <main>
          <div className="filters flex items-center justify-between">
            <select value={id} aria-label="书籍筛选" onChange={(e) => book(e.target.value)}>
              <option value="">全部书籍</option>
              {library.map((b) => (
                <option key={b.id} value={b.id}>
                  {b.title}
                </option>
              ))}
            </select>
            <div className="flex items-center gap-3">
              {inkKeys.map((key) => (
                <button
                  key={key}
                  className="color"
                  title={inks[key].name}
                  style={{ background: inks[key].hex }}
                  aria-pressed={color === key}
                  onClick={() => set(color === key ? "" : key)}
                />
              ))}
            </div>
          </div>
          {notes.map((n) => {
            const b = library.find((v) => v.id === n.book)!
            return (
              <article className="entry" key={n.id}>
                <button className="quote" onClick={() => open(b, n.chapter, n.start)}>
                  <span style={{ background: inks[n.color].hex }} />
                  {n.text}
                </button>
                {n.body && <p>{n.body}</p>}
                <div className="byline flex items-center">
                  <button onClick={() => open(b, n.chapter, n.start)}>
                    {b.title}　·　{b.chapters[n.chapter]?.title} <ArrowUpRight size={13} />
                  </button>
                  {n.sample && <small>示例</small>}
                  <button className="icon ml-auto" title="生成书摘卡片" onClick={() => card(n)}>
                    <Image size={17} />
                  </button>
                  <button className="icon" title="移除" onClick={() => remove(n)}>
                    <Trash2 size={16} />
                  </button>
                </div>
              </article>
            )
          })}
          {!notes.length && <p className="muted my-10">暂无摘录。阅读时选中文字，即可划线或写下想法。</p>}
        </main>
        <aside className="rhythm">
          <h3>阅读节奏</h3>
          <p>最近七天</p>
          <div>
            <strong>{seconds < 60 ? seconds : Math.floor(seconds / 60)}</strong>{" "}
            {seconds < 60 ? "秒" : "分钟"}
          </div>
          <div className="week flex justify-between">
            {days.map((d) => (
              <div key={d.label} title={d.value + " 秒"}>
                <div>
                  <i
                    style={{
                      height:
                        Math.max(
                          2,
                          Math.round((100 * d.value) / Math.max(60, ...days.map((x) => x.value))),
                        ) + "%",
                    }}
                  />
                </div>
                {d.label}
              </div>
            ))}
          </div>
          <div className="row" aria-live="polite">
            <div>我的摘录 {notes.length - samples} 条</div>
            {samples > 0 && <span>示例 {samples} 条</span>}
          </div>
        </aside>
      </div>
      {preview && (
        <Sheet title="书摘卡片" close={close}>
          <QuoteCard note={preview} book={library.find((b) => b.id === preview.book)!} />
        </Sheet>
      )}
    </div>
  )
}

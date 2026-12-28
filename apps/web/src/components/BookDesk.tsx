import { useState, useEffect, useRef } from "react"
import {
  Bookmark as BookmarkIcon,
  ChevronRight,
  Columns2,
  Feather,
  Headphones,
  Menu,
  Moon,
  Search,
  Sparkles,
  Sun,
  X,
} from "lucide-react"
import { Cover, PaperPicker } from "./Optics"
import { papers } from "../lib/optics"
import type { Book, Note } from "../lib/model"
import type { Bookmark, Preferences } from "../lib/store"

export function TitleSpread({ book, total, start }: { book: Book; total: number; start: () => void }) {
  const excerpt = book.chapters[0].text
  return (
    <div className="title-spread">
      <div className="title-left">
        <div className="title-art">
          <Cover book={book} />
        </div>
        <h1>{book.title}</h1>
        <p>{book.author}</p>
        <dl>
          <div>
            <dt>章节</dt>
            <dd>{book.chapters.length}</dd>
          </div>
          <div>
            <dt>字数</dt>
            <dd>{total.toLocaleString("zh-CN")}</dd>
          </div>
          <div>
            <dt>格式</dt>
            <dd>{book.formats.join(" · ")}</dd>
          </div>
        </dl>
      </div>
      <section>
        <h2>{book.description ? "内容简介" : "开篇试读"}</h2>
        <p>{book.description || excerpt.slice(0, 300) + (excerpt.length > 300 ? "…" : "")}</p>
      </section>
      <button className="page-btn title-start" onClick={start}>
        开始阅读 <ChevronRight size={15} />
      </button>
    </div>
  )
}

export function Rail({
  toc,
  ask,
  notes,
  listen,
  mode,
  settings,
  paper,
  dark,
  readingMode,
}: {
  toc: () => void
  ask: () => void
  notes: () => void
  listen: () => void
  mode: () => void
  settings: () => void
  paper: () => void
  dark: boolean
  readingMode: Preferences["mode"]
}) {
  const next = readingMode === "dual" ? "单栏滚动" : readingMode === "scroll" ? "典籍竖排" : "双页阅读"
  const actions = [
    { title: "目录", icon: <Menu />, click: toc },
    { title: "AI 问书", icon: <Sparkles />, click: ask },
    { title: "笔记", icon: <Feather />, click: notes },
    { title: "听书", icon: <Headphones />, click: listen },
    { title: "单/双栏/竖排", tip: next, icon: <Columns2 />, click: mode },
    { title: "排版设置", icon: <span>A</span>, click: settings },
    { title: "纸面/深浅色", icon: dark ? <Sun /> : <Moon />, click: paper },
  ]
  return (
    <aside className="book-rail" aria-label="阅读工具">
      {actions.map((a) => (
        <button
          className="glass"
          key={a.title}
          title={a.title}
          aria-label={a.title}
          data-tip={a.tip ?? a.title}
          onClick={a.click}
        >
          {a.icon}
        </button>
      ))}
    </aside>
  )
}
export function PaperMenu({
  value,
  change,
  close,
}: {
  value: number
  change: (id: number) => void
  close: () => void
}) {
  const dark = value === 2 || value === 3
  return (
    <div
      className="desk-mask clear-mask"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <section className="paper-menu" role="dialog" aria-label="阅读纸面">
        <div className="flex items-center justify-between mb-4">
          阅读纸面
          <button className="flex items-center gap-1" onClick={() => change(dark ? 0 : 2)}>
            {dark ? <Sun size={16} /> : <Moon size={16} />}
            {dark ? "浅色" : "深色"}
          </button>
        </div>
        <PaperPicker
          value={value}
          change={change}
          full
          options={papers.map((p) => ({
            ...p,
            name: p.id === 0 ? "晴空白" : p.id === 1 ? "象牙黄" : p.name,
          }))}
        />
      </section>
    </div>
  )
}

type IndexProps = {
  book: Book
  chapter: number
  offset: number
  bookmarks: Bookmark[]
  bookmark: (b: Bookmark) => void
  notes: Note[]
  jump: (i: number, offset?: number) => void
  close: () => void
  recap: () => void
  titlePage: () => void
  notebook: boolean
  intro: boolean
}
export function BookIndex({
  book,
  chapter,
  offset,
  bookmarks,
  bookmark,
  notes,
  jump,
  close,
  recap,
  titlePage,
  notebook,
  intro,
}: IndexProps) {
  const [query, search] = useState("")
  const [tab, select] = useState(notebook ? "笔记" : "目录")
  const active = useRef<HTMLButtonElement>(null)
  const key = query.toLowerCase().trim()
  const marks = bookmarks.filter((b) => b.book === book.id && book.chapters[b.chapter])
  const entries = notes.filter((n) => n.book === book.id && !n.sample)
  const marked = marks.some((b) => b.chapter === chapter && b.offset === offset)
  useEffect(() => {
    if (!key) active.current?.scrollIntoView({ block: "nearest" })
  }, [key, tab])
  function results() {
    const rows = []
    for (const [i, c] of book.chapters.entries()) {
      const body = c.text.toLowerCase()
      let at = body.indexOf(key)
      if (c.title.toLowerCase().includes(key))
        rows.push(
          <button key={i} onClick={() => jump(i)}>
            {c.title}
          </button>,
        )
      while (at >= 0 && rows.length < 100) {
        const start = at
        rows.push(
          <button key={i + "-" + at} onClick={() => jump(i, start)}>
            <small>{c.title}</small>
            {c.text.slice(Math.max(0, at - 16), at)}
            <b>{c.text.slice(at, at + key.length)}</b>
            {c.text.slice(at + key.length, at + key.length + 26)}
          </button>,
        )
        at = body.indexOf(key, at + key.length)
      }
      if (rows.length >= 100) break
    }
    return rows.length ? rows : <p>未找到匹配的段落</p>
  }
  return (
    <div
      className="desk-mask"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) close()
      }}
    >
      <aside className="sheet book-index" role="dialog" aria-label="书内目录">
        <div className="index-head">
          <label>
            <Search size={17} />
            <input
              type="search"
              aria-label="书内搜索"
              placeholder="搜索本书"
              value={query}
              onChange={(e) => search(e.target.value)}
            />
          </label>
          <button title="关闭" className="icon" onClick={close}>
            <X size={18} />
          </button>
        </div>
        <button className="index-book" onClick={titlePage}>
          <div>
            <Cover book={book} />
          </div>
          <div>
            <h2>{book.title}</h2>
            <p>{book.author}</p>
          </div>
        </button>
        <div className="index-tabs">
          {["目录", "书签", "笔记"].map((t) => (
            <button
              key={t}
              aria-pressed={!key && t === tab}
              onClick={() => {
                search("")
                select(t)
              }}
            >
              {t}
            </button>
          ))}
          <button onClick={recap}>前情提要</button>
        </div>
        <div className="index-list">
          {key ? (
            results()
          ) : tab === "目录" ? (
            <>
              <button aria-current={intro} onClick={titlePage}>
                扉页
              </button>
              {book.chapters.map((c, i) => (
                <div className="index-chapter" key={i}>
                  <button
                    ref={!intro && i === chapter ? active : undefined}
                    aria-current={!intro && i === chapter}
                    onClick={() => jump(i)}
                  >
                    {c.title}
                  </button>
                  {!intro && i === chapter && (
                    <button
                      className="index-save"
                      aria-pressed={marked}
                      onClick={() => bookmark({ book: book.id, chapter, offset })}
                    >
                      {marked ? "已加书签" : "+ 书签"}
                    </button>
                  )}
                </div>
              ))}
            </>
          ) : tab === "书签" ? (
            <>
              {!marks.length && <p>在目录中为当前页添加书签</p>}
              {marks.map((b) => (
                <div className="index-chapter" key={b.chapter + "-" + b.offset}>
                  <button onClick={() => jump(b.chapter, b.offset)}>
                    <small>{book.chapters[b.chapter].title}</small>
                    {book.chapters[b.chapter].text.slice(b.offset, b.offset + 32)}…
                  </button>
                  <button className="index-save" title="移除书签" onClick={() => bookmark(b)}>
                    <BookmarkIcon fill="currentColor" size={16} />
                  </button>
                </div>
              ))}
            </>
          ) : (
            <>
              {!entries.length && <p>选中文字后，点击「划线」或「想法」记下书摘。</p>}
              {entries.map((n) => (
                <button key={n.id} onClick={() => jump(n.chapter, n.start)}>
                  <small>{book.chapters[n.chapter]?.title}</small>
                  {n.text}
                  {n.body && <p>{n.body}</p>}
                </button>
              ))}
            </>
          )}
        </div>
      </aside>
    </div>
  )
}

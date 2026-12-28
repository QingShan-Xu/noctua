import { useEffect, useState } from "react"
import {
  ArrowUpRight,
  BookOpen,
  Check,
  ChevronLeft,
  ChevronRight,
  Compass,
  Download,
  Search,
} from "lucide-react"
import {
  fetchBook,
  PluginAuthRequiredError,
  plugins,
  type InstalledPlugin,
  type RemoteBook,
  type SourceBook,
} from "../lib/server"
import type { Book } from "../lib/model"
import PluginFrameModal from "./PluginFrameModal"
import { Sheet } from "./Spaces"

type Props = {
  server: string
  sources: InstalledPlugin[]
  refresh: () => void
  add: (book: Book) => Promise<void>
  open: (book: Book) => void
}
type Category = { name: string; url: string }
type Feed = { query: string; category: string; page: number }
type Operation = { key: string; run: () => Promise<void> }

function Jacket({ book }: { book: SourceBook }) {
  const [failed, fail] = useState(false)
  const palette = ["#315f5a", "#485d73", "#955043", "#71566d", "#35557a", "#4e455e", "#986136", "#324858"]
  const tint =
    palette[Array.from(book.title).reduce((n, c) => (31 * n + c.charCodeAt(0)) >>> 0, 0) % palette.length]
  return (
    <div className="shelf-cover" aria-hidden="true">
      <div className="cover source-cover" style={{ backgroundColor: tint }}>
        {book.cover_url?.startsWith("https://") && !failed ? (
          <img
            src={book.cover_url}
            loading="lazy"
            alt=""
            referrerPolicy="no-referrer"
            onError={() => fail(true)}
          />
        ) : (
          <>
            <strong>{book.title}</strong>
            <svg
              viewBox="0 0 120 68"
              fill="none"
              stroke="currentColor"
              strokeWidth=".65"
              aria-hidden="true"
            >
              {Array.from({ length: 9 }, (_, i) => (
                <ellipse
                  key={i}
                  cx="60"
                  cy="34"
                  rx="34"
                  ry="12"
                  transform={"rotate(" + 20 * i + " 60 34)"}
                />
              ))}
            </svg>
            <span>{book.authors?.join("、")}</span>
          </>
        )}
      </div>
    </div>
  )
}

function description(book: SourceBook) {
  const size = book.tags?.find((tag) => /^\s*[\d.,]+\s*[kmgt]?i?b\s*$/i.test(tag))
  return [book.format?.toUpperCase(), size || book.word_count].filter(Boolean).join("  ·  ")
}

export default function SourceBrowser(props: Props) {
  const [selected, choose] = useState("")
  const source = props.sources.find((p) => p.manifest.id === selected) ?? props.sources[0]
  if (!source) return null
  return <SourceResults key={source.manifest.id} {...props} source={source} choose={choose} />
}

function SourceResults({
  server,
  sources,
  source,
  choose,
  add,
  open,
  refresh,
}: Props & { source: InstalledPlugin; choose: (id: string) => void }) {
  const client = plugins(server)
  const { manifest, methods, has_ui } = source
  const { id } = manifest
  const [term, edit] = useState("")
  const [categories, setCategories] = useState<Category[]>([])
  const [feed, setFeed] = useState<Feed>()
  const [books, setBooks] = useState<SourceBook[]>([])
  const [detail, inspect] = useState<SourceBook>()
  // After the server has imported a file, a failed chapter fetch must never
  // spend another download. Keep opaque references only in this source session.
  const [acquired, store] = useState(new Map<string, { remote: RemoteBook; local?: Book }>())
  const [busy, setBusy] = useState("")
  const [error, report] = useState("")
  const [frame, show] = useState<{ pending?: Operation }>()
  const closeDetail = () => {
    inspect(undefined)
    report("")
  }
  useEffect(() => {
    if (!detail || frame) return
    const key = (e: KeyboardEvent) => {
      if (e.key === "Escape") closeDetail()
    }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  }, [detail, frame])

  async function perform(op: Operation, retried = false) {
    report("")
    setBusy(op.key)
    try {
      await op.run()
    } catch (e) {
      if (e instanceof PluginAuthRequiredError && e.pluginId === id && has_ui && !retried) {
        show({ pending: op })
      } else report(e instanceof Error ? e.message : "无法连接书源")
    } finally {
      setBusy("")
    }
  }
  function browse(query: string, category = "", page = 1) {
    perform({
      key: "browse",
      run: async () => {
        if (!query && !category && methods?.includes("categories") && !categories.length) {
          const data = await client.call(id, "categories", [])
          if (Array.isArray(data)) {
            const choices = data.filter((c) => typeof c?.name === "string" && typeof c.url === "string")
            setCategories(choices)
            category = choices[0]?.url ?? ""
          }
        }
        const items = query
          ? await client.search(id, query, page)
          : await client.discover(id, category, page)
        setBooks(items ?? [])
        setFeed({ query, category, page })
      },
    })
  }
  function showDetail(book: SourceBook) {
    perform({
      key: "detail",
      run: async () => {
        const result = methods?.includes("getDetail") ? await client.detail(id, book.book_url) : book
        inspect({ ...book, ...result, book_url: book.book_url })
      },
    })
  }
  function action(book: SourceBook) {
    const ref = book.book_url
    const record = acquired.get(ref)
    const cached = record?.local
    if (cached)
      return (
        <button className="plugin-action primary" onClick={() => open(cached)}>
          <BookOpen size={15} />
          开始阅读
        </button>
      )
    return (
      <button
        className="plugin-action"
        disabled={!!busy || !ref}
        onClick={() =>
          perform({
            key: "acquire:" + ref,
            run: async () => {
              const remote = record?.remote ?? (await client.acquire(id, ref))
              if (!record) store((current) => new Map(current).set(ref, { remote }))
              const local = await fetchBook(server, remote).catch(() => undefined)
              if (!local) throw Error("已入库，暂时无法读取章节。请稍后重新加载正文。")
              await add(local)
              store((current) => new Map(current).set(ref, { remote, local }))
              inspect(undefined)
            },
          })
        }
      >
        {record ? <BookOpen size={15} /> : <Download size={15} />}
        {record ? (busy ? "加载中…" : "加载正文") : busy === "acquire:" + ref ? "下载中…" : "下载入库"}
      </button>
    )
  }
  const errorLine = error && (
    <p className="source-error" role="alert">
      {error}
    </p>
  )
  return (
    <section className="desk-shelf source-browser" aria-label="书源">
      <div className="source-tools">
        <select aria-label="选择书源" disabled={!!busy} value={id} onChange={(e) => choose(e.target.value)}>
          {sources.map((s) => (
            <option key={s.manifest.id} value={s.manifest.id}>
              {s.manifest.name}
            </option>
          ))}
        </select>
        <form
          role="search"
          onSubmit={(e) => {
            e.preventDefault()
            if (term.trim() && !busy) browse(term.trim())
          }}
        >
          <Search size={18} />
          <input
            type="search"
            aria-label="书源搜索"
            placeholder="搜索书名、作者或关键词"
            required
            value={term}
            onChange={(e) => edit(e.target.value)}
          />
          <button className="plugin-action primary" disabled={!!busy || !term.trim()}>
            搜索
          </button>
        </form>
        {methods?.includes("discover") && (
          <button
            className="plugin-action"
            disabled={!!busy}
            onClick={() => {
              edit("")
              browse("", categories[0]?.url)
            }}
          >
            <Compass size={17} />
            发现
          </button>
        )}
        {has_ui && (
          <button className="source-ui" disabled={!!busy} onClick={() => show({})}>
            打开插件界面
            <ArrowUpRight size={15} />
          </button>
        )}
      </div>
      {feed && !feed.query && categories.length > 0 && (
        <div className="source-categories">
          {categories.map((c) => (
            <button
              disabled={!!busy}
              aria-pressed={feed.category === c.url}
              key={c.url}
              onClick={() => browse("", c.url)}
            >
              {c.name}
            </button>
          ))}
        </div>
      )}
      {!detail && errorLine}
      {busy === "browse" ? (
        <p role="status">正在查找图书…</p>
      ) : feed ? (
        <div className="source-results">
          <h1>
            {feed.query ? "搜索结果" : "发现好书"} <small>{books.length} 本</small>
          </h1>
          <div className="shelf-grid">
            {books.map((book, i) => (
              <article className="shelf-card" key={book.book_url + ":" + i}>
                <button className="tile" disabled={!!busy} onClick={() => showDetail(book)}>
                  <Jacket book={book} />
                  <h2 className="truncate">{book.title}</h2>
                  <p className="truncate">{book.authors?.join("、") || "佚名"}</p>
                  <small>
                    {description(book)}
                    {acquired.has(book.book_url) && (
                      <span>
                        <Check size={14} />
                        已入库
                      </span>
                    )}
                  </small>
                </button>
                <div className="source-actions">
                  <button disabled={!!busy} onClick={() => showDetail(book)}>
                    详情
                  </button>
                  {action(book)}
                </div>
              </article>
            ))}
          </div>
          {!books.length && (
            <p>{feed.page === 1 ? "没有找到图书，请尝试其他关键词。" : "本页暂无更多图书。"}</p>
          )}
          <nav aria-label="书源翻页">
            <button
              title="上一页"
              disabled={!!busy || feed.page === 1}
              onClick={() => browse(feed.query, feed.category, feed.page - 1)}
            >
              <ChevronLeft size={17} />
            </button>
            第 {feed.page} 页
            <button
              title="下一页"
              disabled={!!busy || !books.length}
              onClick={() => browse(feed.query, feed.category, feed.page + 1)}
            >
              <ChevronRight size={17} />
            </button>
          </nav>
        </div>
      ) : (
        !error && (
          <div className="source-empty">
            <BookOpen size={30} />
            <h1>探索书源</h1>
            <p>在 {manifest.name} 中查找图书，下载后即可在书架上阅读。</p>
          </div>
        )
      )}
      {detail && (
        <Sheet title="图书详情" close={closeDetail}>
          <div className="source-detail">
            <Jacket book={detail} />
            <h3>{detail.title}</h3>
            <p>{detail.authors?.join("、")}</p>
            <p>{description(detail)}</p>
            {action(detail)}
            {errorLine}
            <p>{detail.description || "暂无简介"}</p>
          </div>
        </Sheet>
      )}
      {frame && (
        <PluginFrameModal
          server={server}
          plugin={source}
          close={() => show(undefined)}
          onAuth={(retry) => {
            show(undefined)
            refresh()
            if (retry && frame.pending) perform(frame.pending, true)
          }}
        />
      )}
    </section>
  )
}

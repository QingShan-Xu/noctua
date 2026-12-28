import { useState, useSyncExternalStore } from "react"
import { Ellipsis, Plus, Search, Upload } from "lucide-react"
import type { Book } from "../lib/model"
import type { Data } from "../lib/store"
import { Brand, Cover, Theme } from "./Optics"

const desktopQuery = "(min-width: 1024px)"
function subscribe(onChange: () => void) {
  const media = window.matchMedia(desktopQuery)
  media.addEventListener("change", onChange)
  return () => media.removeEventListener("change", onChange)
}
export const useDesktop = () =>
  useSyncExternalStore(
    subscribe,
    () => window.matchMedia(desktopQuery).matches,
    () => false,
  )

type Navigation = { visit: (space: number) => void; studio: () => void; pick?: () => void; space?: number }
export function DesktopNav({ visit, studio, pick, space }: Navigation) {
  return (
    <nav className="desk-nav" aria-label="主导航">
      {["首页", "书架", "思绪"].map((label, i) => (
        <button key={label} aria-current={space === i ? "page" : undefined} onClick={() => visit(i)}>
          {label}
        </button>
      ))}
      {pick && <button onClick={pick}>导入</button>}
      <button title="打开工作台" onClick={studio}>
        工作台
      </button>
      {pick && <Theme />}
    </nav>
  )
}

type Props = Navigation & {
  space: number
  hasSources: boolean
  library: Book[]
  data: Data
  pick: () => void
  commands: () => void
  detail: (b: Book) => void
  read: (b: Book) => void
}
const tabs = [
  [3, "正在读"],
  [1, "全部藏书"],
  [4, "文学经典"],
  [2, "思绪"],
] as const
export function Shelf({
  hasSources,
  space,
  visit,
  studio,
  library,
  data,
  pick,
  commands,
  detail,
  read,
}: Props) {
  const [filter, group] = useState(""),
    [query, search] = useState("")
  const sources = [...new Set(library.flatMap((b) => [b.source, ...(b.collections ?? [])]))]
  const items = library.filter((b) => {
    if (space === 3) return !!data.places[b.id] && data.places[b.id].percent < 100
    if (space === 4) return b.source === "示例藏书" || b.collections?.includes("文学经典")
    if (space !== 1) return true
    return (
      (b.title + " " + b.author).toLowerCase().includes(query.toLowerCase().trim()) &&
      (!filter ||
        filter === b.source ||
        b.collections?.includes(filter) ||
        (filter === "最近读过" && data.places[b.id]))
    )
  })
  if (space === 0 || space === 3)
    items.sort((a, b) => Number(b.id === data.current) - Number(a.id === data.current))
  return (
    <>
      <header className={space === 5 ? "shelf-head source-head" : "shelf-head"}>
        <DesktopNav {...{ visit, studio, pick, space }} />
        <Brand href="/app" />
        {space !== 5 && (
          <button className="shelf-omni" onClick={commands} title="搜索与命令">
            <Search size={21} />
            搜索书名、作者、正文或笔记<kbd>⌘ K</kbd>
          </button>
        )}
        <div className="shelf-pills" role="tablist" aria-label="快速筛选">
          {tabs.map(([index, name]) => (
            <button
              key={index}
              role="tab"
              aria-selected={(space === 0 ? 1 : space) === index}
              onClick={() => visit(index)}
            >
              {name}
            </button>
          ))}
          {hasSources && (
            <button role="tab" aria-selected={space === 5} onClick={() => visit(5)}>
              书源
            </button>
          )}
        </div>
      </header>
      {space !== 5 && (
        <section className="desk-shelf">
          <div className="shelf-heading">
            <h1>{["我的书架", "全部藏书", "", "正在读", "文学经典"][space]}</h1>
            <span>{items.length} 本</span>
            {space === 1 ? (
              <div className="shelf-filter">
                <select aria-label="馆藏筛选" value={filter} onChange={(e) => group(e.target.value)}>
                  <option value="">全部馆藏</option>
                  <option>最近读过</option>
                  {sources.map((s) => (
                    <option key={s}>{s}</option>
                  ))}
                </select>
                <label>
                  <Search size={16} />
                  <input
                    value={query}
                    type="search"
                    placeholder="搜索书名或作者"
                    onChange={(e) => search(e.target.value)}
                  />
                </label>
              </div>
            ) : (
              <button onClick={pick}>
                <Plus size={17} />
                导入书籍
              </button>
            )}
          </div>
          <div className="shelf-grid">
            {items.map((b) => {
              const place = data.places[b.id]
              return (
                <article key={b.id} className="shelf-card">
                  <button className="tile" onClick={() => read(b)} title={"阅读 " + b.title}>
                    <div className="shelf-cover">
                      <Cover book={b} />
                    </div>
                    <h2 className="truncate">{b.title}</h2>
                    <p className="truncate">{b.author}</p>
                    <small>
                      {place
                        ? place.percent === 100
                          ? "已读完"
                          : "继续阅读 · " + place.percent + "%"
                        : b.source === "示例藏书"
                          ? "文学经典"
                          : b.formats.join(" · ")}
                    </small>
                  </button>
                  <button
                    className="icon book-more"
                    title={"书籍详情 · " + b.title}
                    onClick={() => detail(b)}
                  >
                    <Ellipsis size={18} />
                  </button>
                </article>
              )
            })}
          </div>
          {!items.length && (
            <p className="empty-shelf">
              {space === 3 ? "还没有正在读的书。" : "没有找到匹配的书籍。"}
              <button onClick={() => visit(0)}>查看书架</button>
            </p>
          )}
          <button className="shelf-import" onClick={pick}>
            <Upload size={15} />
            拖放或选择 EPUB、TXT、Markdown 文件
          </button>
        </section>
      )}
    </>
  )
}

import { DesktopNav, Shelf, useDesktop } from "../components/Shelf"
import { useEffect, useLayoutEffect, useRef, useState } from "react"
import { BookOpen, LibraryBig, NotebookPen, Compass, Search, Settings2 } from "lucide-react"
import { papers } from "../lib/optics"
import { Brand, Theme } from "../components/Optics"
import { books, dateKey, exportNotes, initial, type Book, type Note, type Place } from "../lib/model"
import { defaults, restore, persist, saveBook } from "../lib/store"
import { importBook } from "../lib/importer"
import { authorize, fetchShelf, sendNote, type AI } from "../lib/server"
import { Detail, Library, Now, Thoughts } from "./Spaces"
import Commands from "./Commands"
import SourceBrowser from "./SourceBrowser"
import { useInstalledPlugins } from "./PluginManager"
import Studio from "./Studio"
import Reader from "./Reader"

type Overlay = "commands" | "studio" | { detail: Book } | { preview: Note }
export default function App() {
  const desktop = useDesktop()
  const [data, set] = useState(defaults),
    [library, update] = useState(books),
    [ready, load] = useState(false)
  const [space, visit] = useState(0),
    [overlay, display] = useState<Overlay>()
  const [session, read] = useState<{
    at: Place
    id: string
    question?: string
    intro: boolean
    tool?: string
  }>()
  const [online, status] = useState(false),
    [ai, setAI] = useState<AI>()
  const [drag, drop] = useState(false),
    [message, say] = useState("")
  const files = useRef<HTMLInputElement>(null),
    timer = useRef(0),
    attempt = useRef(0)
  const book = library.find((b) => b.id === data.current) ?? library[0]
  const close = () => display(undefined)
  const commands = () => display("commands")
  const studio = () => display("studio")
  function notify(message: string) {
    say(message)
    clearTimeout(timer.current)
    timer.current = window.setTimeout(() => say(""), 3100)
  }
  useEffect(() => {
    if ("serviceWorker" in navigator && import.meta.env.PROD)
      navigator.serviceWorker.register("/sw.js").catch(() => notify("离线缓存不可用"))
    restore()
      .then(([saved, local]) => {
        const params = new URLSearchParams(location.search)
        const sample = books.find((b) => b.id === params.get("book"))
        if (sample) {
          set({ ...saved, current: sample.id })
          read({
            intro: false,
            at: saved.places[sample.id] ?? initial,
            id: crypto.randomUUID(),
            tool: params.get("tool") ?? undefined,
          })
          history.replaceState(history.state, "", location.pathname)
        } else set(saved)
        update([...books, ...local])
        if (saved.server) connect(saved.server)
      })
      .catch(() => notify("未能打开 IndexedDB，本次阅读无法保存"))
      .finally(() => load(true))
  }, [])
  useLayoutEffect(() => {
    if (ready) persist(data).catch(() => notify("未能保存到本地，请检查存储空间"))
  }, [data, ready])
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if (document.querySelector(".plugin-frame[open]")) return
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault()
        if (overlay === "commands") close()
        else commands()
      }
      if (e.key === "Escape" && overlay) {
        e.preventDefault()
        close()
      }
    }
    window.addEventListener("keydown", key)
    return () => window.removeEventListener("keydown", key)
  }, [overlay])
  useEffect(() => {
    if (!session) return
    let start = Date.now()
    function record() {
      if (!start) return
      const duration = Math.round((Date.now() - start) / 1000)
      const day = dateKey()
      if (duration)
        set((d) => ({ ...d, seconds: { ...d.seconds, [day]: (d.seconds[day] || 0) + duration } }))
      start = 0
    }
    function visibility() {
      if (document.hidden) record()
      else start = Date.now()
    }
    document.addEventListener("visibilitychange", visibility)
    return () => {
      record()
      document.removeEventListener("visibilitychange", visibility)
    }
  }, [session])
  function open(b: Book, chapter?: number, offset = 0, question?: string, intro = false) {
    const at =
      chapter === undefined || !b.chapters[chapter]
        ? (data.places[b.id] ?? initial)
        : { ...initial, chapter, offset }
    close()
    set((d) => ({ ...d, current: b.id }))
    read({ intro, at: b.chapters[at.chapter] ? at : initial, id: crypto.randomUUID(), question })
  }
  function navigate(index: number) {
    read(undefined)
    close()
    visit(index)
  }
  function pick() {
    close()
    files.current?.click()
  }
  async function ingest(input: FileList) {
    const staged = library.slice()
    for (const file of Array.from(input)) {
      try {
        let b = await importBook(file, data.clean)
        const same = staged.find(
          (v) =>
            v.source === "本地导入" &&
            v.title === b.title &&
            (v.author === b.author || [v.author, b.author].includes("佚名")),
        )
        if (same)
          b = {
            ...same,
            author: same.author === "佚名" ? b.author : same.author,
            cover: same.cover ?? b.cover,
            formats: [...new Set([...same.formats, ...b.formats])],
          }
        await saveBook(b)
        if (same) staged.splice(staged.indexOf(same), 1)
        staged.unshift(b)
        update(staged.slice())
        visit(1)
        read(undefined)
        notify("已加入书库 · " + b.title)
      } catch (err) {
        notify(err instanceof Error ? err.message : "文件无法导入")
      }
    }
  }
  async function connect(url: string, token?: string) {
    authorize(url, token)
    const seq = ++attempt.current
    status(false)
    if (!url) {
      set((d) => ({ ...d, server: "" }))
      return true
    }
    try {
      const result = await fetchShelf(url)
      if (seq !== attempt.current) return false
      await Promise.all(result.books.map(saveBook))
      update((existing) => [
        ...existing.filter((b) => !result.books.some((v) => v.id === b.id)),
        ...result.books,
      ])
      set((d) => ({
        ...d,
        server: url,
        notes: [
          ...d.notes,
          ...result.notes.filter(
            (n) =>
              !d.notes.some(
                (v) =>
                  n.book === v.book && v.chapter === n.chapter && v.start === n.start && v.text === n.text,
              ),
          ),
        ],
      }))
      status(true)
      return true
    } catch {
      if (seq === attempt.current) authorize("")
      notify("服务不可用，已切换到离线书库")
      return false
    }
  }
  const server = online ? data.server : ""
  const installed = useInstalledPlugins(server)
  const sources = installed.items.filter(
    (p) => p.enabled && p.manifest.capabilities?.includes("content_source"),
  )
  useEffect(() => {
    if (space === 5 && !sources.length) visit(0)
  }, [space, sources.length])
  async function addRemote(b: Book) {
    await saveBook(b).catch(() => notify("已加入服务器书库，本机缓存失败，暂时无法离线阅读"))
    update((existing) => [b, ...existing.filter((v) => v.id !== b.id)])
  }
  const mode = desktop ? (data.prefs.desktopMode ?? "dual") : data.prefs.mode
  const prefs = {
    ...data.prefs,
    mode,
    face: mode === "vertical" ? 2 : data.prefs.face === 2 ? 0 : data.prefs.face,
  }
  const shared = { data, library, open, pick, detail: (detail: Book) => display({ detail }) }
  return (
    <div
      className={"workspace" + (desktop ? " desktop" : "")}
      onDragOver={(e) => {
        e.preventDefault()
        if (e.dataTransfer.types.includes("Files")) drop(true)
      }}
      onDragLeave={(e) => {
        if (!e.relatedTarget) drop(false)
      }}
      onDrop={(e) => {
        e.preventDefault()
        drop(false)
        close()
        ingest(e.dataTransfer.files)
      }}
    >
      <input
        ref={files}
        type="file"
        multiple
        accept=".epub,.txt,.md"
        hidden
        onChange={(e) => {
          if (e.target.files) ingest(e.target.files)
          e.target.value = ""
        }}
      />
      {session ? (
        <Reader
          key={session.id}
          book={book}
          start={session.at}
          question={session.question}
          blocked={!!overlay}
          prefs={prefs}
          desktop={desktop}
          intro={session.intro}
          tool={session.tool}
          navigate={navigate}
          bookmarks={data.bookmarks ?? []}
          bookmark={(mark) =>
            set((d) => {
              const existing = d.bookmarks ?? []
              const rest = existing.filter(
                (v) => v.book !== mark.book || v.chapter !== mark.chapter || v.offset !== mark.offset,
              )
              return { ...d, bookmarks: rest.length === existing.length ? [mark, ...rest] : rest }
            })
          }
          notes={data.notes}
          server={book.id.startsWith("server:" + server + ":") ? server : ""}
          ai={ai}
          exit={() => read(undefined)}
          commands={commands}
          configure={studio}
          save={(n) => {
            set((d) => ({ ...d, notes: [n, ...d.notes.filter((v) => v.id !== n.id)] }))
            if (server && book.id.startsWith("server:" + server + ":"))
              sendNote(server, book, n).catch(() => {
                status(false)
                notify("已保存在本地，服务器写入失败")
              })
          }}
          update={(changed) =>
            set((d) => ({
              ...d,
              prefs: desktop ? { ...changed, desktopMode: changed.mode, mode: d.prefs.mode } : changed,
            }))
          }
          progress={(p) => set((d) => ({ ...d, places: { ...d.places, [book.id]: p } }))}
        />
      ) : (
        <>
          {desktop ? (
            space === 2 ? (
              <header className="thoughts-head">
                <Brand href="/app" />
                <DesktopNav visit={navigate} space={space} studio={studio} pick={pick} />
              </header>
            ) : (
              <Shelf
                hasSources={!!sources.length}
                {...shared}
                studio={studio}
                visit={navigate}
                commands={commands}
                space={space}
                read={(b) => open(b, undefined, 0, undefined, !data.places[b.id])}
              />
            )
          ) : (
            <div className="app-header">
              <Brand />
              <nav>
                {[BookOpen, LibraryBig, NotebookPen].map((Icon, i) => (
                  <button key={i} aria-current={space === i} onClick={() => visit(i)}>
                    <Icon size={17} />
                    {["正在读", "书库", "思绪"][i]}
                  </button>
                ))}
                {sources.length > 0 && (
                  <button aria-current={space === 5} onClick={() => visit(5)}>
                    <Compass size={17} />
                    书源
                  </button>
                )}
              </nav>
              <div className="tools flex items-center">
                <button className="launch" title="搜索与命令" onClick={commands}>
                  <Search size={18} />
                  <kbd>⌘ K</kbd>
                </button>
                <Theme />
                <button className="icon" title="打开工作台" onClick={studio}>
                  <Settings2 size={19} />
                </button>
              </div>
            </div>
          )}
          {space === 5 ? (
            <SourceBrowser
              key={server}
              server={server}
              sources={sources}
              refresh={installed.refresh}
              add={addRemote}
              open={(b) => {
                visit(1)
                open(b)
              }}
            />
          ) : desktop && space !== 2 ? null : space === 0 || space === 3 ? (
            <Now {...shared} book={book} all={() => visit(1)} />
          ) : space === 1 || space === 4 ? (
            <Library {...shared} />
          ) : (
            <Thoughts
              {...shared}
              remove={(n) => set((d) => ({ ...d, notes: d.notes.filter((v) => n.id !== v.id) }))}
              close={close}
              preview={typeof overlay === "object" && "preview" in overlay ? overlay.preview : undefined}
              card={(preview) => display({ preview })}
            />
          )}
        </>
      )}
      {typeof overlay === "object" && "detail" in overlay && (
        <Detail
          book={overlay.detail}
          place={data.places[overlay.detail.id]}
          read={() => open(overlay.detail)}
          close={close}
        />
      )}
      {overlay === "studio" && (
        <Studio
          installed={installed}
          url={data.server}
          connected={online}
          connect={connect}
          clean={data.clean}
          toggle={() => set((d) => ({ ...d, clean: !d.clean }))}
          ai={ai}
          setAI={setAI}
          pick={pick}
          close={close}
        />
      )}
      {overlay === "commands" && (
        <Commands
          library={library}
          notes={data.notes}
          server={server}
          close={close}
          open={open}
          ask={(q) => open(book, undefined, 0, q)}
          studio={studio}
          pick={pick}
          paper={() => {
            const index = papers.findIndex((p) => p.id === data.prefs.paper)
            const paper = papers[(index + 1) % papers.length].id
            set((d) => ({ ...d, prefs: { ...d.prefs, paper } }))
            close()
            if (!session) open(book)
          }}
          download={() => {
            exportNotes(data.notes, library)
            close()
          }}
        />
      )}
      {drag && <div className="drop-overlay">松开以加入书库</div>}
      {message && (
        <div role="status" className="toast">
          {message}
        </div>
      )}
    </div>
  )
}

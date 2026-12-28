import { annotationStyle } from "./optics"
import { openDB } from "idb"
import { samples, type Book, type Note, type Place } from "./model"
export type Preferences = {
  desktopMode?: Preferences["mode"]
  paper: number
  face: number
  size: number
  line: number
  mode: "single" | "dual" | "scroll" | "vertical"
}
export type Bookmark = { book: string; chapter: number; offset: number }
export type Data = {
  bookmarks?: Bookmark[]
  current: string
  places: Record<string, Place>
  notes: Note[]
  seconds: Record<string, number>
  prefs: Preferences
  clean: boolean
  server: string
}
export const defaults: Data = {
  current: "dongpo",
  places: {},
  notes: samples,
  seconds: {},
  prefs: { paper: 0, face: 0, size: 20, line: 2, mode: "single" },
  clean: true,
  server: "",
}
const open = () =>
  openDB("noctua", 1, {
    upgrade(db) {
      db.createObjectStore("state")
      db.createObjectStore("library", { keyPath: "id" })
    },
  })
let db: ReturnType<typeof open>
const connect = () => (db ??= open())
// A reload can abort a pending IndexedDB commit. Keep the uncommitted snapshot
// in this tab only, and drop it as soon as IndexedDB confirms the transaction.
const recoveryKey = "noctua-pending"
let revision = 0
export async function restore(): Promise<[Data, Book[]]> {
  const conn = await connect()
  const saved = await conn.get("state", "data")
  const pending = sessionStorage.getItem(recoveryKey)
  const data: Data = pending ? JSON.parse(pending) : (saved ?? defaults)
  // Older notebooks had no stroke mode and used "rose" for coral.
  const notes = data.notes.map((n) => ({ ...n, ...annotationStyle(n.color, n.mode) }))
  return [{ ...data, notes }, await conn.getAll("library")]
}
export async function persist(data: Data) {
  const seq = ++revision
  try {
    sessionStorage.setItem(recoveryKey, JSON.stringify(data))
  } catch {
    // Large notebooks can exceed the tab quota. IndexedDB remains authoritative.
    sessionStorage.removeItem(recoveryKey)
  }
  await (await connect()).put("state", data, "data")
  if (revision === seq) sessionStorage.removeItem(recoveryKey)
}
export async function saveBook(book: Book) {
  await (await connect()).put("library", book)
}

import { classics } from "./classics"
import type { Ink, Stroke } from "./optics"
import austen from "./austen.json"
import { essays } from "./chinese"

export type Chapter = { title: string; text: string }
export type Book = {
  id: string
  title: string
  author: string
  formats: string[]
  chapters: Chapter[]
  source: "示例藏书" | "本地导入" | "服务器"
  tint: string
  description?: string
  cover?: string
  remote?: string
  collections?: string[]
}
export type Place = { chapter: number; offset: number; percent: number }
export type Quote = { book: string; chapter: number; start: number; end: number; text: string }
export type Note = Quote & { id: string; color: Ink; mode: Stroke; body: string; sample?: boolean }
export const books: Book[] = [
  {
    id: "dongpo",
    title: "东坡文选",
    author: "苏轼",
    formats: ["TXT"],
    chapters: essays,
    description:
      "壬戌之秋，苏轼与友人泛舟赤壁。清风、水波、明月，一场江上的夜游，慢慢转成关于时间与人生的问答。三个月后，他重返赤壁。水落石出，江山已换了模样。\n\n本选集收录前后《赤壁赋》《记承天寺夜游》《超然台记》与《喜雨亭记》。从黄州的月夜，到密州的高台，再到凤翔的一场春雨，苏轼将天地间的大问题，放回一次散步、一席谈话和一日的阴晴里。",
    source: "示例藏书",
    tint: "#327575",
  },
  {
    id: "pride",
    title: "Pride and Prejudice",
    author: "Jane Austen",
    formats: ["TXT"],
    chapters: austen,
    description:
      "The arrival of a wealthy young bachelor sets the Bennet household in motion. Elizabeth Bennet, quick to laugh and quick to judge, finds herself measuring the distance between a first impression and the truth.\n\nThese opening chapters of Jane Austen’s novel introduce a small society in which every dance, visit and overheard remark matters.",
    source: "示例藏书",
    tint: "#bf5236",
  },
  ...classics,
]
export const initial: Place = { chapter: 0, offset: 0, percent: 0 }
function example(index: number, chapter: number, text: string, color: Ink): Note {
  const book = books[index],
    start = book.chapters[chapter].text.indexOf(text)
  return {
    id: "sample" + chapter,
    book: book.id,
    chapter,
    start,
    end: start + text.length,
    text,
    body: "",
    sample: true,
    mode: "multiply",
    color,
  }
}
export const samples = [
  example(0, 3, "凡物皆有可观。苟有可观，皆有可乐，非必怪奇伟丽者也。", "sage"),
  example(
    1,
    5,
    "A lady’s imagination is very rapid; it jumps from admiration to love, from love to matrimony, in a moment.",
    "coral",
  ),
  example(0, 2, "庭下如积水空明，水中藻、荇交横，盖竹柏影也。", "amber"),
]
export const dateKey = (d = new Date()) => [d.getFullYear(), d.getMonth() + 1, d.getDate()].join("-")
export function download(name: string, body: string, type: string) {
  const a = document.createElement("a")
  a.href = URL.createObjectURL(new Blob([body], { type }))
  a.download = name
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 5000)
}
export function exportNotes(notes: Note[], library: Book[], json = false) {
  const items = notes.map((n) => {
    const book = library.find((b) => b.id === n.book)
    return { ...n, title: book?.title, section: book?.chapters[n.chapter]?.title, author: book?.author }
  })
  if (json) return download("Noctua.json", JSON.stringify(items, null, 2), "application/json")
  download(
    "Noctua.md",
    items
      .map((n) => `## [[${n.title}]] · ${n.section}\n\n> ${n.text.replaceAll("\n", "\n> ")}\n\n${n.body}\n`)
      .join("\n"),
    "text/markdown",
  )
}
